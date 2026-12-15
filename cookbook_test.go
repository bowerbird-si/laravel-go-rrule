package rrule_test

import (
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func TestCookbookMonthlyBillingWindow(t *testing.T) {
	rule, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	q1Start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	q1End := time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC)
	dates, err := rule.OccurrencesBetween(&q1Start, &q1End, 0)
	if err != nil {
		t.Fatalf("OccurrencesBetween: %v", err)
	}

	want := []string{"2026-01-30", "2026-02-27", "2026-03-31"}
	if len(dates) != len(want) {
		t.Fatalf("got %d dates (%v), want %d", len(dates), dates, len(want))
	}
	for i, w := range want {
		if got := dates[i].Format("2006-01-02"); got != w {
			t.Errorf("dates[%d] = %s, want %s", i, got, w)
		}
	}
}

func TestCookbookStandupRSet(t *testing.T) {
	loc := mustLoc(t, "America/New_York")

	set, err := rrule.NewSet()
	if err != nil {
		t.Fatalf("NewSet: %v", err)
	}
	if err := set.AddRRuleString("DTSTART;TZID=America/New_York:20260105T093000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=5"); err != nil {
		t.Fatalf("AddRRuleString: %v", err)
	}
	if err := set.AddExDate(time.Date(2026, 1, 7, 9, 30, 0, 0, loc)); err != nil {
		t.Fatalf("AddExDate: %v", err)
	}
	if err := set.AddDate(time.Date(2026, 1, 8, 9, 30, 0, 0, loc)); err != nil {
		t.Fatalf("AddDate: %v", err)
	}

	dates, err := set.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	want := []string{"2026-01-05", "2026-01-08", "2026-01-09", "2026-01-12", "2026-01-14"}
	if len(dates) != len(want) {
		t.Fatalf("got %d dates, want %d", len(dates), len(want))
	}
	for i, w := range want {
		if got := dates[i].Format("2006-01-02"); got != w {
			t.Errorf("dates[%d] = %s, want %s", i, got, w)
		}
	}
}

func TestCookbookLocalizedFrench(t *testing.T) {
	rule, err := rrule.Parse("DTSTART:20260201T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR;UNTIL=20261231T235959Z")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	text, err := rule.HumanReadable(
		rrule.WithLocale("fr"),
		rrule.WithDateFormatter(func(t time.Time) string {
			return t.Format("02/01/2006")
		}),
	)
	if err != nil {
		t.Fatalf("HumanReadable: %v", err)
	}
	want := "une semaine sur deux le lundi et vendredi, à partir du 01/02/2026, jusqu'au 31/12/2026"
	if text != want {
		t.Errorf("got %q, want %q", text, want)
	}
}

func TestHomeTomlExamples(t *testing.T) {
	set, err := rrule.ParseSet(
		"DTSTART:20260105T090000Z\n" +
			"RRULE:FREQ=DAILY;COUNT=4\n" +
			"EXDATE:20260106T090000Z\n" +
			"RDATE:20260110T090000Z",
	)
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	dates, err := set.Occurrences(0)
	if err != nil {
		t.Fatalf("Occurrences: %v", err)
	}
	want := []string{"2026-01-05", "2026-01-07", "2026-01-08", "2026-01-10"}
	if len(dates) != len(want) {
		t.Fatalf("got %d dates, want %d", len(dates), len(want))
	}
	for i, w := range want {
		if got := dates[i].Format("2006-01-02"); got != w {
			t.Errorf("dates[%d] = %s, want %s", i, got, w)
		}
	}
}
