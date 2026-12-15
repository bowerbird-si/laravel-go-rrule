# Getting started

Install `laravel-go-rrule`, parse your first RFC 5545 recurrence rule, expand occurrences, and optionally register the Laravel for Go package.

## Prerequisites

- Go 1.27 or newer.
- For framework integration, `go.laravel.com` v0.3.0.

## Install

```shellscript
go get github.com/bowerbird-si/laravel-go-rrule
```

The root `rrule` package uses only the Go standard library and imports no third-party modules.

## Minimal example

Parse an RFC 5545 `DTSTART` + `RRULE` string, collect occurrences, and format a human-readable description:

```go
package main

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rrule"
)

func main() {
	rule, err := rrule.Parse("DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=4")
	if err != nil {
		log.Fatal(err)
	}

	dates, err := rule.Occurrences(0)
	if err != nil {
		log.Fatal(err)
	}
	for _, d := range dates {
		fmt.Println(d.Format("2006-01-02 15:04"))
	}

	desc, err := rule.HumanReadable(rrule.WithIncludeStart(false))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(desc)
}
```

Output:

```text
2026-01-05 09:00
2026-01-07 09:00
2026-01-09 09:00
2026-01-12 09:00
weekly on Monday, Wednesday and Friday, 4 times
```

## Laravel for Go setup

Register `laravelrrule.New()` in `laravel.Options.Packages` to install the per-application `*laravelrrule.Service`, wire `DTSTART` defaults to Laravel's testable clock (`date.Now`), and enable `laravelrrule.Rule()` in form validation:

```go
app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{
		laravelrrule.New(func(cfg *laravelrrule.Config) {
			cfg.Timezone = "Europe/Amsterdam"
			cfg.Locale = "nl"
		}),
	},
})
```

## Next

- Read [RRule and RSet](rrule-and-rset.md) for structured construction, lazy iteration, queries, and exclusions.
- Read [Human-readable descriptions](human-readable.md) for all 18 locales and custom translation tables.
- Read [Laravel integration](laravel.md) for HTTP form validation and `laraveltest` clock travel.
