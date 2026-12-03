package service

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

func wd(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestNextPrevWorkday(t *testing.T) {
	// 2026-03-18..20 Wed–Fri consecutive holidays; 2026-12-25 Fri, 2027-01-01 Fri year end.
	holidays := NewHolidaySet([]time.Time{
		wd("2026-03-18"), wd("2026-03-19"), wd("2026-03-20"),
		wd("2026-12-25"), wd("2027-01-01"),
	})
	tests := []struct {
		name      string
		d         string
		next, prv string
	}{
		{"plain weekday", "2026-03-10", "2026-03-11", "2026-03-09"},
		{"friday skips weekend", "2026-03-13", "2026-03-16", "2026-03-12"},
		{"monday prev is friday", "2026-03-16", "2026-03-17", "2026-03-13"},
		{"consecutive holidays + weekend", "2026-03-17", "2026-03-23", "2026-03-16"},
		{"inside holiday run", "2026-03-19", "2026-03-23", "2026-03-17"},
		{"after holiday run", "2026-03-23", "2026-03-24", "2026-03-17"},
		{"saturday", "2026-03-21", "2026-03-23", "2026-03-17"},
		{"christmas eve", "2026-12-24", "2026-12-28", "2026-12-23"},
		{"monday after christmas", "2026-12-28", "2026-12-29", "2026-12-24"},
		{"year end crosses into next year", "2026-12-31", "2027-01-04", "2026-12-30"},
		{"first workday of year", "2027-01-04", "2027-01-05", "2026-12-31"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NextWorkday(wd(tt.d), holidays); !got.Equal(wd(tt.next)) {
				t.Errorf("NextWorkday(%s) = %s, want %s", tt.d, got.Format(time.DateOnly), tt.next)
			}
			if got := PrevWorkday(wd(tt.d), holidays); !got.Equal(wd(tt.prv)) {
				t.Errorf("PrevWorkday(%s) = %s, want %s", tt.d, got.Format(time.DateOnly), tt.prv)
			}
		})
	}
}

func TestIsWorkday(t *testing.T) {
	holidays := NewHolidaySet([]time.Time{wd("2027-01-01")})
	tests := []struct {
		d    string
		want bool
	}{
		{"2026-12-31", true},  // Thu
		{"2027-01-01", false}, // Fri holiday
		{"2027-01-02", false}, // Sat
		{"2027-01-03", false}, // Sun
		{"2027-01-04", true},  // Mon
	}
	for _, tt := range tests {
		if got := IsWorkday(wd(tt.d), holidays); got != tt.want {
			t.Errorf("IsWorkday(%s) = %v, want %v", tt.d, got, tt.want)
		}
	}
	if !IsWorkday(wd("2027-01-01"), nil) {
		t.Error("nil HolidaySet must mean no holidays")
	}
}

func TestWorkdayUsesCalendarDateOfLocation(t *testing.T) {
	wib := time.FixedZone("WIB", 7*3600)
	// 2026-12-31 06:00 WIB = 2026-12-30 23:00 UTC; the WIB calendar date (Thu 31 Dec) must win.
	d := time.Date(2026, 12, 31, 6, 0, 0, 0, wib)
	holidays := NewHolidaySet([]time.Time{wd("2027-01-01")})
	if got := NextWorkday(d, holidays); !got.Equal(wd("2027-01-04")) {
		t.Errorf("NextWorkday = %s, want 2027-01-04", got.Format(time.DateOnly))
	}
	if got := PrevWorkday(d, holidays); !got.Equal(wd("2026-12-30")) {
		t.Errorf("PrevWorkday = %s, want 2026-12-30", got.Format(time.DateOnly))
	}
}

// Property 3 (date part): for any H and holiday set, T = NextWorkday(H) is the first Workday after H,
// PrevWorkday(H) the last Workday before H, and PrevWorkday(T) == H when H is a Workday.
func TestWorkdayProperty3(t *testing.T) {
	base := wd("2026-01-01")
	rapid.Check(t, func(rt *rapid.T) {
		offsets := rapid.SliceOfN(rapid.IntRange(0, 60), 0, 40).Draw(rt, "holidayOffsets")
		dates := make([]time.Time, len(offsets))
		for i, o := range offsets {
			dates[i] = base.AddDate(0, 0, o)
		}
		holidays := NewHolidaySet(dates)
		h := base.AddDate(0, 0, rapid.IntRange(0, 60).Draw(rt, "h"))

		next := NextWorkday(h, holidays)
		if !next.After(h) || !IsWorkday(next, holidays) {
			rt.Fatalf("NextWorkday(%s) = %s: not a later Workday", h.Format(time.DateOnly), next.Format(time.DateOnly))
		}
		for d := h.AddDate(0, 0, 1); d.Before(next); d = d.AddDate(0, 0, 1) {
			if IsWorkday(d, holidays) {
				rt.Fatalf("NextWorkday(%s) = %s skipped Workday %s", h.Format(time.DateOnly), next.Format(time.DateOnly), d.Format(time.DateOnly))
			}
		}

		prev := PrevWorkday(h, holidays)
		if !prev.Before(h) || !IsWorkday(prev, holidays) {
			rt.Fatalf("PrevWorkday(%s) = %s: not an earlier Workday", h.Format(time.DateOnly), prev.Format(time.DateOnly))
		}
		for d := prev.AddDate(0, 0, 1); d.Before(h); d = d.AddDate(0, 0, 1) {
			if IsWorkday(d, holidays) {
				rt.Fatalf("PrevWorkday(%s) = %s skipped Workday %s", h.Format(time.DateOnly), prev.Format(time.DateOnly), d.Format(time.DateOnly))
			}
		}

		if IsWorkday(h, holidays) && !PrevWorkday(next, holidays).Equal(h) {
			rt.Fatalf("PrevWorkday(NextWorkday(%s)) != %s", h.Format(time.DateOnly), h.Format(time.DateOnly))
		}
	})
}
