package service

import "time"

// Workday (final-replenish-order Req 1.1, 1.2): Monday–Friday that is not an active row of
// `holidays` (migration 031). Pure date helpers; the caller loads the active holiday dates.
// Dates are compared by calendar date in the value's own location (pass WIB dates); results are
// midnight UTC of that calendar date, the same shape pgtype.Date scans into.

// HolidaySet holds active holiday dates by calendar date. The zero value (nil) means no holidays.
type HolidaySet map[string]struct{}

// NewHolidaySet builds a set from active holiday dates.
func NewHolidaySet(dates []time.Time) HolidaySet {
	s := make(HolidaySet, len(dates))
	for _, d := range dates {
		s[d.Format(time.DateOnly)] = struct{}{}
	}
	return s
}

// IsWorkday reports whether d is Monday–Friday and not in holidays.
func IsWorkday(d time.Time, holidays HolidaySet) bool {
	if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	_, off := holidays[d.Format(time.DateOnly)]
	return !off
}

// NextWorkday returns the first Workday strictly after d.
func NextWorkday(d time.Time, holidays HolidaySet) time.Time {
	return stepWorkday(d, 1, holidays)
}

// PrevWorkday returns the last Workday strictly before d.
func PrevWorkday(d time.Time, holidays HolidaySet) time.Time {
	return stepWorkday(d, -1, holidays)
}

// stepWorkday terminates: holidays is finite, so a weekday outside it is always reached.
func stepWorkday(d time.Time, step int, holidays HolidaySet) time.Time {
	day := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	for {
		day = day.AddDate(0, 0, step)
		if IsWorkday(day, holidays) {
			return day
		}
	}
}
