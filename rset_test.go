package rrule_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func TestRSetCombinedRFC(t *testing.T) {
	input := strings.Join([]string{
		"DTSTART;TZID=America/New_York:19970901T090000",
		"RRULE:FREQ=DAILY;COUNT=3",
		"EXRULE:FREQ=DAILY;INTERVAL=2;COUNT=1",
		"EXDATE;TZID=America/New_York:19970903T090000",
		"RDATE;TZID=America/New_York:19970904T090000",
	}, "\n")

	set, err := rrule.ParseSet(input)
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	ny := mustLoc(t, "America/New_York")
	want := []time.Time{
		time.Date(1997, 9, 2, 9, 0, 0, 0, ny),
		time.Date(1997, 9, 4, 9, 0, 0, 0, ny),
	}
	got, err := set.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	assertTimesEqual(t, got, want)

	cnt, err := set.Count()
	if err != nil || cnt != 2 {
		t.Fatalf("Count = %d, %v; want 2", cnt, err)
	}
	ok, err := set.OccursAt(want[0])
	if err != nil || !ok {
		t.Fatalf("OccursAt(want[0]) = %v, %v", ok, err)
	}
	excluded := time.Date(1997, 9, 3, 9, 0, 0, 0, ny)
	ok, err = set.OccursAt(excluded)
	if err != nil || ok {
		t.Fatalf("OccursAt(excluded) = %v, %v; want false", ok, err)
	}
}

func TestRSetDTStartAfterRRuleAndWindowsTZ(t *testing.T) {
	input := strings.Join([]string{
		"EXDATE;VALUE=DATE-TIME:20171227T200000Z",
		"RRULE:FREQ=MONTHLY;WKST=MO;BYDAY=-1WE;UNTIL=20180131T200000Z",
		"DTSTART:20171129T200000Z",
	}, "\n")
	set, err := rrule.ParseSet(input)
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	got, err := set.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	assertTimesEqual(t, got, []time.Time{
		mustTime(t, "2017-11-29 20:00:00"),
		mustTime(t, "2018-01-31 20:00:00"),
	})

	// Windows TZID in EXDATE
	winSet, err := rrule.ParseSet("DTSTART;TZID=W. Europe Standard Time:20230914T222222\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE;TZID=W. Europe Standard Time:20230915T222222")
	if err != nil {
		t.Fatalf("ParseSet Windows TZ: %v", err)
	}
	berlin := mustLoc(t, "Europe/Berlin")
	gotWin, err := winSet.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences Windows TZ: %v", err)
	}
	assertTimesEqual(t, gotWin, []time.Time{
		time.Date(2023, 9, 14, 22, 22, 22, 0, berlin),
		time.Date(2023, 9, 16, 22, 22, 22, 0, berlin),
	})
}

func TestRSetQuirkyInlineDTStart(t *testing.T) {
	input := "RRULE:FREQ=MONTHLY;DTSTART=20170201T010000Z;UNTIL=20170228T030000Z;BYDAY=TU\nRDATE:20170222T010000Z\nEXDATE:20170221T010000Z"
	set, err := rrule.ParseSet(input)
	if err != nil {
		t.Fatalf("ParseSet quirky: %v", err)
	}
	got, err := set.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	assertTimesEqual(t, got, []time.Time{
		mustTime(t, "2017-02-07 01:00:00"),
		mustTime(t, "2017-02-14 01:00:00"),
		mustTime(t, "2017-02-22 01:00:00"),
		mustTime(t, "2017-02-28 01:00:00"),
	})
}

func TestRSetMutatorsAndNested(t *testing.T) {
	inner, err := rrule.NewSet()
	if err != nil {
		t.Fatalf("NewSet inner: %v", err)
	}
	if err := inner.AddDate(mustTime(t, "2026-03-01")); err != nil {
		t.Fatalf("AddDate: %v", err)
	}
	if err := inner.AddDate(mustTime(t, "2026-03-03")); err != nil {
		t.Fatalf("AddDate: %v", err)
	}

	outer, err := rrule.NewSet()
	if err != nil {
		t.Fatalf("NewSet outer: %v", err)
	}
	if err := outer.AddRRule(inner); err != nil {
		t.Fatalf("AddRRule nested: %v", err)
	}
	if err := outer.AddDate(mustTime(t, "2026-03-02")); err != nil {
		t.Fatalf("AddDate: %v", err)
	}
	if err := outer.AddExDate(mustTime(t, "2026-03-02")); err != nil {
		t.Fatalf("AddExDate: %v", err)
	}

	got, err := outer.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	assertTimesEqual(t, got, []time.Time{mustTime(t, "2026-03-01"), mustTime(t, "2026-03-03")})

	outer.RemoveExDate(mustTime(t, "2026-03-02"))
	got, err = outer.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences after RemoveExDate: %v", err)
	}
	assertTimesEqual(t, got, []time.Time{mustTime(t, "2026-03-01"), mustTime(t, "2026-03-02"), mustTime(t, "2026-03-03")})

	outer.RemoveDate(mustTime(t, "2026-03-02"))
	if len(outer.Dates()) != 0 {
		t.Fatalf("expected 0 direct dates after RemoveDate, got %d", len(outer.Dates()))
	}
	outer.ClearDates()
	outer.ClearExDates()

	// Self-cycle rejected
	if err := outer.AddRRule(outer); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Fatalf("self-cycle err = %v, want ErrInvalidRule", err)
	}
}

func TestRSetSecurityBounds(t *testing.T) {
	// Infinite RRULE completely excluded by identical infinite EXRULE must stop at MaxIterations
	set, err := rrule.ParseSet(
		"DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY\nEXRULE:FREQ=DAILY",
		rrule.WithMaxIterations(500),
	)
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	if _, err := set.Occurrences(1); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("fully excluded infinite RSet err = %v, want ErrLimitExceeded", err)
	}

	// Nesting depth cap
	limits := rrule.DefaultLimits()
	limits.MaxNestingDepth = 2
	cur, err := rrule.NewSet(rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	for i := 0; i < 2; i++ {
		parent, err := rrule.NewSet(rrule.WithLimits(limits))
		if err != nil {
			t.Fatalf("NewSet: %v", err)
		}
		if err := parent.AddRRule(cur); err != nil {
			t.Fatalf("nesting %d: %v", i, err)
		}
		cur = parent
	}
	tooDeep, err := rrule.NewSet(rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	if err := tooDeep.AddRRule(cur); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("too deep nesting err = %v, want ErrLimitExceeded", err)
	}
}
