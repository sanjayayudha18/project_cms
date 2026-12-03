package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/cimb-niaga/cms/backend/internal/audit"
	"github.com/cimb-niaga/cms/backend/internal/db"
	"github.com/cimb-niaga/cms/backend/internal/notification"
)

// Final order roles (design.md handler table), checked again in the service.
const (
	roleAtmUser = "ATM-USER"
	roleAtmSpv  = "ATM-SPV"
)

// final_orders.status.
const (
	finalOrderCalculated = "calculated"
	finalOrderFinalized  = "finalized"
)

// final_orders.calc_trigger.
const (
	FinalOrderTriggerSchedule  = "schedule"
	FinalOrderTriggerDsrCommit = "dsr_commit"
	FinalOrderTriggerManual    = "manual"
)

// final_orders.warnings codes.
const (
	finalOrderWarnDmaaMissing = "dmaa_missing"
	finalOrderWarnPlanMissing = "plan_missing"
	finalOrderWarnUnassigned  = "atm_unassigned"
	finalOrderWarnOrphan      = "adjustment_orphan"
)

// finalOrderEntity is audit_logs / notifications entity_type; entity_id = final_orders.id.
const finalOrderEntity = "final_order"

// holidayWindowDays is how far around H holidays are loaded; far longer than
// any run of consecutive non-workdays.
const holidayWindowDays = 60

// Sentinel errors of the final order module (design.md Error Handling). A
// wrong role is ErrNotAuthorized, an invalid field is *ValidationError.
var (
	ErrFinalOrderNotFound     = errors.New("order final tidak ditemukan")
	ErrFinalOrderLineNotFound = errors.New("ATM/denominasi bukan baris order final")
	ErrFinalOrderAdjNotFound  = errors.New("penyesuaian order final tidak ditemukan")
	ErrFinalOrderFinalized    = errors.New("order final sudah difinalisasi")
	ErrFinalOrderMakerChecker = errors.New("pembuat penyesuaian tidak boleh memfinalisasi order")
	ErrFinalOrderDisabled     = errors.New("order final belum aktif untuk tanggal ini")
	ErrFinalOrderNotWorkday   = errors.New("tanggal proses bukan hari kerja")
)

// FinalOrderPool is the primary pool: transactions + read-after-write.
type FinalOrderPool interface {
	db.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// FinalOrderSettings is the FINAL_ORDER_* config the service needs.
type FinalOrderSettings struct {
	StartDate  *time.Time // nil = feature off
	AdjustFrom time.Time  // time of day only (WIB)
	AdjustTo   time.Time  // time of day only (WIB)
}

// FinalOrderService computes, adjusts and finalizes the daily final replenish
// order (.kiro/specs/final-replenish-order/). State machine on final_orders
// (documented deviation, like Vendor Request), audit in the same tx.
type FinalOrderService struct {
	pool     FinalOrderPool
	settings FinalOrderSettings
	notifier Notifier
	now      func() time.Time // replaced in tests
}

// NewFinalOrderService creates a FinalOrderService; pool is the primary.
func NewFinalOrderService(pool FinalOrderPool, settings FinalOrderSettings) *FinalOrderService {
	return &FinalOrderService{pool: pool, settings: settings, now: time.Now}
}

// WithNotifier enables the Req 1.6 / 5.5 notifications.
func (s *FinalOrderService) WithNotifier(n Notifier) *FinalOrderService {
	s.notifier = n
	return s
}

// finalOrderKey identifies one ATM line.
type finalOrderKey struct {
	terminalID string
	denom      int32
}

// finalOrderAtm is one ATM x denom input line; branchID 0 = atm_unassigned.
type finalOrderAtm struct {
	finalOrderKey
	branchID               int64
	forecast, plan, refund int64
}

// finalOrderInputs is everything read for one calculation (design steps 1-5).
type finalOrderInputs struct {
	target             pgtype.Date
	dmaaFileID, planID *int64
	atms               []finalOrderAtm
	saldo              map[int64]denomAmounts // by area; absent = dsr_missing
}

// Calculate computes and stores the Final_Order of H (Req 1-3): one tx, one
// computation per H at a time, adjustments kept. Only the schedule creates the
// order; dsr_commit and manual refresh an existing one. actor is required for
// manual (ATM-USER / ATM-SPV) and nil for the system triggers.
func (s *FinalOrderService) Calculate(ctx context.Context, h time.Time, trigger string, actor *Actor) error {
	day := time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, time.UTC)
	if err := s.checkCalculate(day, trigger, actor); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serializes computations of H before any input is read (Req 1.5), also when no row exists to lock.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "final_order:"+day.Format(time.DateOnly)); err != nil {
		return fmt.Errorf("lock final order %s: %w", day.Format(time.DateOnly), err)
	}
	if err := s.calculateTx(ctx, tx, day, trigger, actor); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit final order %s: %w", day.Format(time.DateOnly), err)
	}
	return nil
}

func (s *FinalOrderService) checkCalculate(day time.Time, trigger string, actor *Actor) error {
	switch trigger {
	case FinalOrderTriggerSchedule, FinalOrderTriggerDsrCommit:
		if actor != nil {
			return fmt.Errorf("final order trigger %q takes no actor", trigger)
		}
	case FinalOrderTriggerManual:
		if actor == nil || !roleIn(actor.Role, []string{roleAtmUser, roleAtmSpv}) {
			return ErrNotAuthorized
		}
	default:
		return fmt.Errorf("unknown final order trigger %q", trigger)
	}
	if s.settings.StartDate == nil || day.Before(*s.settings.StartDate) {
		return ErrFinalOrderDisabled
	}
	return nil
}

func (s *FinalOrderService) calculateTx(ctx context.Context, tx pgx.Tx, day time.Time, trigger string, actor *Actor) error {
	q := db.New(tx)
	prev, err := lockForCalculate(ctx, q, day, trigger)
	if err != nil {
		return err
	}
	in, err := loadFinalOrderInputs(ctx, q, day)
	if err != nil {
		return err
	}
	var adjustments []db.FinalOrderAdjustment
	if prev != nil {
		if adjustments, err = q.ListActiveAdjustmentsForOrder(ctx, prev.ID); err != nil {
			return fmt.Errorf("list active adjustments: %w", err)
		}
	}
	params := db.UpsertFinalOrderHeaderParams{ProcessDate: toPgDate(day), TargetDate: in.target, DmaaFileID: in.dmaaFileID,
		PlanDmaaFileID: in.planID, Warnings: finalOrderWarnings(in, adjustments), CalcTrigger: trigger}
	if actor != nil {
		params.CalculatedBy = &actor.UserID
	}
	order, err := q.UpsertFinalOrderHeader(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFinalOrderFinalized
	}
	if err != nil {
		return fmt.Errorf("upsert final order: %w", err)
	}
	if err := replaceFinalOrderLines(ctx, q, order.ID, in.atms, finalOrderAreaLines(in, adjustments)); err != nil {
		return err
	}
	if actor != nil {
		if err := audit.NewWriter(tx).Write(ctx, recalcAudit(*actor, prev, order)); err != nil {
			return fmt.Errorf("audit final order recalculation: %w", err)
		}
	}
	// Notify once per outage, not on every recalculation that still has no file.
	if in.dmaaFileID == nil && (prev == nil || !slices.Contains(prev.Warnings, finalOrderWarnDmaaMissing)) {
		return s.notifyDmaaMissing(ctx, q, order.ID, day)
	}
	return nil
}

// lockForCalculate locks the order of H; nil = not created yet (schedule only).
func lockForCalculate(ctx context.Context, q *db.Queries, day time.Time, trigger string) (*db.GetFinalOrderByDateRow, error) {
	locked, err := q.LockFinalOrder(ctx, toPgDate(day))
	if errors.Is(err, pgx.ErrNoRows) {
		if trigger != FinalOrderTriggerSchedule {
			return nil, ErrFinalOrderNotFound
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lock final order row: %w", err)
	}
	if locked.Status == finalOrderFinalized {
		return nil, ErrFinalOrderFinalized
	}
	prev, err := q.GetFinalOrderByDate(ctx, toPgDate(day))
	if err != nil {
		return nil, fmt.Errorf("load final order: %w", err)
	}
	return &prev, nil
}

// recalcAudit: manual recalculation always has a previous order (lockForCalculate).
func recalcAudit(actor Actor, prev *db.GetFinalOrderByDateRow, order db.FinalOrder) audit.Entry {
	return audit.Entry{ActorID: actor.UserID, Action: "final_order_recalculated", EntityType: finalOrderEntity, EntityID: order.ID, IP: actor.IP,
		Before: map[string]any{"state": prev.Status, "target_date": prev.TargetDate, "dmaa_file_id": prev.DmaaFileID,
			"plan_dmaa_file_id": prev.PlanDmaaFileID, "warnings": prev.Warnings},
		After: map[string]any{"state": order.Status, "target_date": order.TargetDate, "dmaa_file_id": order.DmaaFileID,
			"plan_dmaa_file_id": order.PlanDmaaFileID, "warnings": order.Warnings}}
}

// loadFinalOrderInputs is design steps 1-5. Without a DMAA file of H the order
// has no lines (Req 1.6), so no rows are read.
func loadFinalOrderInputs(ctx context.Context, q *db.Queries, day time.Time) (*finalOrderInputs, error) {
	dates, err := q.ListActiveHolidayDates(ctx, db.ListActiveHolidayDatesParams{
		DateFrom: toPgDate(day.AddDate(0, 0, -holidayWindowDays)), DateTo: toPgDate(day.AddDate(0, 0, holidayWindowDays))})
	if err != nil {
		return nil, fmt.Errorf("list holidays: %w", err)
	}
	off := make([]time.Time, len(dates))
	for i, d := range dates {
		off[i] = d.Time
	}
	holidays := NewHolidaySet(off)
	if !IsWorkday(day, holidays) {
		return nil, ErrFinalOrderNotWorkday
	}
	in := &finalOrderInputs{target: toPgDate(NextWorkday(day, holidays))}
	if in.dmaaFileID, err = latestDmaaFileID(ctx, q, day); err != nil {
		return nil, err
	}
	if in.planID, err = latestDmaaFileID(ctx, q, PrevWorkday(day, holidays)); err != nil {
		return nil, err
	}
	if in.dmaaFileID == nil {
		return in, nil
	}
	forecast, err := dmaaRows(ctx, q, in.dmaaFileID, in.target)
	if err != nil {
		return nil, err
	}
	plan, err := dmaaRows(ctx, q, in.planID, toPgDate(day))
	if err != nil {
		return nil, err
	}
	merged := mergeFinalOrderAtms(forecast, plan)
	branchOf, err := loadBranchOf(ctx, q, merged, in.target)
	if err != nil {
		return nil, err
	}
	in.atms = withBranches(merged, branchOf)
	in.saldo, err = loadAreaSaldo(ctx, q, slices.Sorted(maps.Values(branchOf)), toPgDate(day))
	return in, err
}

// latestDmaaFileID returns the newest valid DMAA file of a date; nil = none.
func latestDmaaFileID(ctx context.Context, q *db.Queries, fileDate time.Time) (*int64, error) {
	f, err := q.LatestValidDmaaFile(ctx, toPgDate(fileDate))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find dmaa file of %s: %w", fileDate.Format(time.DateOnly), err)
	}
	return &f.ID, nil
}

func dmaaRows(ctx context.Context, q *db.Queries, fileID *int64, periode pgtype.Date) ([]db.ListDmaaRowsForFileRow, error) {
	if fileID == nil {
		return nil, nil
	}
	rows, err := q.ListDmaaRowsForFile(ctx, db.ListDmaaRowsForFileParams{DmaaFileID: *fileID, PeriodePred: periode})
	if err != nil {
		return nil, fmt.Errorf("list dmaa rows of file %d: %w", *fileID, err)
	}
	return rows, nil
}

// mergeFinalOrderAtms is design step 3: union per ATM x denom, missing = 0,
// ordered by terminal then denom. Refund comes from file H only (Q10).
func mergeFinalOrderAtms(forecast, plan []db.ListDmaaRowsForFileRow) []finalOrderAtm {
	byKey := make(map[finalOrderKey]finalOrderAtm, len(forecast))
	for _, r := range forecast {
		k := finalOrderKey{r.TerminalID, r.Denom}
		byKey[k] = finalOrderAtm{finalOrderKey: k, forecast: r.AmountReplenish, refund: r.AmountRefund}
	}
	for _, r := range plan {
		k := finalOrderKey{r.TerminalID, r.Denom}
		a := byKey[k]
		a.finalOrderKey, a.plan = k, r.AmountReplenish
		byKey[k] = a
	}
	return slices.SortedFunc(maps.Values(byKey), func(a, b finalOrderAtm) int {
		return cmp.Or(cmp.Compare(a.terminalID, b.terminalID), cmp.Compare(a.denom, b.denom))
	})
}

// loadBranchOf returns the managing branch on T per terminal (Req 2.3).
func loadBranchOf(ctx context.Context, q *db.Queries, atms []finalOrderAtm, target pgtype.Date) (map[string]int64, error) {
	terminals := make([]string, len(atms))
	for i, a := range atms {
		terminals[i] = a.terminalID
	}
	rows, err := q.ListActiveAssignmentsForTerminals(ctx, db.ListActiveAssignmentsForTerminalsParams{
		TerminalIds: slices.Compact(terminals), OnDate: target})
	if err != nil {
		return nil, fmt.Errorf("list active assignments: %w", err)
	}
	out := make(map[string]int64, len(rows))
	for _, r := range rows {
		out[r.TerminalID] = r.VendorBranchID
	}
	return out, nil
}

func withBranches(atms []finalOrderAtm, branchOf map[string]int64) []finalOrderAtm {
	out := make([]finalOrderAtm, len(atms))
	for i, a := range atms {
		a.branchID = branchOf[a.terminalID]
		out[i] = a
	}
	return out
}

// loadAreaSaldo reads Saldo_DSR of H per area. The vault category filter lives
// only in ListAtmVaultsForBranches.
func loadAreaSaldo(ctx context.Context, q *db.Queries, branches []int64, day pgtype.Date) (map[int64]denomAmounts, error) {
	vaults, err := q.ListAtmVaultsForBranches(ctx, branches)
	if err != nil {
		return nil, fmt.Errorf("list area vaults: %w", err)
	}
	ids := make([]int64, len(vaults))
	for i, v := range vaults {
		ids[i] = v.VendorVaultID
	}
	rows, err := q.ListVaultSaldo(ctx, db.ListVaultSaldoParams{VaultIds: ids, ReportDate: day})
	if err != nil {
		return nil, fmt.Errorf("list vault saldo: %w", err)
	}
	return sumAreaSaldo(vaults, rows), nil
}

// sumAreaSaldo is design step 5. An area with no vault, or with any vault whose
// saldo is unknown, has no entry: saldo 0 + dsr_missing for the whole area.
func sumAreaSaldo(vaults []db.ListAtmVaultsForBranchesRow, rows []db.ListVaultSaldoRow) map[int64]denomAmounts {
	byVault := make(map[int64]vaultSaldo, len(rows))
	for _, r := range rows {
		byVault[r.VendorVaultID] = vaultSaldoFromRow(r)
	}
	out := map[int64]denomAmounts{}
	unknown := map[int64]bool{}
	for _, v := range vaults {
		saldo, ok := byVault[v.VendorVaultID]
		if !ok || saldo.unknown {
			unknown[v.VendorBranchID] = true
			continue
		}
		if out[v.VendorBranchID] == nil {
			out[v.VendorBranchID] = denomAmounts{}
		}
		for denom, amount := range saldo.amounts {
			out[v.VendorBranchID][denom] += amount
		}
	}
	for id := range unknown {
		delete(out, id)
	}
	return out
}

// finalOrderAreaLines is design step 6: totals per area x denom with active
// adjustments overriding the forecast. FinalOrderID is filled on insert.
func finalOrderAreaLines(in *finalOrderInputs, adjustments []db.FinalOrderAdjustment) []db.InsertFinalOrderAreaLineParams {
	adjusted := make(map[finalOrderKey]int64, len(adjustments))
	for _, a := range adjustments {
		adjusted[finalOrderKey{a.TerminalID, a.Denom}] = a.Amount
	}
	type areaKey struct {
		branchID int64
		denom    int32
	}
	totals := map[areaKey]AreaInput{}
	for _, a := range in.atms {
		if a.branchID == 0 {
			continue
		}
		final := a.forecast
		if amount, ok := adjusted[a.finalOrderKey]; ok {
			final = amount
		}
		k := areaKey{a.branchID, a.denom}
		t := totals[k]
		t.FinalTotal += final
		t.PlanTotal += a.plan
		t.RefundTotal += a.refund
		totals[k] = t
	}
	out := make([]db.InsertFinalOrderAreaLineParams, 0, len(totals))
	for k, t := range totals {
		saldo, ok := in.saldo[k.branchID][k.denom] // a denom the DSR does not carry is also missing
		t.SaldoDSR, t.Denom = saldo, int64(k.denom)
		r := ComputeAreaNeed(t)
		out = append(out, db.InsertFinalOrderAreaLineParams{VendorBranchID: k.branchID, Denom: k.denom,
			FinalTotal: t.FinalTotal, PlanTotal: t.PlanTotal, RefundTotal: t.RefundTotal, SaldoDsr: saldo, DsrMissing: !ok,
			RawNeed: r.Raw, AreaNeed: r.Need, Status: r.Status})
	}
	slices.SortFunc(out, func(a, b db.InsertFinalOrderAreaLineParams) int {
		return cmp.Or(cmp.Compare(a.VendorBranchID, b.VendorBranchID), cmp.Compare(a.Denom, b.Denom))
	})
	return out
}

// finalOrderWarnings never returns nil (warnings is NOT NULL).
func finalOrderWarnings(in *finalOrderInputs, adjustments []db.FinalOrderAdjustment) []string {
	out := []string{}
	if in.dmaaFileID == nil {
		out = append(out, finalOrderWarnDmaaMissing)
	}
	if in.planID == nil {
		out = append(out, finalOrderWarnPlanMissing)
	}
	lines := make(map[finalOrderKey]bool, len(in.atms))
	unassigned := false
	for _, a := range in.atms {
		lines[a.finalOrderKey] = true
		unassigned = unassigned || a.branchID == 0
	}
	if unassigned {
		out = append(out, finalOrderWarnUnassigned)
	}
	if slices.ContainsFunc(adjustments, func(a db.FinalOrderAdjustment) bool {
		return !lines[finalOrderKey{a.TerminalID, a.Denom}]
	}) {
		out = append(out, finalOrderWarnOrphan)
	}
	return out
}

// replaceFinalOrderLines rewrites both derived line sets (design step 7).
func replaceFinalOrderLines(ctx context.Context, q *db.Queries, orderID int64, atms []finalOrderAtm, areas []db.InsertFinalOrderAreaLineParams) error {
	if err := q.DeleteFinalOrderLines(ctx, orderID); err != nil {
		return fmt.Errorf("delete final order lines: %w", err)
	}
	if len(atms) == 0 {
		return nil
	}
	p := db.InsertFinalOrderAtmLinesParams{FinalOrderID: orderID}
	for _, a := range atms {
		p.TerminalIds = append(p.TerminalIds, a.terminalID)
		p.VendorBranchIds = append(p.VendorBranchIds, a.branchID)
		p.Denoms = append(p.Denoms, a.denom)
		p.ForecastAmounts = append(p.ForecastAmounts, a.forecast)
		p.PlanAmounts = append(p.PlanAmounts, a.plan)
		p.RefundAmounts = append(p.RefundAmounts, a.refund)
	}
	n, err := q.InsertFinalOrderAtmLines(ctx, p)
	if err != nil {
		return fmt.Errorf("insert final order atm lines: %w", err)
	}
	if n != int64(len(atms)) {
		return fmt.Errorf("insert final order atm lines: %d of %d written", n, len(atms))
	}
	for _, a := range areas {
		a.FinalOrderID = orderID
		if _, err := q.InsertFinalOrderAreaLine(ctx, a); err != nil {
			return fmt.Errorf("insert final order area line %d/%d: %w", a.VendorBranchID, a.Denom, err)
		}
	}
	return nil
}

// notifyDmaaMissing is Req 1.6 (in-app only, same tx).
func (s *FinalOrderService) notifyDmaaMissing(ctx context.Context, q *db.Queries, orderID int64, day time.Time) error {
	if s.notifier == nil {
		return nil
	}
	date := day.Format(time.DateOnly)
	if err := s.notifier.Send(ctx, q, notification.Message{
		Type:       "final_order.dmaa_missing",
		Title:      "File DMAA " + date + " belum ada",
		Body:       "Order final " + date + " dihitung tanpa baris karena file DMAA tanggal itu belum masuk. Hitung ulang setelah file tersedia.",
		Link:       "/final-order?date=" + date,
		EntityType: finalOrderEntity,
		EntityID:   &orderID,
	}, notification.Recipients{Roles: []string{roleAtmUser, roleAtmSpv}}); err != nil {
		return fmt.Errorf("notify dmaa missing: %w", err)
	}
	return nil
}
