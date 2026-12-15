# Cookbook

Complete, tested recipes for recurring calendars, holiday exclusions, localized summaries, bounded untrusted input expansion, and Laravel HTTP form validation.

## Expand a monthly billing schedule in a date window

**Goal:** Compute every invoice date inside a calendar quarter for a rule that runs on the last weekday of each month, without materializing an infinite series.

**Setup:** Only the root `rrule` package is required.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func main() {
	rule, err := rrule.Parse("DTSTART:20260101T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1")
	if err != nil {
		log.Fatal(err)
	}

	q1Start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	q1End := time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC)
	dates, err := rule.OccurrencesBetween(&q1Start, &q1End, 0)
	if err != nil {
		log.Fatal(err)
	}
	for _, d := range dates {
		fmt.Println(d.Format("2006-01-02"))
	}
	// 2026-01-30
	// 2026-02-27
	// 2026-03-31
}
```

**How it works and pitfalls:** `OccurrencesBetween` with a non-nil `end` works safely on infinite rules. Never pass `end == nil` and `limit == 0` on an infinite rule; doing so returns `ErrInfiniteRule`.

## Combine a weekly standup with holiday exclusions and makeup sessions

**Goal:** Build an `RSet` for a weekday standup, skip public holidays via `EXDATE`, exclude an entire week via `EXRULE`, and add a one-off makeup session via `RDATE`.

**Setup:** Only the root `rrule` package is required.

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func main() {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		log.Fatal(err)
	}

	set, err := rrule.NewSet()
	if err != nil {
		log.Fatal(err)
	}
	if err := set.AddRRuleString("DTSTART;TZID=America/New_York:20260105T093000\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=5"); err != nil {
		log.Fatal(err)
	}
	if err := set.AddExDate(time.Date(2026, 1, 7, 9, 30, 0, 0, loc)); err != nil {
		log.Fatal(err)
	}
	if err := set.AddDate(time.Date(2026, 1, 8, 9, 30, 0, 0, loc)); err != nil {
		log.Fatal(err)
	}

	dates, err := set.Occurrences(0)
	if err != nil {
		log.Fatal(err)
	}
	for _, d := range dates {
		fmt.Println(d.Format("2006-01-02 15:04 MST"))
	}
}
```

**How it works and pitfalls:** Exclusion dates must match the exact instant (timezone-aware, truncated to seconds). Passing a date in UTC that equals `09:30 EST` (`14:30Z`) still matches because `RSet` compares instants with `time.Time.Equal`.

## Render localized recurrence summaries with a custom date format

**Goal:** Display an RFC 5545 rule in French with a custom human-friendly date layout.

**Setup:** Only the root `rrule` package is required.

```go
rule, err := rrule.Parse("DTSTART:20260201T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR;UNTIL=20261231T235959Z")
if err != nil {
	return err
}

text, err := rule.HumanReadable(
	rrule.WithLocale("fr"),
	rrule.WithDateFormatter(func(t time.Time) string {
		return t.Format("02/01/2006")
	}),
)
// une semaine sur deux le lundi et vendredi, à partir du 01/02/2026, jusqu'au 31/12/2026
```

**How it works and pitfalls:** Pass `rrule.WithoutFallback()` when you want an unknown locale to return `ErrLocaleNotFound` instead of silently falling back to English.

## Safely parse and preview untrusted user RRULE input in a Laravel API

**Goal:** Accept a recurrence rule from a JSON API request, reject infinite or oversized rules at validation time, and return the next 5 occurrences plus a localized summary.

**Setup:** Register `laravelrrule.New()` in `laravel.Options.Packages`.

```go
type CreateSeriesForm struct {
	RRule string `json:"rrule"`
}

func (f *CreateSeriesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.RRule, rule.Required, laravelrrule.Rule().FiniteOnly()),
	)
}

func handleCreateSeries(r *web.Request) *web.Response {
	var form CreateSeriesForm
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	parsed, err := laravelrrule.Parse(r, form.RRule, rrule.WithMaxIterations(50_000))
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	preview, err := parsed.Occurrences(5)
	if err != nil {
		return web.Abort(http.StatusUnprocessableEntity)
	}
	summary, err := laravelrrule.HumanReadable(r, parsed, rrule.WithIncludeStart(false))
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}

	out := make([]string, len(preview))
	for i, t := range preview {
		out[i] = t.Format(time.RFC3339)
	}
	return web.JSON(map[string]any{
		"summary": summary,
		"preview": out,
	})
}
```

**How it works and pitfalls:** `laravelrrule.Rule().FiniteOnly()` parses the string under the application's configured `Limits` and rejects infinite rules before the handler runs. Passing `rrule.WithMaxIterations(50_000)` adds a tighter per-request CPU cap on top of the application default.
