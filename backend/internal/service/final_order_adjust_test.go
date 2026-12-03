package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Role and input are checked before any DB access: the nil pool would panic otherwise.
func TestFinalOrderAdjust_RejectsBeforeDB(t *testing.T) {
	s := NewFinalOrderService(nil, FinalOrderSettings{})
	ctx, day := context.Background(), time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	ok := SetAdjustmentInput{TerminalID: "ATM-B", Denom: 100_000, Amount: 120_000_000, Reason: "alasan penyesuaian"}

	for _, role := range []string{"ATM-SPV", "BRANCH-ATM-SPV", "ADMIN", "ACM-USER", ""} {
		if _, err := s.SetAdjustment(ctx, day, ok, Actor{UserID: 1, Role: role}); !errors.Is(err, ErrNotAuthorized) {
			t.Errorf("set as %q: err = %v, want ErrNotAuthorized", role, err)
		}
		if _, err := s.CancelAdjustment(ctx, day, 1, Actor{UserID: 1, Role: role}); !errors.Is(err, ErrNotAuthorized) {
			t.Errorf("cancel as %q: err = %v, want ErrNotAuthorized", role, err)
		}
	}

	cases := []struct {
		name, field string
		in          SetAdjustmentInput
	}{
		{"negative", "amount", SetAdjustmentInput{"ATM-B", 100_000, -100_000, ok.Reason}},
		{"not a multiple", "amount", SetAdjustmentInput{"ATM-B", 100_000, 150_000, ok.Reason}},
		{"overflow guard", "amount", SetAdjustmentInput{"ATM-B", 100_000, maxFinalOrderAdjustment + 100_000, ok.Reason}},
		{"denom 0", "denom", SetAdjustmentInput{"ATM-B", 0, 0, ok.Reason}},
		{"short reason", "reason", SetAdjustmentInput{"ATM-B", 100_000, 0, "   pendek   "}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.SetAdjustment(ctx, day, tc.in, Actor{UserID: 1, Role: roleAtmUser})
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.Field != tc.field {
				t.Fatalf("err = %v, want ValidationError on %s", err, tc.field)
			}
		})
	}
}

func TestFinalOrderAdjust_OutsideWindow(t *testing.T) {
	clock := func(h, m int) time.Time { return time.Date(0, 1, 1, h, m, 0, 0, time.UTC) }
	s := NewFinalOrderService(nil, FinalOrderSettings{AdjustFrom: clock(11, 45), AdjustTo: clock(12, 0)})
	// UTC instants: WIB = UTC+7.
	for utc, want := range map[string]bool{
		"04:44:59": true, "04:45:00": false, "04:50:00": false, "05:00:00": false, "05:00:01": true, "11:50:00": true,
	} {
		now, err := time.Parse(time.RFC3339, "2027-01-05T"+utc+"Z")
		if err != nil {
			t.Fatal(err)
		}
		s.now = func() time.Time { return now }
		if got := s.outsideAdjustWindow(); got != want {
			t.Errorf("%s UTC: outside = %v, want %v", utc, got, want)
		}
	}
}
