package rrule_test

import (
	"errors"
	"strings"
	"sync"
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

func TestGateRSetSharedBudgetAndQuadraticParse(t *testing.T) {
	// Whitespace-padded oversized block rejected before trimming.
	if _, err := rrule.ParseSet(strings.Repeat(" ", rrule.DefaultMaxInputLength+10)); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("whitespace-padded oversized ParseSet err = %v, want ErrLimitExceeded", err)
	}

	// Shared MaxIterations budget across child initialization, All, and OccursAt.
	limits := rrule.DefaultLimits()
	limits.MaxIterations = 120
	set, err := rrule.NewSet(rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	for i := 0; i < 20; i++ {
		r, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1")
		if err != nil {
			t.Fatalf("Parse sparse child %d: %v", i, err)
		}
		if err := set.AddRRule(r); err != nil {
			t.Fatalf("AddRRule %d: %v", i, err)
		}
	}
	if _, err := set.Occurrences(1); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("RSet shared init budget err = %v, want ErrLimitExceeded", err)
	}

	// Shared budget in RSet.OccursAt across children with COUNT.
	setOccurs, err := rrule.NewSet(rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("NewSet occurs: %v", err)
	}
	for i := 0; i < 10; i++ {
		r, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=100")
		if err != nil {
			t.Fatalf("Parse child: %v", err)
		}
		if err := setOccurs.AddRRule(r); err != nil {
			t.Fatalf("AddRRule: %v", err)
		}
	}
	if _, err := setOccurs.OccursAt(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("RSet.OccursAt shared budget err = %v, want ErrLimitExceeded", err)
	}

	// Descending RDATE list parses linearly/O(n log n) and sorts properly.
	var sb strings.Builder
	sb.WriteString("RDATE:")
	base := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 1000; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(base.AddDate(0, 0, -i).Format("20060102T150405Z"))
	}
	bigLimits := rrule.DefaultLimits()
	bigLimits.MaxInputLength = 64 * 1024
	parsedSet, err := rrule.ParseSet(sb.String(), rrule.WithLimits(bigLimits))
	if err != nil {
		t.Fatalf("ParseSet 1000 descending RDATEs: %v", err)
	}
	dates := parsedSet.Dates()
	if len(dates) != 1000 || !dates[0].Before(dates[len(dates)-1]) {
		t.Fatalf("descending RDATEs not sorted: len=%d first=%v last=%v", len(dates), dates[0], dates[len(dates)-1])
	}

	// Year bounds enforced on AddDate and AddExDate.
	yearLim := rrule.DefaultLimits()
	yearLim.MinYear = 2020
	yearLim.MaxYear = 2030
	boundedSet, err := rrule.NewSet(rrule.WithLimits(yearLim))
	if err != nil {
		t.Fatalf("NewSet bounded: %v", err)
	}
	if err := boundedSet.AddDate(time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrInvalidDate) {
		t.Errorf("AddDate beyond MaxYear err = %v, want ErrInvalidDate", err)
	}
	if err := boundedSet.AddExDate(time.Date(2019, 12, 31, 0, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrInvalidDate) {
		t.Errorf("AddExDate before MinYear err = %v, want ErrInvalidDate", err)
	}

	// DST spring-forward exclusion in RSet does not skip exclusions due to unsorted duplicates.
	ny := mustLoc(t, "America/New_York")
	dstSet, err := rrule.ParseSet(strings.Join([]string{
		"DTSTART;TZID=America/New_York:20260308T000000",
		"RRULE:FREQ=DAILY;BYHOUR=2,3;BYMINUTE=0,30;UNTIL=20260308T235959Z",
		"EXDATE;TZID=America/New_York:20260308T030000",
	}, "\n"))
	if err != nil {
		t.Fatalf("ParseSet dstSet: %v", err)
	}
	gotDST, err := dstSet.Occurrences(0)
	if err != nil {
		t.Fatalf("dstSet Occurrences: %v", err)
	}
	assertTimesEqual(t, gotDST, []time.Time{time.Date(2026, 3, 8, 3, 30, 0, 0, ny)})
}

func TestGateRSetNestingSnapshotRaceAndTypedNil(t *testing.T) {
	// Typed-nil *RRule and *RSet must be rejected without panicking.
	s, err := rrule.NewSet()
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	var nilRule *rrule.RRule
	var nilSet *rrule.RSet
	if err := s.AddRRule(nilRule); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("AddRRule(typed nil *RRule) = %v, want ErrInvalidRule", err)
	}
	if err := s.AddRRule(nilSet); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("AddRRule(typed nil *RSet) = %v, want ErrInvalidRule", err)
	}
	if err := s.AddExRule(nilRule); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("AddExRule(typed nil *RRule) = %v, want ErrInvalidRule", err)
	}
	if err := s.AddExRule(nilSet); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("AddExRule(typed nil *RSet) = %v, want ErrInvalidRule", err)
	}

	// Extending a child after attaching cannot exceed parent's MaxNestingDepth
	// or mutate parent's captured snapshot.
	lim := rrule.DefaultLimits()
	lim.MaxNestingDepth = 1
	parent, _ := rrule.NewSet(rrule.WithLimits(lim))
	child, _ := rrule.NewSet(rrule.WithLimits(lim))
	grandchild, _ := rrule.NewSet(rrule.WithLimits(lim))
	_ = child.AddDate(mustTime(t, "2026-05-01"))
	_ = grandchild.AddDate(mustTime(t, "2026-05-02"))

	if err := parent.AddRRule(child); err != nil {
		t.Fatalf("parent.AddRRule(child): %v", err)
	}
	if err := child.AddRRule(grandchild); err != nil {
		t.Fatalf("child.AddRRule(grandchild): %v", err)
	}
	got, err := parent.Occurrences(0)
	if err != nil {
		t.Fatalf("parent.Occurrences: %v", err)
	}
	assertTimesEqual(t, got, []time.Time{mustTime(t, "2026-05-01")})

	// Concurrent reciprocal attachment completes without deadlock or race.
	a, _ := rrule.NewSet()
	b, _ := rrule.NewSet()
	_ = a.AddDate(mustTime(t, "2026-06-01"))
	_ = b.AddDate(mustTime(t, "2026-06-02"))
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = a.AddRRule(b)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = b.AddRRule(a)
		}
	}()
	wg.Wait()

	// AddExRule snapshot isolation: mutating child after attaching does not alter parent exclusions.
	exParent, _ := rrule.NewSet()
	exChild, _ := rrule.NewSet()
	_ = exParent.AddDate(mustTime(t, "2026-07-01"))
	_ = exParent.AddDate(mustTime(t, "2026-07-02"))
	_ = exChild.AddDate(mustTime(t, "2026-07-01"))
	if err := exParent.AddExRule(exChild); err != nil {
		t.Fatalf("AddExRule(exChild): %v", err)
	}
	_ = exChild.AddDate(mustTime(t, "2026-07-02"))
	gotEx, err := exParent.Occurrences(0)
	if err != nil {
		t.Fatalf("exParent Occurrences: %v", err)
	}
	assertTimesEqual(t, gotEx, []time.Time{mustTime(t, "2026-07-02")})

	// Berlin spring-forward EXRULE excludes 03:10 RDATE cleanly.
	berlinSet, err := rrule.ParseSet(strings.Join([]string{
		"DTSTART;TZID=Europe/Berlin:20260329T003000",
		"RDATE;TZID=Europe/Berlin:20260329T031000",
		"EXRULE:FREQ=MINUTELY;INTERVAL=40;BYSECOND=0;UNTIL=20260329T020000Z",
	}, "\n"))
	if err != nil {
		t.Fatalf("ParseSet berlinSet: %v", err)
	}
	gotBerlinEx, err := berlinSet.Occurrences(0)
	if err != nil {
		t.Fatalf("berlinSet Occurrences: %v", err)
	}
	if len(gotBerlinEx) != 0 {
		t.Errorf("berlinSet expected 03:10 RDATE to be excluded, got %v", gotBerlinEx)
	}

	// Finite RSet.OccursAt enforces [MinYear, MaxYear] consistently.
	yrLim := rrule.DefaultLimits()
	yrLim.MaxYear = 2026
	finSet, _ := rrule.NewSet(rrule.WithLimits(yrLim))
	_ = finSet.AddDate(mustTime(t, "2026-01-01"))
	if _, err := finSet.OccursAt(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("finite RSet.OccursAt past MaxYear err = %v, want ErrLimitExceeded", err)
	}

	// Saved RSet.All() sequence gets a fresh stepBudget per traversal and is safe concurrently.
	seqLim := rrule.DefaultLimits()
	seqLim.MaxIterations = 40
	reuseSet, err := rrule.ParseSet("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=5", rrule.WithLimits(seqLim))
	if err != nil {
		t.Fatalf("ParseSet reuseSet: %v", err)
	}
	setSeq := reuseSet.All()
	var wg2 sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			n := 0
			for _, err := range setSeq {
				if err != nil {
					t.Errorf("reused RSet.All err: %v", err)
					return
				}
				n++
			}
			if n != 5 {
				t.Errorf("reused RSet.All count = %d, want 5", n)
			}
		}()
	}
	wg2.Wait()
}
