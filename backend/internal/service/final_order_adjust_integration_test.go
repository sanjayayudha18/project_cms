//go:build integration

package service

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Set / cancel adjustment on real Postgres with the Q12 numbers. The whole test runs in one
// outer tx (the service tx is a savepoint) that is rolled back, so nothing stays in the DB.
func TestIntegration_FinalOrderAdjust(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set — skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	scan := func(dst any, sql string, args ...any) {
		t.Helper()
		if err := tx.QueryRow(ctx, sql, args...).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var user, branch, order int64
	scan(&user, `SELECT id FROM users ORDER BY id LIMIT 1`)
	scan(&branch, `SELECT id FROM vendor_branches ORDER BY id LIMIT 1`)
	day := time.Date(2098, 1, 7, 0, 0, 0, 0, time.UTC)
	scan(&order, `INSERT INTO final_orders (process_date, target_date, status, calc_trigger, calculated_at, warnings)
		VALUES ($1::date, $1::date + 1, 'calculated', 'manual', now(), '{plan_missing,adjustment_orphan}') RETURNING id`, day)
	exec(`INSERT INTO final_order_atm_lines (final_order_id, terminal_id, vendor_branch_id, denom, forecast_amount, plan_amount, refund_amount)
		VALUES ($1, 'ATM-A', $2, 100000, 200000000, 100000000, 0), ($1, 'ATM-B', $2, 100000, 150000000, 0, 0),
		       ($1, 'ATM-A', $2, 50000, 50000000, 0, 0), ($1, 'ATM-X', NULL, 100000, 1000000, 0, 0)`, order, branch)
	exec(`INSERT INTO final_order_area_lines (final_order_id, vendor_branch_id, denom, final_total, plan_total, refund_total,
		saldo_dsr, dsr_missing, raw_need, area_need, status) VALUES
		($1, $2, 100000, 350000000, 100000000, 0, 180000000, false, 270000000, 270000000, 'perlu_isi'),
		($1, $2, 50000, 50000000, 0, 0, 80000000, false, -30000000, 0, 'saldo_cukup')`, order, branch)

	svc := NewFinalOrderService(tx, FinalOrderSettings{})
	actor := Actor{UserID: user, Role: "ATM-USER"}
	in := func(term string, denom int32, amount int64) SetAdjustmentInput {
		return SetAdjustmentInput{TerminalID: term, Denom: denom, Amount: amount, Reason: "  alasan penyesuaian  "}
	}

	first, err := svc.SetAdjustment(ctx, day, in("ATM-B", 100_000, 120_000_000), actor)
	if err != nil {
		t.Fatal(err)
	}
	if first.AreaLine == nil || first.AreaLine.AreaNeed != 240_000_000 || first.AreaLine.FinalTotal != 320_000_000 ||
		!first.OutsideWindow || first.Adjustment.Reason != "alasan penyesuaian" {
		t.Fatalf("Q12 adjustment = %+v (area %+v)", first, first.AreaLine)
	}
	second, err := svc.SetAdjustment(ctx, day, in("ATM-B", 100_000, 0), actor)
	if err != nil || second.AreaLine.AreaNeed != 120_000_000 {
		t.Fatalf("second set = %+v, %v; want need 120M", second, err)
	}
	var active int64
	scan(&active, `SELECT id FROM final_order_adjustments WHERE final_order_id = $1 AND is_active`, order)
	if active != second.Adjustment.ID {
		t.Fatalf("active adjustment = %d, want the new one %d", active, second.Adjustment.ID)
	}
	small, err := svc.SetAdjustment(ctx, day, in("ATM-A", 50_000, 80_050_000), actor)
	if err != nil || small.AreaLine.AreaNeed != 50_000 || small.AreaLine.Status != AreaStatusPerluIsi {
		t.Fatalf("50k set = %+v, %v", small, err)
	}

	if _, err := svc.CancelAdjustment(ctx, day, first.Adjustment.ID, actor); !errors.Is(err, ErrFinalOrderAdjNotFound) {
		t.Fatalf("cancel inactive: err = %v", err)
	}
	canceled, err := svc.CancelAdjustment(ctx, day, second.Adjustment.ID, actor)
	if err != nil || canceled.AreaLine.AreaNeed != 270_000_000 || canceled.Adjustment.IsActive {
		t.Fatalf("cancel = %+v, %v; want need 270M", canceled, err)
	}

	unassigned, err := svc.SetAdjustment(ctx, day, in("ATM-X", 100_000, 2_000_000), actor)
	if err != nil || unassigned.AreaLine != nil {
		t.Fatalf("unassigned ATM = %+v, %v; want no area line", unassigned, err)
	}
	if _, err := svc.SetAdjustment(ctx, day, in("ATM-B", 50_000, 0), actor); !errors.Is(err, ErrFinalOrderLineNotFound) {
		t.Fatalf("unknown line: err = %v", err)
	}
	if _, err := svc.SetAdjustment(ctx, day.AddDate(0, 0, 1), in("ATM-B", 100_000, 0), actor); !errors.Is(err, ErrFinalOrderNotFound) {
		t.Fatalf("unknown order: err = %v", err)
	}

	// Orphans: the warning goes only with the last one.
	var orphan1, orphan2 int64
	const insOrphan = `INSERT INTO final_order_adjustments (final_order_id, terminal_id, denom, amount, reason, created_by)
		VALUES ($1, $2, 100000, 0, 'alasan penyesuaian', $3) RETURNING id`
	scan(&orphan1, insOrphan, order, "GONE-1", user)
	scan(&orphan2, insOrphan, order, "GONE-2", user)
	for i, id := range []int64{orphan1, orphan2} {
		if res, err := svc.CancelAdjustment(ctx, day, id, actor); err != nil || res.AreaLine != nil {
			t.Fatalf("cancel orphan = %+v, %v", res, err)
		}
		var warnings []string
		scan(&warnings, `SELECT warnings FROM final_orders WHERE id = $1`, order)
		if got := slices.Contains(warnings, finalOrderWarnOrphan); got != (i == 0) || !slices.Contains(warnings, "plan_missing") {
			t.Fatalf("warnings after cancel %d = %v", i+1, warnings)
		}
	}

	var sets, cancels int
	const countAudit = `SELECT count(*) FROM audit_logs WHERE entity_type = 'final_order' AND entity_id = $1 AND actor_id = $2
		AND action = $3 AND before IS NOT NULL AND after IS NOT NULL`
	scan(&sets, countAudit, order, user, "final_order_adjustment_set")
	scan(&cancels, countAudit, order, user, "final_order_adjustment_cancelled")
	if sets != 4 || cancels != 3 {
		t.Fatalf("audit rows set/cancel = %d/%d, want 4/3", sets, cancels)
	}

	exec(`UPDATE final_orders SET status = 'finalized', finalized_by = $2, finalized_at = now() WHERE id = $1`, order, user)
	if _, err := svc.SetAdjustment(ctx, day, in("ATM-B", 100_000, 0), actor); !errors.Is(err, ErrFinalOrderFinalized) {
		t.Fatalf("set on finalized: err = %v", err)
	}
	if _, err := svc.CancelAdjustment(ctx, day, small.Adjustment.ID, actor); !errors.Is(err, ErrFinalOrderFinalized) {
		t.Fatalf("cancel on finalized: err = %v", err)
	}
}
