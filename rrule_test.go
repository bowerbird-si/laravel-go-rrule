package rrule_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := rrule.ParseDate(s, time.UTC)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", s, err)
	}
	return parsed
}

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("LoadLocation(%q): %v", name, err)
	}
	return loc
}

func assertTimesEqual(t *testing.T, got, want []time.Time) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("occurrence count mismatch: got %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range got {
		if !got[i].Equal(want[i]) {
			t.Errorf("occurrence[%d]: got %s, want %s", i, got[i].Format(time.RFC3339), want[i].Format(time.RFC3339))
		}
	}
}

func TestVersion(t *testing.T) {
	if rrule.Version == "" {
		t.Fatal("Version should not be empty")
	}
}

func TestInvalidRules(t *testing.T) {
	cases := []struct {
		name  string
		parts rrule.RuleParts
	}{
		{"missing freq", rrule.RuleParts{}},
		{"invalid freq", rrule.RuleParts{Freq: 99}},
		{"negative interval", rrule.RuleParts{Freq: rrule.Daily, Interval: -1}},
		{"negative count", rrule.RuleParts{Freq: rrule.Daily, Count: -1}},
		{"until and count", rrule.RuleParts{Freq: rrule.Daily, Count: 1, Until: ptr(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))}},
		{"numeric byday with daily", rrule.RuleParts{Freq: rrule.Daily, ByDay: []rrule.NthWeekday{rrule.Nth(1, rrule.Monday)}}},
		{"numeric byday with weekly", rrule.RuleParts{Freq: rrule.Weekly, ByDay: []rrule.NthWeekday{rrule.Nth(1, rrule.Monday)}}},
		{"numeric byday with byweekno", rrule.RuleParts{Freq: rrule.Yearly, ByDay: []rrule.NthWeekday{rrule.Nth(1, rrule.Monday)}, ByWeekNo: []int{20}}},
		{"bymonthday zero", rrule.RuleParts{Freq: rrule.Daily, ByMonthDay: []int{0}}},
		{"bymonthday 32", rrule.RuleParts{Freq: rrule.Daily, ByMonthDay: []int{32}}},
		{"bymonthday -32", rrule.RuleParts{Freq: rrule.Daily, ByMonthDay: []int{-32}}},
		{"bymonthday with weekly", rrule.RuleParts{Freq: rrule.Weekly, ByMonthDay: []int{1}}},
		{"byyearday zero", rrule.RuleParts{Freq: rrule.Yearly, ByYearDay: []int{0}}},
		{"byyearday 367", rrule.RuleParts{Freq: rrule.Yearly, ByYearDay: []int{367}}},
		{"byyearday with daily", rrule.RuleParts{Freq: rrule.Daily, ByYearDay: []int{1}}},
		{"byyearday with weekly", rrule.RuleParts{Freq: rrule.Weekly, ByYearDay: []int{1}}},
		{"byyearday with monthly", rrule.RuleParts{Freq: rrule.Monthly, ByYearDay: []int{1}}},
		{"bymonth 0", rrule.RuleParts{Freq: rrule.Monthly, ByMonth: []int{0}}},
		{"bymonth 13", rrule.RuleParts{Freq: rrule.Monthly, ByMonth: []int{13}}},
		{"bysetpos alone daily", rrule.RuleParts{Freq: rrule.Daily, BySetPos: []int{1}}},
		{"bysetpos zero", rrule.RuleParts{Freq: rrule.Daily, ByDay: []rrule.NthWeekday{rrule.EveryWeekday(rrule.Monday)}, BySetPos: []int{0}}},
		{"byweekno zero", rrule.RuleParts{Freq: rrule.Yearly, ByWeekNo: []int{0}}},
		{"byweekno with daily", rrule.RuleParts{Freq: rrule.Daily, ByWeekNo: []int{1}}},
		{"byhour -1", rrule.RuleParts{Freq: rrule.Monthly, ByHour: []int{-1}}},
		{"byhour 24", rrule.RuleParts{Freq: rrule.Monthly, ByHour: []int{24}}},
		{"byminute -1", rrule.RuleParts{Freq: rrule.Monthly, ByMinute: []int{-1}}},
		{"byminute 60", rrule.RuleParts{Freq: rrule.Monthly, ByMinute: []int{60}}},
		{"bysecond -1", rrule.RuleParts{Freq: rrule.Monthly, BySecond: []int{-1}}},
		{"bysecond 61", rrule.RuleParts{Freq: rrule.Monthly, BySecond: []int{61}}},
		{"invalid wkst", rrule.RuleParts{Freq: rrule.Daily, Wkst: 99}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := rrule.New(tc.parts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestInvalidRFCStrings(t *testing.T) {
	bad := []string{
		"",
		"   ",
		"FOO:BAR",
		"DTSTART:bad\nRRULE:FREQ=DAILY",
		"DTSTART;TZID=America/New_York:19970902\nRRULE:FREQ=DAILY",
		"DTSTART;TZID=America/New_York:19970902T090000Z\nRRULE:FREQ=DAILY",
		"DTSTART:19970902\nRRULE:FREQ=DAILY;UNTIL=19970910T090000Z",
		"DTSTART:19970902T090000\nRRULE:FREQ=DAILY;UNTIL=19970910T090000Z",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=DAILY;UNTIL=19970910T090000",
		"DTSTART:19970902\nDTSTART:19970903\nRRULE:FREQ=DAILY",
		"RRULE:FREQ=DAILY\nRRULE:FREQ=WEEKLY",
		"DTSTART:20060624\nRRULE:FREQ=DAILY\nEXRULE:FREQ=YEARLY",
		"FREQ=DAILY;INTERVAL=0",
		"FREQ=DAILY;COUNT=0",
		"FREQ=DAILY;BYDAY=0MO",
		"FREQ=DAILY;BYDAY=54MO",
		"FREQ=DAILY;UNKNOWN=1",
		"FREQ=DAILY;MALFORMED",
		"DTSTART;TZID=../../../etc/passwd:20260101T000000\nRRULE:FREQ=DAILY",
		"FREQ=DAILY\x00;COUNT=1",
	}
	for _, s := range bad {
		if _, err := rrule.Parse(s); err == nil {
			t.Errorf("Parse(%q): expected error, got nil", s)
		}
	}
}

func TestYearlyRules(t *testing.T) {
	baseDT := mustTime(t, "1997-09-02")
	cases := []struct {
		name string
		rule rrule.RuleParts
		want []string
	}{
		{
			"basic",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT},
			[]string{"1997-09-02", "1998-09-02", "1999-09-02"},
		},
		{
			"interval 2",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, Interval: 2, DTStart: &baseDT},
			[]string{"1997-09-02", "1999-09-02", "2001-09-02"},
		},
		{
			"leap feb 29",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: ptr(mustTime(t, "2000-02-29"))},
			[]string{"2000-02-29", "2004-02-29", "2008-02-29"},
		},
		{
			"bymonth 1,3 + byday 3TU,-3TH",
			rrule.RuleParts{
				Freq: rrule.Yearly, Count: 3, DTStart: &baseDT,
				ByMonth: []int{1, 3},
				ByDay:   []rrule.NthWeekday{rrule.Nth(3, rrule.Tuesday), rrule.Nth(-3, rrule.Thursday)},
			},
			[]string{"1998-01-15", "1998-01-20", "1998-03-12"},
		},
		{
			"byyearday 60 (leap sensitive)",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByYearDay: []int{60}},
			[]string{"1998-03-01", "1999-03-01", "2000-02-29"},
		},
		{
			"byweekno 1 MO (cross year)",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByWeekNo: []int{1}, ByDay: []rrule.NthWeekday{rrule.EveryWeekday(rrule.Monday)}},
			[]string{"1997-12-29", "1999-01-04", "2000-01-03"},
		},
		{
			"byweekno 52 SU (cross year)",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByWeekNo: []int{52}, ByDay: []rrule.NthWeekday{rrule.EveryWeekday(rrule.Sunday)}},
			[]string{"1997-12-28", "1998-12-27", "2000-01-02"},
		},
		{
			"byweekno -1 SU",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByWeekNo: []int{-1}, ByDay: []rrule.NthWeekday{rrule.EveryWeekday(rrule.Sunday)}},
			[]string{"1997-12-28", "1999-01-03", "2000-01-02"},
		},
		{
			"byweekno 53 MO",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByWeekNo: []int{53}, ByDay: []rrule.NthWeekday{rrule.EveryWeekday(rrule.Monday)}},
			[]string{"1998-12-28", "2004-12-27", "2009-12-28"},
		},
		{
			"bymonthday 15 byhour 6,18 bysetpos 3,-3",
			rrule.RuleParts{Freq: rrule.Yearly, Count: 3, DTStart: &baseDT, ByMonthDay: []int{15}, ByHour: []int{6, 18}, BySetPos: []int{3, -3}},
			[]string{"1997-11-15 18:00:00", "1998-02-15 06:00:00", "1998-11-15 18:00:00"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := rrule.New(tc.rule)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			got, err := r.Occurrences(0)
			if err != nil {
				t.Fatalf("Occurrences: %v", err)
			}
			want := make([]time.Time, len(tc.want))
			for i, s := range tc.want {
				want[i] = mustTime(t, s)
			}
			assertTimesEqual(t, got, want)

			for i, w := range want {
				ok, err := r.OccursAt(w)
				if err != nil || !ok {
					t.Errorf("OccursAt(%s) = %v, %v; want true", w, ok, err)
				}
				at, ok, err := r.At(i)
				if err != nil || !ok || !at.Equal(w) {
					t.Errorf("At(%d) = %s, %v, %v; want %s", i, at, ok, err, w)
				}
			}
		})
	}
}

func TestRFC5545Examples(t *testing.T) {
	ny := mustLoc(t, "America/New_York")
	dt := func(y int, m time.Month, d, hh, mm, ss int) time.Time {
		return time.Date(y, m, d, hh, mm, ss, 0, ny)
	}

	cases := []struct {
		name  string
		input string
		want  []time.Time
	}{
		{
			"daily for 3",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=DAILY;COUNT=3",
			[]time.Time{dt(1997, 9, 2, 9, 0, 0), dt(1997, 9, 3, 9, 0, 0), dt(1997, 9, 4, 9, 0, 0)},
		},
		{
			"monthly last friday",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=MONTHLY;COUNT=3;BYDAY=-1FR",
			[]time.Time{dt(1997, 9, 26, 9, 0, 0), dt(1997, 10, 31, 9, 0, 0), dt(1997, 11, 28, 9, 0, 0)},
		},
		{
			"monthly last workday (bysetpos -1)",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=MONTHLY;COUNT=3;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1",
			[]time.Time{dt(1997, 9, 30, 9, 0, 0), dt(1997, 10, 31, 9, 0, 0), dt(1997, 11, 28, 9, 0, 0)},
		},
		{
			"weekly interval 2 wkst SU vs MO",
			"DTSTART;TZID=America/New_York:19970805T090000\nRRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU",
			[]time.Time{dt(1997, 8, 5, 9, 0, 0), dt(1997, 8, 17, 9, 0, 0), dt(1997, 8, 19, 9, 0, 0), dt(1997, 8, 31, 9, 0, 0)},
		},
		{
			"weekly interval 2 wkst MO",
			"DTSTART;TZID=America/New_York:19970805T090000\nRRULE:FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO",
			[]time.Time{dt(1997, 8, 5, 9, 0, 0), dt(1997, 8, 10, 9, 0, 0), dt(1997, 8, 19, 9, 0, 0), dt(1997, 8, 24, 9, 0, 0)},
		},
		{
			"every 20 minutes from 9:00 to 4:40",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=MINUTELY;INTERVAL=20;BYHOUR=9,10,11;COUNT=4",
			[]time.Time{dt(1997, 9, 2, 9, 0, 0), dt(1997, 9, 2, 9, 20, 0), dt(1997, 9, 2, 9, 40, 0), dt(1997, 9, 2, 10, 0, 0)},
		},
		{
			"hourly interval 3 until",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T220000Z",
			[]time.Time{dt(1997, 9, 2, 9, 0, 0), dt(1997, 9, 2, 12, 0, 0), dt(1997, 9, 2, 15, 0, 0), dt(1997, 9, 2, 18, 0, 0)},
		},
		{
			"secondly interval 15",
			"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=SECONDLY;INTERVAL=15;COUNT=3",
			[]time.Time{dt(1997, 9, 2, 9, 0, 0), dt(1997, 9, 2, 9, 0, 15), dt(1997, 9, 2, 9, 0, 30)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := rrule.Parse(tc.input)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got, err := r.Occurrences(0)
			if err != nil {
				t.Fatalf("Occurrences: %v", err)
			}
			assertTimesEqual(t, got, tc.want)
		})
	}
}

func TestRulesWithoutOccurrences(t *testing.T) {
	rules := []string{
		"DTSTART:19970902T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=1",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=MONTHLY;BYMONTH=4;BYMONTHDAY=31;COUNT=1",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=SECONDLY;INTERVAL=43200;BYSECOND=2,10,18,23;COUNT=1",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=DAILY;UNTIL=19970901T090000Z",
	}
	for _, s := range rules {
		r, err := rrule.Parse(s)
		if err != nil {
			t.Fatalf("Parse(%q): %v", s, err)
		}
		got, err := r.Occurrences(0)
		if err != nil {
			t.Fatalf("Occurrences(%q): %v", s, err)
		}
		if len(got) != 0 {
			t.Errorf("expected empty occurrences for %q, got %v", s, got)
		}
	}
}

func TestMaxCyclesResetOnYield(t *testing.T) {
	r, err := rrule.Parse("DTSTART:20200101T000000Z\nRRULE:FREQ=DAILY;COUNT=11000")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	cnt, err := r.Count()
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if cnt != 11000 {
		t.Fatalf("Count = %d, want 11000", cnt)
	}
}

func TestDSTTransition(t *testing.T) {
	chi := mustLoc(t, "America/Chicago")
	start := time.Date(2022, 10, 30, 1, 0, 0, 0, chi)
	r, err := rrule.New(rrule.RuleParts{
		Freq:    rrule.Weekly,
		DTStart: &start,
		Count:   2,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	occ, ok, err := r.At(1)
	if err != nil || !ok {
		t.Fatalf("At(1): %v, %v", ok, err)
	}
	// Matches PHP RRuleTest::testDST: 2022-11-06T01:00:00-05:00 CDT 1667714400
	if got := occ.Format(time.RFC3339); got != "2022-11-06T01:00:00-05:00" {
		t.Fatalf("At(1) = %s, want 2022-11-06T01:00:00-05:00", got)
	}
	if occ.Unix() != 1667714400 {
		t.Fatalf("Unix = %d, want 1667714400", occ.Unix())
	}
}

func TestRFCStringAndRoundTrip(t *testing.T) {
	paris := mustLoc(t, "Europe/Paris")
	dt := time.Date(2016, 7, 1, 10, 0, 0, 0, paris)
	until := time.Date(2016, 7, 10, 22, 0, 0, 0, paris)

	r, err := rrule.New(rrule.RuleParts{
		Freq:    rrule.Daily,
		DTStart: &dt,
		Until:   &until,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	wantTZ := "DTSTART;TZID=Europe/Paris:20160701T100000\nRRULE:FREQ=DAILY;UNTIL=20160710T200000Z"
	if got := r.RFCString(true); got != wantTZ {
		t.Errorf("RFCString(true) = %q, want %q", got, wantTZ)
	}
	if got := r.String(); got != wantTZ {
		t.Errorf("String() = %q, want %q", got, wantTZ)
	}
	wantNoTZ := "DTSTART:20160701T100000\nRRULE:FREQ=DAILY;UNTIL=20160710T220000"
	if got := r.RFCString(false); got != wantNoTZ {
		t.Errorf("RFCString(false) = %q, want %q", got, wantNoTZ)
	}

	// Fixed offset converted to UTC in RFCString(true)
	fixed := time.Date(2016, 7, 8, 12, 0, 0, 0, time.FixedZone("+06:00", 6*3600))
	rf, err := rrule.New(rrule.RuleParts{Freq: rrule.Weekly, DTStart: &fixed})
	if err != nil {
		t.Fatalf("New fixed: %v", err)
	}
	if !strings.Contains(rf.RFCString(true), "DTSTART:20160708T060000Z") {
		t.Errorf("fixed offset RFCString = %q, want UTC conversion", rf.RFCString(true))
	}

	// No DTSTART omits DTSTART and RRULE prefix
	noDT, err := rrule.New(rrule.RuleParts{Freq: rrule.Daily, Count: 5})
	if err != nil {
		t.Fatalf("New noDT: %v", err)
	}
	if got := noDT.RFCString(true); got != "FREQ=DAILY;COUNT=5" {
		t.Errorf("noDT RFCString = %q, want FREQ=DAILY;COUNT=5", got)
	}
}

func TestParseRFCFactory(t *testing.T) {
	rec, err := rrule.ParseRFC("DTSTART:19970512T090000Z\nRRULE:FREQ=YEARLY;COUNT=2")
	if err != nil {
		t.Fatalf("ParseRFC single: %v", err)
	}
	if _, ok := rec.(*rrule.RRule); !ok {
		t.Fatalf("expected *RRule, got %T", rec)
	}

	rec2, err := rrule.ParseRFC("DTSTART:19970512T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:19970513T090000Z")
	if err != nil {
		t.Fatalf("ParseRFC set: %v", err)
	}
	if _, ok := rec2.(*rrule.RSet); !ok {
		t.Fatalf("expected *RSet, got %T", rec2)
	}

	forced, err := rrule.ParseRFCAsSet("DTSTART:19970512T090000Z\nRRULE:FREQ=YEARLY;COUNT=2")
	if err != nil {
		t.Fatalf("ParseRFCAsSet: %v", err)
	}
	if len(forced.RRules()) != 1 {
		t.Fatalf("expected 1 RRULE in forced RSet, got %d", len(forced.RRules()))
	}
}

func TestQueriesAndOffsets(t *testing.T) {
	r, err := rrule.Parse("DTSTART:20170101T000000Z\nRRULE:FREQ=DAILY;INTERVAL=2")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !r.IsInfinite() || r.IsFinite() {
		t.Fatal("expected infinite rule")
	}
	if _, err := r.Occurrences(0); !errors.Is(err, rrule.ErrInfiniteRule) {
		t.Fatalf("Occurrences(0) err = %v, want ErrInfiniteRule", err)
	}
	if _, err := r.Count(); !errors.Is(err, rrule.ErrInfiniteRule) {
		t.Fatalf("Count() err = %v, want ErrInfiniteRule", err)
	}
	if _, err := r.Occurrences(-1); !errors.Is(err, rrule.ErrInvalidLimit) {
		t.Fatalf("Occurrences(-1) err = %v, want ErrInvalidLimit", err)
	}

	// Between
	b := mustTime(t, "2017-01-03")
	e := mustTime(t, "2017-01-07")
	between, err := r.OccurrencesBetween(&b, &e, 0)
	if err != nil {
		t.Fatalf("OccurrencesBetween: %v", err)
	}
	assertTimesEqual(t, between, []time.Time{mustTime(t, "2017-01-03"), mustTime(t, "2017-01-05"), mustTime(t, "2017-01-07")})

	// After (non-inclusive & inclusive)
	afterEx, err := r.OccurrencesAfter(b, false, 2)
	if err != nil {
		t.Fatalf("OccurrencesAfter(false): %v", err)
	}
	assertTimesEqual(t, afterEx, []time.Time{mustTime(t, "2017-01-05"), mustTime(t, "2017-01-07")})

	afterIn, err := r.OccurrencesAfter(b, true, 2)
	if err != nil {
		t.Fatalf("OccurrencesAfter(true): %v", err)
	}
	assertTimesEqual(t, afterIn, []time.Time{mustTime(t, "2017-01-03"), mustTime(t, "2017-01-05")})

	// Before
	beforeEx, err := r.OccurrencesBefore(e, false, 2)
	if err != nil {
		t.Fatalf("OccurrencesBefore(false): %v", err)
	}
	assertTimesEqual(t, beforeEx, []time.Time{mustTime(t, "2017-01-03"), mustTime(t, "2017-01-05")})

	// NthOccurrenceFrom
	n0, ok, err := r.NthOccurrenceFrom(b, 0)
	if err != nil || !ok || !n0.Equal(b) {
		t.Fatalf("NthOccurrenceFrom(0) = %v, %v, %v", n0, ok, err)
	}
	nPos, ok, err := r.NthOccurrenceFrom(b, 2)
	if err != nil || !ok || !nPos.Equal(mustTime(t, "2017-01-07")) {
		t.Fatalf("NthOccurrenceFrom(2) = %v, %v, %v", nPos, ok, err)
	}
	nNeg, ok, err := r.NthOccurrenceFrom(e, -2)
	if err != nil || !ok || !nNeg.Equal(mustTime(t, "2017-01-03")) {
		t.Fatalf("NthOccurrenceFrom(-2) = %v, %v, %v", nNeg, ok, err)
	}
	if _, _, err := r.NthOccurrenceAfter(b, 0); !errors.Is(err, rrule.ErrInvalidOffset) {
		t.Fatalf("NthOccurrenceAfter(0) err = %v, want ErrInvalidOffset", err)
	}
	if _, _, err := r.At(-1); !errors.Is(err, rrule.ErrInvalidOffset) {
		t.Fatalf("At(-1) err = %v, want ErrInvalidOffset", err)
	}
}

func TestSecurityLimits(t *testing.T) {
	// Huge input string rejected
	big := "FREQ=DAILY;BYHOUR=" + strings.Repeat("1,", 10000) + "1"
	if _, err := rrule.Parse(big); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("oversized input err = %v, want ErrLimitExceeded", err)
	}

	// Huge COUNT materialized is capped by MaxOccurrences
	r, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=500000", rrule.WithMaxOccurrences(50))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := r.Occurrences(0); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("huge COUNT Occurrences err = %v, want ErrLimitExceeded", err)
	}
	// Streaming with small limit still works!
	got, err := r.Occurrences(5)
	if err != nil || len(got) != 5 {
		t.Fatalf("Occurrences(5) = %d, %v", len(got), err)
	}

	// Adversarial SECONDLY expansion capped by MaxIterations
	adv, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=SECONDLY;BYHOUR=0;BYMINUTE=0;BYSECOND=0;UNTIL=20991231T000000Z", rrule.WithMaxIterations(5000))
	if err != nil {
		t.Fatalf("Parse adv: %v", err)
	}
	if _, err := adv.Occurrences(0); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("adversarial SECONDLY err = %v, want ErrLimitExceeded", err)
	}

	// Duplicate BYHOUR/BYMINUTE/BYSECOND values are deduplicated so cartesian expansion cannot blow up
	dupRule, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=HOURLY;BYMINUTE=" + strings.Repeat("0,", 200) + "0;BYSECOND=" + strings.Repeat("0,", 200) + "0;COUNT=3")
	if err != nil {
		t.Fatalf("Parse dupRule: %v", err)
	}
	dupOccs, err := dupRule.Occurrences(0)
	if err != nil || len(dupOccs) != 3 {
		t.Fatalf("dupRule Occurrences = %d, %v; want 3", len(dupOccs), err)
	}
}

func TestRRuleConcurrentSafety(t *testing.T) {
	r, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=20")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			occs, err := r.Occurrences(0)
			if err != nil || len(occs) != 20 {
				t.Errorf("concurrent Occurrences: %d, %v", len(occs), err)
			}
			ok, err := r.OccursAt(mustTime(t, "2026-01-10 09:00:00"))
			if err != nil || !ok {
				t.Errorf("concurrent OccursAt: %v, %v", ok, err)
			}
		}()
	}
	wg.Wait()
}

func ptr[T any](v T) *T { return &v }

func TestGateCandidateBudgetAndCompactTimeset(t *testing.T) {
	// Dense yearly rule with full 24x60x60 timeset parses without materializing
	// 86,400 tuples, and querying one occurrence after a later date hits
	// MaxIterations instead of scanning millions of skipped candidates.
	var hours, mins, secs []int
	for h := 0; h < 24; h++ {
		hours = append(hours, h)
	}
	for m := 0; m < 60; m++ {
		mins = append(mins, m)
		secs = append(secs, m)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	dense, err := rrule.New(rrule.RuleParts{
		Freq:     rrule.Yearly,
		DTStart:  &start,
		ByHour:   hours,
		ByMinute: mins,
		BySecond: secs,
		Count:    100000,
	}, rrule.WithMaxIterations(200))
	if err != nil {
		t.Fatalf("New dense rule: %v", err)
	}
	after := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	if _, _, err := dense.NthOccurrenceAfter(after, 1); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("NthOccurrenceAfter dense err = %v, want ErrLimitExceeded", err)
	}
	if _, err := dense.OccursAt(after); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Fatalf("OccursAt dense with COUNT err = %v, want ErrLimitExceeded", err)
	}

	// Duplicate BYMONTH and ordinal BYDAY entries are deduplicated without breaking Rule().
	dupParts := rrule.RuleParts{
		Freq:    rrule.Yearly,
		DTStart: &start,
		ByMonth: []int{1, 1, 1, 1, 6, 6},
		ByDay:   []rrule.NthWeekday{rrule.Nth(1, rrule.Monday), rrule.Nth(1, rrule.Monday), rrule.Nth(-1, rrule.Friday)},
		Count:   4,
	}
	dupR, err := rrule.New(dupParts)
	if err != nil {
		t.Fatalf("New dupParts: %v", err)
	}
	if len(dupR.Rule().ByMonth) != 6 {
		t.Errorf("Rule().ByMonth len = %d, want 6 (original preserved)", len(dupR.Rule().ByMonth))
	}
	occs, err := dupR.Occurrences(0)
	if err != nil || len(occs) != 4 {
		t.Fatalf("dupR Occurrences = %d, %v; want 4", len(occs), err)
	}
}

func TestGateDSTConsistencyAndOrdering(t *testing.T) {
	ny := mustLoc(t, "America/New_York")

	// ParseDate and Parse DTSTART both advance spring-forward gap times forward (02:30 -> 03:30-04:00).
	gapDate, err := rrule.ParseDate("2026-03-08 02:30:00", ny)
	if err != nil {
		t.Fatalf("ParseDate gap: %v", err)
	}
	wantGap := time.Date(2026, 3, 8, 3, 30, 0, 0, ny)
	if !gapDate.Equal(wantGap) {
		t.Errorf("ParseDate(2026-03-08 02:30:00, NY) = %v, want %v", gapDate, wantGap)
	}

	gapRule, err := rrule.Parse("DTSTART;TZID=America/New_York:20260308T023000\nRRULE:FREQ=DAILY;COUNT=1")
	if err != nil {
		t.Fatalf("Parse gap DTSTART: %v", err)
	}
	if !gapRule.DTStart().Equal(wantGap) {
		t.Errorf("gapRule.DTStart() = %v, want %v", gapRule.DTStart(), wantGap)
	}

	// Daily rule crossing spring-forward: OccursAt recognizes shifted 03:30-04:00.
	crossRule, err := rrule.Parse("DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3")
	if err != nil {
		t.Fatalf("Parse crossRule: %v", err)
	}
	crossOccs, err := crossRule.Occurrences(0)
	if err != nil || len(crossOccs) != 3 {
		t.Fatalf("crossRule Occurrences = %v, %v", crossOccs, err)
	}
	for _, occ := range crossOccs {
		ok, err := crossRule.OccursAt(occ)
		if err != nil || !ok {
			t.Errorf("crossRule.OccursAt(%v) = %v, %v; want true", occ, ok, err)
		}
	}

	// Infinite daily rule crossing spring-forward (analytical OccursAt path).
	infCross, err := rrule.Parse("DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY")
	if err != nil {
		t.Fatalf("Parse infCross: %v", err)
	}
	if ok, err := infCross.OccursAt(wantGap); err != nil || !ok {
		t.Errorf("infCross.OccursAt(03:30-04:00) = %v, %v; want true", ok, err)
	}

	// NormalizeTime preserves distinct fall-back instants.
	firstFallback, err := time.Parse(time.RFC3339Nano, "2026-11-01T01:30:00.500000000-04:00")
	if err != nil {
		t.Fatal(err)
	}
	secondFallback, err := time.Parse(time.RFC3339Nano, "2026-11-01T01:30:00.500000000-05:00")
	if err != nil {
		t.Fatal(err)
	}
	n1 := rrule.NormalizeTime(firstFallback.In(ny))
	n2 := rrule.NormalizeTime(secondFallback.In(ny))
	if n1.Equal(n2) {
		t.Errorf("NormalizeTime collapsed distinct fall-back instants: %v == %v", n1, n2)
	}
	if n1.Nanosecond() != 0 || n2.Nanosecond() != 0 {
		t.Errorf("NormalizeTime did not strip nanoseconds: %v, %v", n1, n2)
	}

	// Fall-back analytical OccursAt matches only the emitted instant (EDT -04:00), not EST -05:00.
	fbRule, err := rrule.Parse("DTSTART;TZID=America/New_York:20261101T003000\nRRULE:FREQ=HOURLY")
	if err != nil {
		t.Fatalf("Parse fbRule: %v", err)
	}
	if ok, err := fbRule.OccursAt(n1); err != nil || !ok {
		t.Errorf("fbRule.OccursAt(first fall-back %v) = %v, %v; want true", n1, ok, err)
	}
	if ok, err := fbRule.OccursAt(n2); err != nil || ok {
		t.Errorf("fbRule.OccursAt(second fall-back %v) = %v, %v; want false", n2, ok, err)
	}

	// BYHOUR=2,3;BYMINUTE=0,30 on NY spring-forward emits strictly sorted, deduplicated times.
	dupGap, err := rrule.Parse("DTSTART;TZID=America/New_York:20260308T000000\nRRULE:FREQ=DAILY;BYHOUR=2,3;BYMINUTE=0,30;UNTIL=20260308T235959Z")
	if err != nil {
		t.Fatalf("Parse dupGap: %v", err)
	}
	gotGap, err := dupGap.Occurrences(0)
	if err != nil {
		t.Fatalf("dupGap Occurrences: %v", err)
	}
	wantDedup := []time.Time{
		time.Date(2026, 3, 8, 3, 0, 0, 0, ny),
		time.Date(2026, 3, 8, 3, 30, 0, 0, ny),
	}
	assertTimesEqual(t, gotGap, wantDedup)

	// BYSECOND=60 is recognized by OccursAt.
	leapSecRule, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;BYHOUR=9;BYMINUTE=0;BYSECOND=60")
	if err != nil {
		t.Fatalf("Parse leapSecRule: %v", err)
	}
	occs60, err := leapSecRule.Occurrences(2)
	if err != nil || len(occs60) != 2 {
		t.Fatalf("leapSecRule Occurrences = %v, %v", occs60, err)
	}
	for _, occ := range occs60 {
		if ok, err := leapSecRule.OccursAt(occ); err != nil || !ok {
			t.Errorf("leapSecRule.OccursAt(%v) = %v, %v; want true", occ, ok, err)
		}
	}
}

func TestGatePreLimitAndIntegerBounds(t *testing.T) {
	// Oversized RuleParts slice rejected before cloning.
	bigSlice := make([]int, 600)
	for i := range bigSlice {
		bigSlice[i] = 1
	}
	if _, err := rrule.New(rrule.RuleParts{Freq: rrule.Yearly, ByMonth: bigSlice}); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("oversized RuleParts err = %v, want ErrLimitExceeded", err)
	}

	// NewFromMap rejects oversized map, oversized string list, out-of-range int64/float64,
	// and avoids formatting arbitrary []any elements with %v.
	bigMap := make(map[string]any, 40)
	for i := 0; i < 40; i++ {
		bigMap["K"+strings.Repeat("x", i)] = 1
	}
	if _, err := rrule.NewFromMap(bigMap); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("oversized map err = %v, want ErrLimitExceeded", err)
	}
	if _, err := rrule.NewFromMap(map[string]any{
		"FREQ":    "DAILY",
		"BYMONTH": strings.Repeat("1,", 600) + "1",
	}); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("oversized string list err = %v, want ErrLimitExceeded", err)
	}
	if _, err := rrule.NewFromMap(map[string]any{
		"FREQ": int64(1)<<32 + int64(rrule.Daily),
	}); !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("wrapped int64 FREQ err = %v, want ErrInvalidRule", err)
	}
	sentinel := map[string]string{"secret": "DO_NOT_ECHO_THIS"}
	_, err := rrule.NewFromMap(map[string]any{
		"FREQ":    "DAILY",
		"BYMONTH": []any{sentinel},
	})
	if !errors.Is(err, rrule.ErrInvalidRule) {
		t.Errorf("invalid []any element err = %v, want ErrInvalidRule", err)
	} else if strings.Contains(err.Error(), "DO_NOT_ECHO_THIS") {
		t.Errorf("error echoed recursive []any element value: %v", err)
	}

	// Year bounds enforced on weekly spillover and analytical OccursAt.
	limits := rrule.DefaultLimits()
	limits.MaxYear = 2026
	spillRule, err := rrule.Parse("DTSTART:20261229T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=TU,FR;COUNT=3", rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("Parse spillRule: %v", err)
	}
	if _, err := spillRule.Occurrences(0); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("weekly spillover past MaxYear err = %v, want ErrLimitExceeded", err)
	}
	infYear, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY", rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("Parse infYear: %v", err)
	}
	if ok, err := infYear.OccursAt(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrLimitExceeded) || ok {
		t.Errorf("OccursAt past MaxYear = (%v, %v), want (false, ErrLimitExceeded)", ok, err)
	}

	// Order-independent RRULE before DTSTART still validates UNTIL format.
	if _, err := rrule.Parse("RRULE:FREQ=DAILY;UNTIL=20260110T090000Z\nDTSTART:20260101"); !errors.Is(err, rrule.ErrInvalidRFC) {
		t.Errorf("RRULE before DATE DTSTART with UTC UNTIL err = %v, want ErrInvalidRFC", err)
	}

	// ParseTimeZone rejects raw overlength whitespace-padded input and non-digit fixed offset.
	if _, err := rrule.ParseTimeZone(strings.Repeat(" ", 200) + "UTC"); !errors.Is(err, rrule.ErrInvalidTimezone) {
		t.Errorf("overlength padded TZID err = %v, want ErrInvalidTimezone", err)
	}
	if _, err := rrule.ParseTimeZone("+-1:00"); !errors.Is(err, rrule.ErrInvalidTimezone) {
		t.Errorf("malformed fixed offset +-1:00 err = %v, want ErrInvalidTimezone", err)
	}

	// Oversized BYDAY slice element and oversized numeric map string rejected without echoing value.
	hugeTok := strings.Repeat("A", 200)
	if _, err := rrule.NewFromMap(map[string]any{
		"FREQ":  "DAILY",
		"BYDAY": []string{hugeTok},
	}); err == nil || strings.Contains(err.Error(), hugeTok) {
		t.Errorf("oversized BYDAY element err = %v, want error without huge token", err)
	}
	hugeNum := strings.Repeat(" ", 200) + "5"
	if _, err := rrule.NewFromMap(map[string]any{
		"FREQ":  "DAILY",
		"COUNT": hugeNum,
	}); err == nil || strings.Contains(err.Error(), hugeNum) {
		t.Errorf("oversized COUNT string err = %v, want error without huge string", err)
	}

	// Final unterminated line counted in MaxLines.
	lineLim := rrule.DefaultLimits()
	lineLim.MaxLines = 2
	if _, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY\nEXTRA:1", rrule.WithLimits(lineLim)); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("3 lines with MaxLines=2 err = %v, want ErrLimitExceeded", err)
	}

	// Finite rule OccursAt still enforces [MinYear, MaxYear] consistently.
	finYear, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3", rrule.WithLimits(limits))
	if err != nil {
		t.Fatalf("Parse finYear: %v", err)
	}
	if _, err := finYear.OccursAt(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)); !errors.Is(err, rrule.ErrLimitExceeded) {
		t.Errorf("finite rule OccursAt past MaxYear err = %v, want ErrLimitExceeded", err)
	}
}

func TestGateRecheckDSTAndIteratorReuse(t *testing.T) {
	berlin := mustLoc(t, "Europe/Berlin")
	ny := mustLoc(t, "America/New_York")
	apia := mustLoc(t, "Pacific/Apia")

	// Berlin 7-minute recurrence across spring-forward (2026-03-29 02:00->03:00) preserves 03:02.
	berlin7, err := rrule.Parse("DTSTART;TZID=Europe/Berlin:20260329T015900\nRRULE:FREQ=MINUTELY;INTERVAL=7;COUNT=6")
	if err != nil {
		t.Fatalf("Parse berlin7: %v", err)
	}
	got7, err := berlin7.Occurrences(0)
	if err != nil {
		t.Fatalf("berlin7 Occurrences: %v", err)
	}
	want7 := []time.Time{
		time.Date(2026, 3, 29, 1, 59, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 2, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 6, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 9, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 13, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 16, 0, 0, berlin),
	}
	assertTimesEqual(t, got7, want7)
	for _, occ := range want7 {
		if ok, err := berlin7.OccursAt(occ); err != nil || !ok {
			t.Errorf("berlin7.OccursAt(%v) = (%v, %v), want true", occ, ok, err)
		}
	}

	// Berlin 40-minute recurrence across spring-forward preserves 03:10 and 03:30.
	berlin40, err := rrule.Parse("DTSTART;TZID=Europe/Berlin:20260329T003000\nRRULE:FREQ=MINUTELY;INTERVAL=40;BYSECOND=0;UNTIL=20260329T020000Z")
	if err != nil {
		t.Fatalf("Parse berlin40: %v", err)
	}
	got40, err := berlin40.Occurrences(0)
	if err != nil {
		t.Fatalf("berlin40 Occurrences: %v", err)
	}
	want40 := []time.Time{
		time.Date(2026, 3, 29, 0, 30, 0, 0, berlin),
		time.Date(2026, 3, 29, 1, 10, 0, 0, berlin),
		time.Date(2026, 3, 29, 1, 50, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 10, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 30, 0, 0, berlin),
		time.Date(2026, 3, 29, 3, 50, 0, 0, berlin),
	}
	assertTimesEqual(t, got40, want40)

	// UNTIL falling between 03:10 and 03:30 still yields 03:10!
	berlin40Mid, err := rrule.Parse("DTSTART;TZID=Europe/Berlin:20260329T003000\nRRULE:FREQ=MINUTELY;INTERVAL=40;BYSECOND=0;UNTIL=20260329T012000Z")
	if err != nil {
		t.Fatalf("Parse berlin40Mid: %v", err)
	}
	got40Mid, err := berlin40Mid.Occurrences(0)
	if err != nil {
		t.Fatalf("berlin40Mid Occurrences: %v", err)
	}
	assertTimesEqual(t, got40Mid, want40[:4])

	// New York 40-minute recurrence with BYSETPOS=1 preserves 03:10 and 03:30 in sorted order.
	ny40Pos, err := rrule.Parse("DTSTART;TZID=America/New_York:20260308T003000\nRRULE:FREQ=MINUTELY;INTERVAL=40;BYSECOND=0;BYSETPOS=1;UNTIL=20260308T080000Z")
	if err != nil {
		t.Fatalf("Parse ny40Pos: %v", err)
	}
	gotNY40, err := ny40Pos.Occurrences(0)
	if err != nil {
		t.Fatalf("ny40Pos Occurrences: %v", err)
	}
	wantNY40 := []time.Time{
		time.Date(2026, 3, 8, 0, 30, 0, 0, ny),
		time.Date(2026, 3, 8, 1, 10, 0, 0, ny),
		time.Date(2026, 3, 8, 1, 50, 0, 0, ny),
		time.Date(2026, 3, 8, 3, 10, 0, 0, ny),
		time.Date(2026, 3, 8, 3, 30, 0, 0, ny),
		time.Date(2026, 3, 8, 3, 50, 0, 0, ny),
	}
	assertTimesEqual(t, gotNY40, wantNY40)

	// Pacific/Apia 24-hour dateline skip (Friday Dec 30, 2011 -> Saturday Dec 31, 2011):
	// expansion and OccursAt agree.
	apiaRule, err := rrule.Parse("DTSTART;TZID=Pacific/Apia:20111223T120000\nRRULE:FREQ=WEEKLY;BYDAY=FR;COUNT=3")
	if err != nil {
		t.Fatalf("Parse apiaRule: %v", err)
	}
	gotApia, err := apiaRule.Occurrences(0)
	if err != nil {
		t.Fatalf("apiaRule Occurrences: %v", err)
	}
	wantApia := []time.Time{
		time.Date(2011, 12, 23, 12, 0, 0, 0, apia),
		time.Date(2011, 12, 31, 12, 0, 0, 0, apia),
		time.Date(2012, 1, 6, 12, 0, 0, 0, apia),
	}
	assertTimesEqual(t, gotApia, wantApia)
	apiaInf, err := rrule.Parse("DTSTART;TZID=Pacific/Apia:20111223T120000\nRRULE:FREQ=WEEKLY;BYDAY=FR")
	if err != nil {
		t.Fatalf("Parse apiaInf: %v", err)
	}
	if ok, err := apiaInf.OccursAt(wantApia[1]); err != nil || !ok {
		t.Errorf("apiaInf.OccursAt(%v) = (%v, %v), want true", wantApia[1], ok, err)
	}

	// Saved All() sequence gets a fresh stepBudget per traversal and is safe concurrently.
	lim := rrule.DefaultLimits()
	lim.MaxIterations = 30
	reusable, err := rrule.Parse("DTSTART:20260101T000000Z\nRRULE:FREQ=DAILY;COUNT=10", rrule.WithLimits(lim))
	if err != nil {
		t.Fatalf("Parse reusable: %v", err)
	}
	seq := reusable.All()
	var wg sync.WaitGroup
	for g := 0; g < 6; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			count := 0
			for _, err := range seq {
				if err != nil {
					t.Errorf("reused seq err: %v", err)
					return
				}
				count++
			}
			if count != 10 {
				t.Errorf("reused seq count = %d, want 10", count)
			}
		}()
	}
	wg.Wait()
}
