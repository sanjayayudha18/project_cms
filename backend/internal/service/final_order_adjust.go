package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/cimb-niaga/cms/backend/internal/audit"
	"github.com/cimb-niaga/cms/backend/internal/db"
)

// maxFinalOrderAdjustment (Rp 1 quadrillion) is an int64 overflow guard, not a
// business limit (Q7: none): thousands of such amounts still sum within int64.
const maxFinalOrderAdjustment = 1_000_000_000_000_000

// SetAdjustmentInput is the body of PUT /final-orders/{date}/adjustments.
type SetAdjustmentInput struct {
	TerminalID string
	Denom      int32
	Amount     int64
	Reason     string
}

// AdjustmentResult is the state after a set or cancel. AreaLine is nil when the
// ATM belongs to no Area (atm_unassigned) or has no line any more (orphan).
type AdjustmentResult struct {
	Adjustment    db.FinalOrderAdjustment
	AreaLine      *db.FinalOrderAreaLine
	OutsideWindow bool
}

// finalOrderAdjustmentAudit is the audit_logs before/after of an adjustment.
// Adjustment nil = the forecast applies; AreaLine nil = no Area recomputed.
type finalOrderAdjustmentAudit struct {
	ProcessDate  string                   `json:"process_date"`
	TerminalID   string                   `json:"terminal_id"`
	Denom        int32                    `json:"denom"`
	CurrencyCode string                   `json:"currency_code"`
	Adjustment   *db.FinalOrderAdjustment `json:"adjustment"`
	AreaLine     *db.FinalOrderAreaLine   `json:"area_line"`
}

// SetAdjustment stores the manual final amount of one ATM × denom as the active
// adjustment, replacing the previous one, and recomputes its area line (Req 4).
func (s *FinalOrderService) SetAdjustment(ctx context.Context, processDate time.Time, in SetAdjustmentInput, actor Actor) (*AdjustmentResult, error) {
	if err := authorizeFinalOrderAdjust(actor); err != nil {
		return nil, err
	}
	reason, err := ValidateFinalOrderAdjustment(in.Amount, in.Denom, in.Reason)
	if err != nil {
		return nil, err
	}
	if in.Amount > maxFinalOrderAdjustment {
		return nil, &ValidationError{Field: "amount", Message: "nominal terlalu besar"}
	}
	in.TerminalID, in.Reason = strings.TrimSpace(in.TerminalID), reason

	return s.adjustTx(ctx, processDate, actor, func(q *db.Queries, order db.LockFinalOrderRow) (*AdjustmentResult, audit.Entry, error) {
		return setAdjustment(ctx, q, order, in, actor)
	})
}

// CancelAdjustment deactivates an active adjustment (never deleted), so the
// final amount of that ATM returns to the forecast (Req 4.3).
func (s *FinalOrderService) CancelAdjustment(ctx context.Context, processDate time.Time, adjustmentID int64, actor Actor) (*AdjustmentResult, error) {
	if err := authorizeFinalOrderAdjust(actor); err != nil {
		return nil, err
	}
	return s.adjustTx(ctx, processDate, actor, func(q *db.Queries, order db.LockFinalOrderRow) (*AdjustmentResult, audit.Entry, error) {
		return cancelAdjustment(ctx, q, order, adjustmentID, actor)
	})
}

func authorizeFinalOrderAdjust(actor Actor) error {
	if strings.ToUpper(strings.TrimSpace(actor.Role)) != roleAtmUser {
		return ErrNotAuthorized
	}
	return nil
}

// adjustTx runs fn on the locked, still calculated order of processDate and
// writes its audit entry in the same tx (a failed audit rolls back).
func (s *FinalOrderService) adjustTx(ctx context.Context, processDate time.Time, actor Actor,
	fn func(q *db.Queries, order db.LockFinalOrderRow) (*AdjustmentResult, audit.Entry, error),
) (*AdjustmentResult, error) {
	outside := s.outsideAdjustWindow()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	q := db.New(tx)
	order, err := q.LockFinalOrder(ctx, toPgDate(processDate))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFinalOrderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock final order: %w", err)
	}
	if order.Status != finalOrderCalculated {
		return nil, ErrFinalOrderFinalized
	}

	res, entry, err := fn(q, order)
	if err != nil {
		return nil, err
	}
	entry.ActorID, entry.IP = actor.UserID, actor.IP
	entry.EntityType, entry.EntityID = finalOrderEntity, order.ID
	if err := audit.NewWriter(tx).Write(ctx, entry); err != nil {
		return nil, fmt.Errorf("write audit log: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit final order adjustment: %w", err)
	}
	res.OutsideWindow = outside
	return res, nil
}

func setAdjustment(ctx context.Context, q *db.Queries, order db.LockFinalOrderRow, in SetAdjustmentInput, actor Actor) (*AdjustmentResult, audit.Entry, error) {
	line, err := q.GetFinalOrderAtmLine(ctx, db.GetFinalOrderAtmLineParams{FinalOrderID: order.ID, TerminalID: in.TerminalID, Denom: in.Denom})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, audit.Entry{}, ErrFinalOrderLineNotFound
	}
	if err != nil {
		return nil, audit.Entry{}, fmt.Errorf("load final order atm line: %w", err)
	}

	var prev *db.FinalOrderAdjustment
	cur, err := q.GetActiveAdjustment(ctx, db.GetActiveAdjustmentParams{FinalOrderID: order.ID, TerminalID: in.TerminalID, Denom: in.Denom})
	switch {
	case err == nil:
		prev = &cur
		if _, err := q.DeactivateAdjustment(ctx, db.DeactivateAdjustmentParams{DeactivatedBy: actor.UserID, ID: cur.ID}); err != nil {
			return nil, audit.Entry{}, fmt.Errorf("deactivate adjustment %d: %w", cur.ID, err)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, audit.Entry{}, fmt.Errorf("load active adjustment: %w", err)
	}

	adj, err := q.InsertAdjustment(ctx, db.InsertAdjustmentParams{
		FinalOrderID: order.ID, TerminalID: in.TerminalID, Denom: in.Denom,
		Amount: in.Amount, Reason: in.Reason, CreatedBy: actor.UserID,
	})
	if err != nil {
		return nil, audit.Entry{}, fmt.Errorf("insert adjustment: %w", err)
	}
	oldArea, newArea, err := recomputeAreaLine(ctx, q, order.ID, line.VendorBranchID, in.Denom)
	if err != nil {
		return nil, audit.Entry{}, err
	}

	return &AdjustmentResult{Adjustment: adj, AreaLine: newArea}, audit.Entry{
		Action: "final_order_adjustment_set",
		Before: adjustmentAudit(order, in.TerminalID, in.Denom, prev, oldArea),
		After:  adjustmentAudit(order, in.TerminalID, in.Denom, &adj, newArea),
	}, nil
}

func cancelAdjustment(ctx context.Context, q *db.Queries, order db.LockFinalOrderRow, id int64, actor Actor) (*AdjustmentResult, audit.Entry, error) {
	prev, err := q.GetAdjustmentByID(ctx, db.GetAdjustmentByIDParams{ID: id, FinalOrderID: order.ID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !prev.IsActive) {
		return nil, audit.Entry{}, ErrFinalOrderAdjNotFound
	}
	if err != nil {
		return nil, audit.Entry{}, fmt.Errorf("load adjustment %d: %w", id, err)
	}
	adj, err := q.DeactivateAdjustment(ctx, db.DeactivateAdjustmentParams{DeactivatedBy: actor.UserID, ID: id})
	if err != nil {
		return nil, audit.Entry{}, fmt.Errorf("deactivate adjustment %d: %w", id, err)
	}

	var oldArea, newArea *db.FinalOrderAreaLine
	line, err := q.GetFinalOrderAtmLine(ctx, db.GetFinalOrderAtmLineParams{FinalOrderID: order.ID, TerminalID: prev.TerminalID, Denom: prev.Denom})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = clearOrphanWarning(ctx, q, order)
	case err != nil:
		err = fmt.Errorf("load final order atm line: %w", err)
	default:
		oldArea, newArea, err = recomputeAreaLine(ctx, q, order.ID, line.VendorBranchID, prev.Denom)
	}
	if err != nil {
		return nil, audit.Entry{}, err
	}

	return &AdjustmentResult{Adjustment: adj, AreaLine: newArea}, audit.Entry{
		Action: "final_order_adjustment_cancelled",
		Before: adjustmentAudit(order, prev.TerminalID, prev.Denom, &prev, oldArea),
		After:  adjustmentAudit(order, prev.TerminalID, prev.Denom, nil, newArea),
	}, nil
}

func adjustmentAudit(order db.LockFinalOrderRow, terminalID string, denom int32, adj *db.FinalOrderAdjustment, area *db.FinalOrderAreaLine) finalOrderAdjustmentAudit {
	return finalOrderAdjustmentAudit{
		ProcessDate: order.ProcessDate.Time.Format(time.DateOnly), TerminalID: terminalID, Denom: denom,
		CurrencyCode: "IDR", Adjustment: adj, AreaLine: area,
	}
}

// recomputeAreaLine rewrites one Area × denom line from the stored inputs
// (Req 3.5) and returns it before and after; both nil for an unassigned ATM.
func recomputeAreaLine(ctx context.Context, q *db.Queries, orderID int64, branchID *int64, denom int32) (before, after *db.FinalOrderAreaLine, err error) {
	if branchID == nil {
		return nil, nil, nil
	}
	lines, err := q.ListFinalOrderAreaLines(ctx, orderID)
	if err != nil {
		return nil, nil, fmt.Errorf("list final order area lines: %w", err)
	}
	i := slices.IndexFunc(lines, func(l db.ListFinalOrderAreaLinesRow) bool {
		return l.VendorBranchID == *branchID && l.Denom == denom
	})
	if i < 0 {
		return nil, nil, fmt.Errorf("final order %d has no area line for branch %d denom %d", orderID, *branchID, denom)
	}
	old := lines[i]
	sums, err := q.SumFinalOrderAreaInputs(ctx, db.SumFinalOrderAreaInputsParams{FinalOrderID: orderID, VendorBranchID: branchID, Denom: denom})
	if err != nil {
		return nil, nil, fmt.Errorf("sum final order area inputs: %w", err)
	}
	need := ComputeAreaNeed(AreaInput{
		FinalTotal: sums.FinalTotal, PlanTotal: sums.PlanTotal,
		SaldoDSR: old.SaldoDsr, RefundTotal: sums.RefundTotal, Denom: int64(denom),
	})
	updated, err := q.UpdateFinalOrderAreaLine(ctx, db.UpdateFinalOrderAreaLineParams{
		FinalTotal: sums.FinalTotal, PlanTotal: sums.PlanTotal, RefundTotal: sums.RefundTotal,
		RawNeed: need.Raw, AreaNeed: need.Need, Status: need.Status,
		FinalOrderID: orderID, VendorBranchID: *branchID, Denom: denom,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("update final order area line: %w", err)
	}
	return &db.FinalOrderAreaLine{
		ID: old.ID, FinalOrderID: orderID, VendorBranchID: old.VendorBranchID, Denom: old.Denom,
		FinalTotal: old.FinalTotal, PlanTotal: old.PlanTotal, RefundTotal: old.RefundTotal,
		SaldoDsr: old.SaldoDsr, DsrMissing: old.DsrMissing,
		RawNeed: old.RawNeed, AreaNeed: old.AreaNeed, Status: old.Status,
	}, &updated, nil
}

// clearOrphanWarning drops adjustment_orphan once no active adjustment is left
// without an ATM line.
func clearOrphanWarning(ctx context.Context, q *db.Queries, order db.LockFinalOrderRow) error {
	adjs, err := q.ListActiveAdjustmentsForOrder(ctx, order.ID)
	if err != nil {
		return fmt.Errorf("list active adjustments: %w", err)
	}
	for _, a := range adjs {
		_, err := q.GetFinalOrderAtmLine(ctx, db.GetFinalOrderAtmLineParams{FinalOrderID: order.ID, TerminalID: a.TerminalID, Denom: a.Denom})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another orphan remains
		}
		if err != nil {
			return fmt.Errorf("load final order atm line: %w", err)
		}
	}
	header, err := q.GetFinalOrderByDate(ctx, order.ProcessDate)
	if err != nil {
		return fmt.Errorf("load final order: %w", err)
	}
	kept := make([]string, 0, len(header.Warnings)) // never nil: the column is NOT NULL
	for _, w := range header.Warnings {
		if w != finalOrderWarnOrphan {
			kept = append(kept, w)
		}
	}
	if err := q.SetFinalOrderWarnings(ctx, db.SetFinalOrderWarningsParams{Warnings: kept, ID: order.ID}); err != nil {
		return fmt.Errorf("set final order warnings: %w", err)
	}
	return nil
}

// outsideAdjustWindow reports whether the WIB time of day is outside the
// guidance window, both ends included (Req 4.7). It never blocks a change.
func (s *FinalOrderService) outsideAdjustWindow() bool {
	clock := func(t time.Time) time.Duration {
		return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
	}
	now := clock(s.now().In(wibZone))
	return now < clock(s.settings.AdjustFrom) || now > clock(s.settings.AdjustTo)
}
