package rrule_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func TestHumanReadableEnglish(t *testing.T) {
	cases := []struct {
		name  string
		input string
		opts  []rrule.HumanOption
		want  string
	}{
		{
			"daily with until",
			"DTSTART:20170202T000000Z\nRRULE:FREQ=DAILY;UNTIL=20170205T000000Z",
			[]rrule.HumanOption{rrule.WithLocale("en")},
			"daily, starting from 2017-02-02 00:00:00, until 2017-02-05 00:00:00",
		},
		{
			"no start",
			"DTSTART:20170202T000000Z\nRRULE:FREQ=DAILY;UNTIL=20170205T000000Z",
			[]rrule.HumanOption{rrule.WithLocale("en_IE"), rrule.WithIncludeStart(false)},
			"daily, until 2017-02-05 00:00:00",
		},
		{
			"explicit infinite false",
			"DTSTART:19970901T090000Z\nRRULE:FREQ=YEARLY;INTERVAL=2",
			[]rrule.HumanOption{rrule.WithLocale("en"), rrule.WithExplicitInfinite(false)},
			"every 2 years, starting from 1997-09-01 09:00:00",
		},
		{
			"start time only monthly",
			"DTSTART:20170202T161500Z\nRRULE:FREQ=MONTHLY;BYMONTHDAY=2",
			[]rrule.HumanOption{rrule.WithLocale("en"), rrule.WithStartTimeOnly(true), rrule.WithExplicitInfinite(false)},
			"monthly on the 2nd of the month at 16:15:00",
		},
		{
			"start time only hourly",
			"DTSTART:20170202T063000Z\nRRULE:FREQ=HOURLY;INTERVAL=7",
			[]rrule.HumanOption{rrule.WithLocale("en"), rrule.WithStartTimeOnly(true), rrule.WithExplicitInfinite(false)},
			"every 7 hours starting at 06:30:00",
		},
		{
			"yearly with bymonth switches x_of_the_y to monthly",
			"RRULE:FREQ=YEARLY;BYMONTH=3,6,9;BYDAY=+2TU",
			[]rrule.HumanOption{rrule.WithLocale("en"), rrule.WithIncludeStart(false), rrule.WithExplicitInfinite(false)},
			"yearly on the second Tuesday of the month in March, June and September",
		},
		{
			"yearly without bymonth uses of the year",
			"RRULE:FREQ=YEARLY;BYDAY=+6WE",
			[]rrule.HumanOption{rrule.WithLocale("en"), rrule.WithIncludeStart(false), rrule.WithExplicitInfinite(false)},
			"yearly on the 6th Wednesday of the year",
		},
		{
			"custom date formatter",
			"DTSTART:20190110T120000Z\nRRULE:FREQ=DAILY;UNTIL=20190405T055959Z",
			[]rrule.HumanOption{rrule.WithDateFormatter(func(time.Time) string { return "X" })},
			"daily, starting from X, until X",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := rrule.Parse(tc.input)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got, err := r.HumanReadable(tc.opts...)
			if err != nil {
				t.Fatalf("HumanReadable: %v", err)
			}
			if got != tc.want {
				t.Errorf("HumanReadable = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHumanReadableAllBuiltinLocales(t *testing.T) {
	locales := rrule.SupportedLocales()
	if len(locales) != 18 {
		t.Fatalf("expected 18 built-in locales, got %d: %v", len(locales), locales)
	}
	r, err := rrule.Parse("DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR;COUNT=5")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, loc := range locales {
		out, err := r.HumanReadable(rrule.WithLocale(loc), rrule.WithoutFallback())
		if err != nil {
			t.Errorf("locale %q: unexpected error: %v", loc, err)
			continue
		}
		if strings.TrimSpace(out) == "" {
			t.Errorf("locale %q: empty output", loc)
		}
	}
}

func TestHumanReadableHebrewShortenedWeekdays(t *testing.T) {
	r, err := rrule.Parse("RRULE:FREQ=WEEKLY;BYDAY=MO,WE")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got, err := r.HumanReadable(rrule.WithLocale("he"), rrule.WithIncludeStart(false), rrule.WithExplicitInfinite(false))
	if err != nil {
		t.Fatalf("HumanReadable(he): %v", err)
	}
	if !strings.Contains(got, "ימים ") {
		t.Errorf("Hebrew multi-weekday list should use shortened prefix, got %q", got)
	}
}

func TestHumanReadableCustomOverrideAndErrors(t *testing.T) {
	r, err := rrule.Parse("DTSTART:20170202T000000Z\nRRULE:FREQ=YEARLY;UNTIL=20170205T000000Z")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	custom := rrule.LocaleTable{
		Yearly: rrule.PluralForms{Exact: map[string]string{"1": "chaque année"}, Else: "tous les %{interval} ans"},
	}
	got, err := r.HumanReadable(rrule.WithLocale("fr_BE"), rrule.WithCustomLocale("fr_BE", custom))
	if err != nil {
		t.Fatalf("HumanReadable custom fr_BE: %v", err)
	}
	want := "chaque année, à partir du 2017-02-02 00:00:00, jusqu'au 2017-02-05 00:00:00"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// Unknown locale with fallback disabled returns ErrLocaleNotFound
	if _, err := r.HumanReadable(rrule.WithLocale("xx"), rrule.WithoutFallback()); !errors.Is(err, rrule.ErrLocaleNotFound) {
		t.Errorf("unknown locale err = %v, want ErrLocaleNotFound", err)
	}

	// Malformed locale returns ErrInvalidLocale even with fallback
	if _, err := r.HumanReadable(rrule.WithLocale("invalid_locale_tag")); !errors.Is(err, rrule.ErrInvalidLocale) {
		t.Errorf("invalid locale err = %v, want ErrInvalidLocale", err)
	}

	// Default English fallback when only an unknown locale is supplied.
	fbOut, err := r.HumanReadable(rrule.WithLocale("xx"))
	if err != nil {
		t.Fatalf("HumanReadable default fallback: %v", err)
	}
	wantEN := "yearly, starting from 2017-02-02 00:00:00, until 2017-02-05 00:00:00"
	if fbOut != wantEN {
		t.Errorf("default fallback = %q, want %q", fbOut, wantEN)
	}

	// Overlength locale error does not echo the oversized string.
	hugeLocale := strings.Repeat("a", 200)
	_, err = r.HumanReadable(rrule.WithLocale(hugeLocale))
	if !errors.Is(err, rrule.ErrInvalidLocale) {
		t.Errorf("overlength locale err = %v, want ErrInvalidLocale", err)
	} else if strings.Contains(err.Error(), hugeLocale) {
		t.Errorf("overlength locale error echoed entire input")
	}

	// C.UTF-8 is accepted; invalid C. suffix is rejected.
	if got, err := r.HumanReadable(rrule.WithLocale("C.UTF-8")); err != nil || got != wantEN {
		t.Errorf("C.UTF-8 = (%q, %v), want (%q, nil)", got, err, wantEN)
	}
	if _, err := r.HumanReadable(rrule.WithLocale("C.bad!charset")); !errors.Is(err, rrule.ErrInvalidLocale) {
		t.Errorf("C.bad!charset err = %v, want ErrInvalidLocale", err)
	}
}
