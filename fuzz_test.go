package rrule_test

import (
	"testing"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func FuzzParse(f *testing.F) {
	seeds := []string{
		"FREQ=DAILY;COUNT=5",
		"DTSTART:19970902T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=1,3;BYDAY=3TU,-3TH;COUNT=3",
		"DTSTART;TZID=America/New_York:19970902T090000\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3",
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
		_, _ = r.Occurrences(10)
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
		_, _ = set.Occurrences(10)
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
		_, _ = rec.Occurrences(10)
	})
}

func FuzzHumanReadable(f *testing.F) {
	f.Add("en", "en")
	f.Add("fr_BE", "en")
	f.Add("he", "en")
	f.Add("ja", "en")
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
