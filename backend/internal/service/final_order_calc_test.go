package service

import (
	"testing"

	"pgregory.net/rapid"
)

// Fixed cases = the Q12 numeric example in
// .kiro/specs/final-replenish-order/requirements.md (area ABA-MDN, H 2027-01-05).
func TestComputeAreaNeed_Q12(t *testing.T) {
	tests := []struct {
		name string
		in   AreaInput
		want AreaResult
	}{
		{
			name: "100k perlu isi 270.000.000",
			in:   AreaInput{FinalTotal: 350_000_000, PlanTotal: 100_000_000, SaldoDSR: 180_000_000, Denom: 100_000},
			want: AreaResult{Raw: 270_000_000, Need: 270_000_000, Status: AreaStatusPerluIsi},
		},
		{
			name: "50k saldo cukup surplus 30.000.000",
			in:   AreaInput{FinalTotal: 50_000_000, SaldoDSR: 80_000_000, Denom: 50_000},
			want: AreaResult{Raw: -30_000_000, Need: 0, Status: AreaStatusSaldoCukup, Surplus: 30_000_000},
		},
		{
			name: "100k saldo 180.050.000 rounds 269.950.000 up to 270.000.000",
			in:   AreaInput{FinalTotal: 350_000_000, PlanTotal: 100_000_000, SaldoDSR: 180_050_000, Denom: 100_000},
			want: AreaResult{Raw: 269_950_000, Need: 270_000_000, Status: AreaStatusPerluIsi},
		},
		{
			name: "100k after ATM-B adjusted to 120.000.000 needs 240.000.000",
			in:   AreaInput{FinalTotal: 200_000_000 + 120_000_000, PlanTotal: 100_000_000, SaldoDSR: 180_000_000, Denom: 100_000},
			want: AreaResult{Raw: 240_000_000, Need: 240_000_000, Status: AreaStatusPerluIsi},
		},
		{
			name: "raw exactly 0 is saldo cukup with no surplus",
			in:   AreaInput{FinalTotal: 100_000_000, SaldoDSR: 100_000_000, Denom: 100_000},
			want: AreaResult{Raw: 0, Need: 0, Status: AreaStatusSaldoCukup},
		},
		{
			name: "refund is subtracted",
			in:   AreaInput{FinalTotal: 300_000_000, PlanTotal: 50_000_000, SaldoDSR: 100_000_000, RefundTotal: 20_000_000, Denom: 50_000},
			want: AreaResult{Raw: 230_000_000, Need: 230_000_000, Status: AreaStatusPerluIsi},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ComputeAreaNeed(tt.in); got != tt.want {
				t.Errorf("ComputeAreaNeed(%+v) = %+v; want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestComputeAreaNeed_PanicsOnNonPositiveDenom(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic for denom 0")
		}
	}()
	ComputeAreaNeed(AreaInput{FinalTotal: 1, Denom: 0})
}

// Property 1 (design.md): Rumus kebutuhan area. Validates Req 3.1–3.4.
func TestProperty1_ComputeAreaNeed(t *testing.T) {
	const maxAmount = 1_000_000_000_000_000 // Rp 10^15, far above any area order
	rapid.Check(t, func(rt *rapid.T) {
		in := AreaInput{
			FinalTotal:  rapid.Int64Range(0, maxAmount).Draw(rt, "final"),
			PlanTotal:   rapid.Int64Range(0, maxAmount).Draw(rt, "plan"),
			SaldoDSR:    rapid.Int64Range(0, maxAmount).Draw(rt, "saldo"),
			RefundTotal: rapid.Int64Range(0, maxAmount).Draw(rt, "refund"),
			Denom:       rapid.SampledFrom([]int64{1, 3, 7_777, 20_000, 50_000, 100_000}).Draw(rt, "denom"),
		}
		got := ComputeAreaNeed(in)

		raw := in.FinalTotal + in.PlanTotal - (in.SaldoDSR + in.RefundTotal)
		if got.Raw != raw {
			rt.Fatalf("Raw = %d; want %d", got.Raw, raw)
		}
		if raw <= 0 {
			if got.Need != 0 || got.Status != AreaStatusSaldoCukup || got.Surplus != -raw {
				rt.Fatalf("raw %d ≤ 0: got %+v; want need 0, saldo_cukup, surplus %d", raw, got, -raw)
			}
			return
		}
		if got.Status != AreaStatusPerluIsi || got.Surplus != 0 {
			rt.Fatalf("raw %d > 0: got %+v; want perlu_isi, surplus 0", raw, got)
		}
		// Smallest multiple of denom ≥ raw.
		if got.Need%in.Denom != 0 || got.Need < raw || got.Need-in.Denom >= raw {
			rt.Fatalf("Need %d is not the smallest multiple of %d ≥ %d", got.Need, in.Denom, raw)
		}
	})
}
