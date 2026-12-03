package service

import (
	"fmt"
	"strings"
)

// ValidateFinalOrderAdjustment checks a manual final-order adjustment (Req 4.1,
// Property 8): amount ≥ 0 and a multiple of denom, reason 10–500 characters
// after trim. Returns the trimmed reason to store; a failure is a
// *ValidationError (422) naming the body field (`amount`, `denom`, `reason`).
func ValidateFinalOrderAdjustment(amount int64, denom int32, reason string) (string, error) {
	if denom <= 0 {
		return "", &ValidationError{Field: "denom", Message: "denominasi tidak valid"}
	}
	if amount < 0 {
		return "", &ValidationError{Field: "amount", Message: "tidak boleh negatif"}
	}
	if amount%int64(denom) != 0 {
		return "", &ValidationError{Field: "amount", Message: fmt.Sprintf("harus kelipatan %s", denomLabel(denom))}
	}
	r := strings.TrimSpace(reason)
	if n := len([]rune(r)); n < reasonMinLen || n > reasonMaxLen {
		return "", &ValidationError{Field: "reason", Message: fmt.Sprintf("wajib %d-%d karakter", reasonMinLen, reasonMaxLen)}
	}
	return r, nil
}
