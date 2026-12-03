package service

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/cimb-niaga/cms/backend/internal/db"
)

// q12Inputs is the requirements.md Q12 example: area 7, ATM-A and ATM-B.
func q12Inputs(saldo map[int64]denomAmounts) *finalOrderInputs {
	id := int64(1)
	atms := mergeFinalOrderAtms(
		[]db.ListDmaaRowsForFileRow{
			{TerminalID: "ATM-B", Denom: 100_000, AmountReplenish: 150_000_000},
			{TerminalID: "ATM-A", Denom: 100_000, AmountReplenish: 200_000_000},
			{TerminalID: "ATM-A", Denom: 50_000, AmountReplenish: 50_000_000},
		},
		[]db.ListDmaaRowsForFileRow{{TerminalID: "ATM-A", Denom: 100_000, AmountReplenish: 100_000_000, AmountRefund: 9_000_000}})
	return &finalOrderInputs{dmaaFileID: &id, planID: &id, saldo: saldo,
		atms: withBranches(atms, map[string]int64{"ATM-A": 7, "ATM-B": 7})}
}

func TestMergeFinalOrderAtms(t *testing.T) {
	got := mergeFinalOrderAtms(
		[]db.ListDmaaRowsForFileRow{{TerminalID: "B", Denom: 100_000, AmountReplenish: 10, AmountRefund: 3}},
		[]db.ListDmaaRowsForFileRow{
			{TerminalID: "B", Denom: 100_000, AmountReplenish: 20, AmountRefund: 99}, // refund of H-1 ignored
			{TerminalID: "A", Denom: 50_000, AmountReplenish: 30},                    // plan only
		})
	want := []finalOrderAtm{
		{finalOrderKey: finalOrderKey{"A", 50_000}, plan: 30},
		{finalOrderKey: finalOrderKey{"B", 100_000}, forecast: 10, plan: 20, refund: 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v; want %+v", got, want)
	}
}

func TestSumAreaSaldo(t *testing.T) {
	vaults := []db.ListAtmVaultsForBranchesRow{
		{VendorVaultID: 1, VendorBranchID: 7}, {VendorVaultID: 2, VendorBranchID: 7}, // both known: summed
		{VendorVaultID: 3, VendorBranchID: 8}, {VendorVaultID: 4, VendorBranchID: 8}, // one unknown: whole area missing
		{VendorVaultID: 5, VendorBranchID: 9}, // no saldo row
	}
	got := sumAreaSaldo(vaults, []db.ListVaultSaldoRow{
		{VendorVaultID: 1, D100000: 100}, {VendorVaultID: 2, D100000: 50, D50000: 5},
		{VendorVaultID: 3, D100000: 100}, {VendorVaultID: 4, Unknown: true, D100000: 70},
	})
	if len(got) != 1 || got[7][100_000] != 150 || got[7][50_000] != 5 {
		t.Errorf("got %+v; want only area 7 = 150/5", got)
	}
}

func TestFinalOrderAreaLines_Q12(t *testing.T) {
	known := map[int64]denomAmounts{7: {100_000: 180_000_000, 50_000: 80_000_000}}
	adjB := []db.FinalOrderAdjustment{{TerminalID: "ATM-B", Denom: 100_000, Amount: 120_000_000}}
	type line struct {
		final, plan, refund, saldo, raw, need int64
		status                                string
		missing                               bool
	}
	surplus50 := line{50_000_000, 0, 0, 80_000_000, -30_000_000, 0, AreaStatusSaldoCukup, false}
	tests := []struct {
		name          string
		saldo         map[int64]denomAmounts
		adj           []db.FinalOrderAdjustment
		want50, want1 line
	}{
		{"plain", known, nil, surplus50,
			line{350_000_000, 100_000_000, 0, 180_000_000, 270_000_000, 270_000_000, AreaStatusPerluIsi, false}},
		{"rounded up", map[int64]denomAmounts{7: {100_000: 180_050_000, 50_000: 80_000_000}}, nil, surplus50,
			line{350_000_000, 100_000_000, 0, 180_050_000, 269_950_000, 270_000_000, AreaStatusPerluIsi, false}},
		{"adjusted", known, adjB, surplus50,
			line{320_000_000, 100_000_000, 0, 180_000_000, 240_000_000, 240_000_000, AreaStatusPerluIsi, false}},
		{"adjusted to zero", known, []db.FinalOrderAdjustment{{TerminalID: "ATM-B", Denom: 100_000}}, surplus50,
			line{200_000_000, 100_000_000, 0, 180_000_000, 120_000_000, 120_000_000, AreaStatusPerluIsi, false}},
		{"dsr missing = full order", nil, nil, line{50_000_000, 0, 0, 0, 50_000_000, 50_000_000, AreaStatusPerluIsi, true},
			line{350_000_000, 100_000_000, 0, 0, 450_000_000, 450_000_000, AreaStatusPerluIsi, true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := finalOrderAreaLines(q12Inputs(tt.saldo), tt.adj)
			if len(got) != 2 || got[0].Denom != 50_000 || got[1].Denom != 100_000 {
				t.Fatalf("lines = %+v; want 50k then 100k", got)
			}
			for i, want := range []line{tt.want50, tt.want1} {
				g := got[i]
				if l := (line{g.FinalTotal, g.PlanTotal, g.RefundTotal, g.SaldoDsr, g.RawNeed, g.AreaNeed, g.Status, g.DsrMissing}); l != want {
					t.Errorf("denom %d = %+v; want %+v", g.Denom, l, want)
				}
			}
		})
	}
}

func TestFinalOrderAreaLines_SkipsUnassigned(t *testing.T) {
	in := &finalOrderInputs{atms: []finalOrderAtm{{finalOrderKey: finalOrderKey{"X", 100_000}, forecast: 100_000}}}
	if got := finalOrderAreaLines(in, nil); len(got) != 0 {
		t.Errorf("unassigned ATM counted in area lines: %+v", got)
	}
}

func TestFinalOrderWarnings(t *testing.T) {
	if got := finalOrderWarnings(q12Inputs(nil), nil); got == nil || len(got) != 0 {
		t.Errorf("clean order: %#v; want empty non-nil", got)
	}
	in := &finalOrderInputs{atms: []finalOrderAtm{{finalOrderKey: finalOrderKey{"X", 100_000}}}}
	got := finalOrderWarnings(in, []db.FinalOrderAdjustment{{TerminalID: "GONE", Denom: 100_000}})
	want := []string{"dmaa_missing", "plan_missing", "atm_unassigned", "adjustment_orphan"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v; want %v", got, want)
	}
}

func TestFinalOrderCheckCalculate(t *testing.T) {
	start := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	on := NewFinalOrderService(nil, FinalOrderSettings{StartDate: &start})
	off := NewFinalOrderService(nil, FinalOrderSettings{})
	user := &Actor{UserID: 1, Role: "ATM-USER"}
	tests := []struct {
		name    string
		svc     *FinalOrderService
		day     time.Time
		trigger string
		actor   *Actor
		want    error
	}{
		{"schedule on start date", on, start, FinalOrderTriggerSchedule, nil, nil},
		{"before start date", on, start.AddDate(0, 0, -1), FinalOrderTriggerSchedule, nil, ErrFinalOrderDisabled},
		{"feature off", off, start, FinalOrderTriggerDsrCommit, nil, ErrFinalOrderDisabled},
		{"manual ATM-USER", on, start, FinalOrderTriggerManual, user, nil},
		{"manual ATM-SPV", on, start, FinalOrderTriggerManual, &Actor{Role: "ATM-SPV"}, nil},
		{"manual ADMIN", on, start, FinalOrderTriggerManual, &Actor{Role: "ADMIN"}, ErrNotAuthorized},
		{"manual BRANCH-ATM-SPV", on, start, FinalOrderTriggerManual, &Actor{Role: "BRANCH-ATM-SPV"}, ErrNotAuthorized},
		{"manual without actor", on, start, FinalOrderTriggerManual, nil, ErrNotAuthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.svc.checkCalculate(tt.day, tt.trigger, tt.actor); !errors.Is(err, tt.want) {
				t.Errorf("got %v; want %v", err, tt.want)
			}
		})
	}
	if on.checkCalculate(start, "cron", nil) == nil || on.checkCalculate(start, FinalOrderTriggerSchedule, user) == nil {
		t.Error("unknown trigger / schedule with actor must fail")
	}
}
