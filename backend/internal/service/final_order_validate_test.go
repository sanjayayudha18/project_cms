package service

import (
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func TestValidateFinalOrderAdjustment(t *testing.T) {
	okReason := "ATM sepi, kurangi"
	tests := []struct {
		name       string
		amount     int64
		denom      int32
		reason     string
		wantField  string // "" = valid
		wantReason string
	}{
		{"valid", 240_000_000, 100_000, okReason, "", okReason},
		{"zero amount valid", 0, 50_000, okReason, "", okReason},
		{"reason trimmed", 100_000, 100_000, "  " + okReason + "\n", "", okReason},
		{"negative amount", -100_000, 100_000, okReason, "amount", ""},
		{"not multiple of denom", 150_000, 100_000, okReason, "amount", ""},
		{"denom zero", 100_000, 0, okReason, "denom", ""},
		{"denom negative", 100_000, -50_000, okReason, "denom", ""},
		{"reason 9 chars", 100_000, 100_000, "123456789", "reason", ""},
		{"reason 10 chars", 100_000, 100_000, "1234567890", "", "1234567890"},
		{"reason blank padded", 100_000, 100_000, "   12345   ", "reason", ""},
		{"reason 500 runes", 100_000, 100_000, strings.Repeat("é", 500), "", strings.Repeat("é", 500)},
		{"reason 501 runes", 100_000, 100_000, strings.Repeat("é", 501), "reason", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateFinalOrderAdjustment(tt.amount, tt.denom, tt.reason)
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != tt.wantReason {
					t.Errorf("reason = %q; want %q", got, tt.wantReason)
				}
				return
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("want *ValidationError, got %v", err)
			}
			if ve.Field != tt.wantField {
				t.Errorf("field = %q; want %q", ve.Field, tt.wantField)
			}
		})
	}
}

// Property 8: set adjustment succeeds only when amount ≥ 0, amount % denom = 0
// and 10 ≤ len(trim(reason)) ≤ 500. Validates: Requirements 4.1.
func TestValidateFinalOrderAdjustmentProperty8(t *testing.T) {
	denoms := []int32{100_000, 50_000, 20_000, 10_000, 5_000, 2_000, 1_000}
	rapid.Check(t, func(rt *rapid.T) {
		denom := rapid.SampledFrom(denoms).Draw(rt, "denom")
		var amount int64
		if rapid.Bool().Draw(rt, "multiple") {
			amount = rapid.Int64Range(-1_000_000, 1_000_000).Draw(rt, "k") * int64(denom)
		} else {
			amount = rapid.Int64Range(-1e12, 1e12).Draw(rt, "amount")
		}
		pad := rapid.StringMatching(`[ \t\n]{0,3}`).Draw(rt, "pad")
		body := rapid.StringMatching(`[a-zA-Zé0-9]([a-zA-Zé0-9 ]{0,600}[a-zA-Zé0-9])?`).Draw(rt, "body")
		reason := pad + body + pad

		n := len([]rune(body))
		want := amount >= 0 && amount%int64(denom) == 0 && n >= 10 && n <= 500

		got, err := ValidateFinalOrderAdjustment(amount, denom, reason)
		if want != (err == nil) {
			rt.Fatalf("amount=%d denom=%d len=%d: valid=%v, err=%v", amount, denom, n, want, err)
		}
		if err == nil && got != body {
			rt.Fatalf("reason not trimmed: %q", got)
		}
		var ve *ValidationError
		if err != nil && !errors.As(err, &ve) {
			rt.Fatalf("want *ValidationError, got %T", err)
		}
	})
}
