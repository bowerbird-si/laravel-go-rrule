package rrule_test

import (
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func assertMonotonicAndZeroNanos(t *testing.T, occs []time.Time, limit int) {
	t.Helper()
	if len(occs) > limit {
		t.Fatalf("got %d occurrences, exceeds limit %d", len(occs), limit)
	}
	for i, occ := range occs {
		if occ.Nanosecond() != 0 {
			t.Fatalf("occ[%d] has non-zero nanoseconds: %v", i, occ)
		}
		if i > 0 && !occ.After(occs[i-1]) {
			t.Fatalf("occurrences not strictly increasing at %d: %v <= %v", i, occ, occs[i-1])
		}
	}
}

func FuzzParse(f *testing.F) {
	seeds := []string{
		"FREQ=DAILY;COUNT=5",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=1,3;BYDAY=3TU,-3TH;COUNT=3",
		"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3",
		"DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=DAILY;BYHOUR=2,3;BYMINUTE=0,30;COUNT=5",
		"DTSTART:20000229T000000Z\nRRULE:FREQ=YEARLY;BYWEEKNO=1,52,-1;BYDAY=MO;COUNT=3",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1",
		"FREQ=HOURLY;INTERVAL=999999999;COUNT=2",
		"DTSTART;TZID=../../../etc/passwd:20260101T000000\nRRULE:FREQ=DAILY",
		"DTSTART:19970902\nRRULE:FREQ=DAILY;UNTIL=19970910",
		"RRULE:FREQ=MONTHLY;DTSTART=20170201T010000Z;UNTIL=20170228T030000Z;BYDAY=TU",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		r, err := rrule.Parse(input,
			rrule.WithMaxOccurrences(20),
			rrule.WithMaxIterations(5000),
		)
		if err != nil {
			return
		}
		occs, occErr := r.Occurrences(10)
		if occErr == nil {
			assertMonotonicAndZeroNanos(t, occs, 10)
			if len(occs) > 0 {
				ok, err := r.OccursAt(occs[0])
				if err == nil && !ok {
					t.Fatalf("OccursAt(%v) = false for first emitted occurrence of %q", occs[0], r.RFCString(true))
				}
			}
		}
		_ = r.RFCString(true)
		_ = r.RFCString(false)
		_, _ = r.HumanReadable()
	})
}

func FuzzParseSet(f *testing.F) {
	seeds := []string{
		"DTSTART:19970901T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:19970902T090000Z\nRDATE:19970905T090000Z",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY\nEXRULE:FREQ=DAILY",
		"EXDATE;TZID=W. Europe Standard Time:20230915T222222\nDTSTART;TZID=Europe/Berlin:20230914T222222\nRRULE:FREQ=DAILY;COUNT=3",
		"RDATE;VALUE=PERIOD:19960403T020000Z/19960403T040000Z",
		"DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=DAILY;BYHOUR=2,3;BYMINUTE=0,30;COUNT=4\nEXDATE;TZID=America/New_York:20260308T030000",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		set, err := rrule.ParseSet(input,
			rrule.WithMaxOccurrences(20),
			rrule.WithMaxIterations(5000),
		)
		if err != nil {
			return
		}
		occs, occErr := set.Occurrences(10)
		if occErr == nil {
			assertMonotonicAndZeroNanos(t, occs, 10)
			exDates := set.ExDates()
			exRules := set.ExRules()
			for _, occ := range occs {
				for _, ex := range exDates {
					if occ.Equal(ex) {
						t.Fatalf("excluded date %v yielded by RSet", occ)
					}
				}
				for _, exr := range exRules {
					if hit, err := exr.OccursAt(occ); err == nil && hit {
						t.Fatalf("EXRULE-excluded date %v yielded by RSet", occ)
					}
				}
			}
		}
	})
}

func FuzzParseRFC(f *testing.F) {
	seeds := []string{
		"FREQ=DAILY;COUNT=3",
		"DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260102T000000Z",
		"RRULE:FREQ=DAILY;COUNT=2\nRRULE:FREQ=WEEKLY;COUNT=2",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		rec, err := rrule.ParseRFC(input,
			rrule.WithMaxOccurrences(20),
			rrule.WithMaxIterations(5000),
		)
		if err != nil {
			return
		}
		occs, occErr := rec.Occurrences(10)
		if occErr == nil {
			assertMonotonicAndZeroNanos(t, occs, 10)
		}
	})
}

func FuzzParseDate(f *testing.F) {
	seeds := []struct {
		input string
		tz    string
	}{
		{"2026-01-15 09:30:00", "UTC"},
		{"2023-04-27 12:13:14.567890", "UTC"},
		{"20260115T083045Z", "UTC"},
		{"2026-03-08 02:30:00", "America/New_York"},
		{"2026-11-01T01:30:00-05:00", "America/New_York"},
		{"20260308T023000", "America/New_York"},
		{"not-a-date", "UTC"},
		{"next Monday", "UTC"},
		{"", "UTC"},
	}
	for _, s := range seeds {
		f.Add(s.input, s.tz)
	}

	f.Fuzz(func(t *testing.T, input, tz string) {
		loc, err := rrule.ParseTimeZone(tz)
		if err != nil {
			loc = time.UTC
		}
		dt, err := rrule.ParseDate(input, loc)
		if err != nil {
			return
		}
		if dt.Nanosecond() != 0 {
			t.Fatalf("ParseDate(%q) returned non-zero nanoseconds: %v", input, dt)
		}
	})
}

func FuzzNewFromMap(f *testing.F) {
	f.Add("DAILY", int64(1), int64(3), int64(1700000000), "MO,WE,FR", "1,15", "MO")
	f.Add("MONTHLY", int64(2), int64(5), int64(1767225600), "1MO,-1FR", "", "SU")
	f.Add("YEARLY", int64(1), int64(2), int64(-62135596800), "", "29", "MO")
	f.Add("INVALID", int64(-1), int64(0), int64(1<<60), "99XX", "0,99", "XX")

	f.Fuzz(func(t *testing.T, freq string, interval, count, ts int64, byday, bymonthday, wkst string) {
		m := map[string]any{
			"FREQ":       freq,
			"INTERVAL":   interval,
			"COUNT":      count,
			"DTSTART":    ts,
			"BYDAY":      byday,
			"BYMONTHDAY": bymonthday,
			"WKST":       wkst,
		}
		r, err := rrule.NewFromMap(m,
			rrule.WithMaxOccurrences(20),
			rrule.WithMaxIterations(5000),
		)
		if err != nil {
			return
		}
		occs, occErr := r.Occurrences(10)
		if occErr == nil {
			assertMonotonicAndZeroNanos(t, occs, 10)
		}
	})
}

func FuzzHumanReadable(f *testing.F) {
	f.Add("en", "en")
	f.Add("fr_BE", "en")
	f.Add("he", "en")
	f.Add("ja", "en")
	f.Add("C.UTF-8", "en")
	f.Add("xx", "")
	f.Add("../../../etc/passwd", "en")

	r, err := rrule.Parse("DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=5")
	if err != nil {
		f.Fatalf("Parse seed rule: %v", err)
	}

	f.Fuzz(func(t *testing.T, locale, fallback string) {
		_, _ = r.HumanReadable(rrule.WithLocale(locale), rrule.WithFallbackLocale(fallback))
	})
}

func FuzzParseTimeZone(f *testing.F) {
	seeds := []string{
		"UTC",
		"America/New_York",
		"W. Europe Standard Time",
		"+02:00",
		"-0500",
		"+-1:00",
		"../../../etc/passwd",
		"/etc/passwd",
		"a\x00b",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, tzid string) {
		_, _ = rrule.ParseTimeZone(tzid)
	})
}
