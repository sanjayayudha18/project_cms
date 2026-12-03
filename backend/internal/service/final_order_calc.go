package service

// Area need statuses (final_order_area_lines.status).
const (
	AreaStatusPerluIsi   = "perlu_isi"
	AreaStatusSaldoCukup = "saldo_cukup"
)

// AreaInput holds the per Area × denom totals in whole rupiah (spec
// final-replenish-order, Req 3). Denom must be > 0.
type AreaInput struct {
	FinalTotal  int64 // Σ ATM_Final_Amount
	PlanTotal   int64 // Σ Plan_Replenish
	SaldoDSR    int64
	RefundTotal int64
	Denom       int64
}

// AreaResult is the computed vault refill need for one Area × denom.
type AreaResult struct {
	Raw     int64  // final + plan − (saldo + refund); may be negative
	Need    int64  // 0, or Raw rounded up to a multiple of Denom
	Status  string // AreaStatusPerluIsi | AreaStatusSaldoCukup
	Surplus int64  // −Raw when Raw ≤ 0, else 0
}

// ComputeAreaNeed applies FSD v1.0 §3 step 8 per Area × denom with integer
// arithmetic only (Req 3.1–3.4). It panics on Denom ≤ 0, which the DB CHECK
// (denom > 0) already rules out.
func ComputeAreaNeed(in AreaInput) AreaResult {
	if in.Denom <= 0 {
		panic("ComputeAreaNeed: denom must be > 0")
	}
	raw := in.FinalTotal + in.PlanTotal - (in.SaldoDSR + in.RefundTotal)
	if raw <= 0 {
		return AreaResult{Raw: raw, Need: 0, Status: AreaStatusSaldoCukup, Surplus: -raw}
	}
	need := raw
	if r := raw % in.Denom; r != 0 {
		need = raw + in.Denom - r
	}
	return AreaResult{Raw: raw, Need: need, Status: AreaStatusPerluIsi}
}
