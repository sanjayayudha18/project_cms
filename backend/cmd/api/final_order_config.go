package main

import (
	"fmt"
	"strings"
	"time"
)

// finalOrderConfig holds the FINAL_ORDER_* settings (.kiro/specs/final-replenish-order/).
// ATM-only, so it lives here like the DSR_* and NOTIFICATION_* settings, not in pkg/config.
type finalOrderConfig struct {
	StartDate   *time.Time // nil = feature off (FINAL_ORDER_START_DATE empty)
	CalcTime    time.Time  // time of day only (FINAL_ORDER_CALC_TIME, default 09:30)
	AdjustFrom  time.Time  // FINAL_ORDER_ADJUST_WINDOW start (default 11:45)
	AdjustTo    time.Time  // FINAL_ORDER_ADJUST_WINDOW end (default 12:00)
	PublishTime time.Time  // FINAL_ORDER_PUBLISH_TIME (default 12:30)
}

// loadFinalOrderConfig reads and validates the FINAL_ORDER_* env vars.
// A bad value returns an error so the caller stops the service at start.
func loadFinalOrderConfig() (*finalOrderConfig, error) {
	cfg := &finalOrderConfig{}

	if raw := getenvDefault("FINAL_ORDER_START_DATE", ""); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, fmt.Errorf("FINAL_ORDER_START_DATE must be YYYY-MM-DD: %w", err)
		}
		cfg.StartDate = &d
	}

	var err error
	if cfg.CalcTime, err = parseClock("FINAL_ORDER_CALC_TIME", "09:30"); err != nil {
		return nil, err
	}
	if cfg.PublishTime, err = parseClock("FINAL_ORDER_PUBLISH_TIME", "12:30"); err != nil {
		return nil, err
	}

	window := getenvDefault("FINAL_ORDER_ADJUST_WINDOW", "11:45-12:00")
	from, to, ok := strings.Cut(window, "-")
	if !ok {
		return nil, fmt.Errorf("FINAL_ORDER_ADJUST_WINDOW must be HH:MM-HH:MM, got %q", window)
	}
	if cfg.AdjustFrom, err = parseClockValue("FINAL_ORDER_ADJUST_WINDOW", from); err != nil {
		return nil, err
	}
	if cfg.AdjustTo, err = parseClockValue("FINAL_ORDER_ADJUST_WINDOW", to); err != nil {
		return nil, err
	}
	if !cfg.AdjustFrom.Before(cfg.AdjustTo) {
		return nil, fmt.Errorf("FINAL_ORDER_ADJUST_WINDOW start must be before end, got %q", window)
	}
	return cfg, nil
}

// parseClock reads HH:MM from key, falling back to def when unset.
func parseClock(key, def string) (time.Time, error) {
	return parseClockValue(key, getenvDefault(key, def))
}

func parseClockValue(key, raw string) (time.Time, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, fmt.Errorf("%s must be HH:MM, got %q", key, raw)
	}
	return t, nil
}
