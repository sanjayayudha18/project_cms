package main

import (
	"strings"
	"testing"
	"time"
)

func TestLoadFinalOrderConfig(t *testing.T) {
	t.Run("defaults when env vars unset", func(t *testing.T) {
		t.Setenv("FINAL_ORDER_START_DATE", "")
		t.Setenv("FINAL_ORDER_CALC_TIME", "")
		t.Setenv("FINAL_ORDER_ADJUST_WINDOW", "")
		t.Setenv("FINAL_ORDER_PUBLISH_TIME", "")

		cfg, err := loadFinalOrderConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.StartDate != nil {
			t.Errorf("StartDate = %v, want nil", cfg.StartDate)
		}
		if got := cfg.CalcTime.Format("15:04"); got != "09:30" {
			t.Errorf("CalcTime = %q, want 09:30", got)
		}
		if got := cfg.AdjustFrom.Format("15:04"); got != "11:45" {
			t.Errorf("AdjustFrom = %q, want 11:45", got)
		}
		if got := cfg.AdjustTo.Format("15:04"); got != "12:00" {
			t.Errorf("AdjustTo = %q, want 12:00", got)
		}
		if got := cfg.PublishTime.Format("15:04"); got != "12:30" {
			t.Errorf("PublishTime = %q, want 12:30", got)
		}
	})

	t.Run("custom valid settings", func(t *testing.T) {
		t.Setenv("FINAL_ORDER_START_DATE", "2026-12-01")
		t.Setenv("FINAL_ORDER_CALC_TIME", "10:00")
		t.Setenv("FINAL_ORDER_ADJUST_WINDOW", "11:00-11:30")
		t.Setenv("FINAL_ORDER_PUBLISH_TIME", "13:00")

		cfg, err := loadFinalOrderConfig()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		if cfg.StartDate == nil || !cfg.StartDate.Equal(wantStart) {
			t.Errorf("StartDate = %v, want %v", cfg.StartDate, wantStart)
		}
		if got := cfg.CalcTime.Format("15:04"); got != "10:00" {
			t.Errorf("CalcTime = %q, want 10:00", got)
		}
		if got := cfg.AdjustFrom.Format("15:04"); got != "11:00" {
			t.Errorf("AdjustFrom = %q, want 11:00", got)
		}
		if got := cfg.AdjustTo.Format("15:04"); got != "11:30" {
			t.Errorf("AdjustTo = %q, want 11:30", got)
		}
		if got := cfg.PublishTime.Format("15:04"); got != "13:00" {
			t.Errorf("PublishTime = %q, want 13:00", got)
		}
	})

	cases := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "invalid start date",
			env:     map[string]string{"FINAL_ORDER_START_DATE": "01-12-2026"},
			wantErr: "FINAL_ORDER_START_DATE must be YYYY-MM-DD",
		},
		{
			name:    "invalid calc time",
			env:     map[string]string{"FINAL_ORDER_CALC_TIME": "25:00"},
			wantErr: "FINAL_ORDER_CALC_TIME must be HH:MM",
		},
		{
			name:    "invalid publish time",
			env:     map[string]string{"FINAL_ORDER_PUBLISH_TIME": "bad"},
			wantErr: "FINAL_ORDER_PUBLISH_TIME must be HH:MM",
		},
		{
			name:    "adjust window missing dash",
			env:     map[string]string{"FINAL_ORDER_ADJUST_WINDOW": "11:45"},
			wantErr: "FINAL_ORDER_ADJUST_WINDOW must be HH:MM-HH:MM",
		},
		{
			name:    "adjust window bad start",
			env:     map[string]string{"FINAL_ORDER_ADJUST_WINDOW": "bad-12:00"},
			wantErr: "FINAL_ORDER_ADJUST_WINDOW must be HH:MM",
		},
		{
			name:    "adjust window bad end",
			env:     map[string]string{"FINAL_ORDER_ADJUST_WINDOW": "11:45-bad"},
			wantErr: "FINAL_ORDER_ADJUST_WINDOW must be HH:MM",
		},
		{
			name:    "adjust window start not before end",
			env:     map[string]string{"FINAL_ORDER_ADJUST_WINDOW": "12:00-11:45"},
			wantErr: "FINAL_ORDER_ADJUST_WINDOW start must be before end",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("FINAL_ORDER_START_DATE", "")
			t.Setenv("FINAL_ORDER_CALC_TIME", "")
			t.Setenv("FINAL_ORDER_ADJUST_WINDOW", "")
			t.Setenv("FINAL_ORDER_PUBLISH_TIME", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := loadFinalOrderConfig()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
