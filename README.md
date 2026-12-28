# laravel-go-rrule

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-rrule/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-rrule/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-rrule) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-rrule/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20215%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause AND Unicode-DFS-2016](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause%20AND%20Unicode--DFS--2016-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`rlanvin/php-rrule`](https://github.com/rlanvin/php-rrule): RFC 5545 recurrence rules, recurrence sets, and human-readable descriptions.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** alpha — released as `v0.1.1`.

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-rrule
```

```go
package rrule_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rrule"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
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
	// Output:
	// 2026-01-05 09:00
	// 2026-01-07 09:00
	// 2026-01-09 09:00
	// 2026-01-12 09:00
	// weekly on Monday, Wednesday and Friday, 4 times
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [rlanvin/php-rrule](https://github.com/rlanvin/php-rrule) 3.0.0 (commit `93a083db12dc`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 30 | 27 | 3 | 0 | 215 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-rrule/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- **No `ext-intl` date formatter:** `HumanReadable` defaults to ISO-8601 date formatting (`2006-01-02 15:04:05`, or `15:04:05` with `WithStartTimeOnly(true)`), matching PHP's `use_intl = false` mode. Pass `WithDateFormatter` for locale-specific date formatting.
- **In-memory custom locales instead of `custom_path`:** Custom translations are passed as typed `LocaleTable` values via `WithCustomLocale` rather than loading locale files from a filesystem path.
- **Fixed `"en"` default locale:** `HumanReadable` defaults to `"en"` when no locale is specified rather than reading the process locale.
- **Fixed-layout date parser:** `ParseDate` and string dates in `NewFromMap` accept explicit RFC 5545, RFC 3339, ISO-8601, and RFC 1123/822 layouts rather than free-form relative strings such as `"next Monday"`.
- **Immutable, stateless iteration instead of internal cache:** `*RRule` is immutable and safe for concurrent use without retaining an unbounded occurrence cache; `All()` streams lazily via Go iterators (`iter.Seq2`).
- **Strictly chronological, deduplicated DST gap emission:** When a spring-forward gap shift causes nominal times to collide (such as `BYHOUR=2,3;BYMINUTE=0,30` on a spring-forward date), both `RRule` and `RSet` emit sorted, deduplicated timestamps so window queries and exclusions stay consistent.
- **Immutable snapshots for nested `RSet`s:** `AddRRule` and `AddExRule` capture a point-in-time snapshot of any nested `*RSet` so later mutations to the child do not alter the parent or exceed `Limits.MaxNestingDepth`.
- **Resource bounds for untrusted inputs (`Limits`):** Input size, line/rule/date counts, nesting depth, materialization counts, and aggregate operation steps (including candidate evaluation, inner time loops, and `RSet` child/exclusion scans) are bounded and return `ErrLimitExceeded`.
- **Consistent `OccursAt` across `INTERVAL > 1` with `BYHOUR`:** Calendar-day, hour, and minute differences are computed without partial-day borrow so `OccursAt` agrees with `Occurrences` even when an occurrence has an earlier time-of-day than `DTSTART`.
- **32-bit target (`GOARCH=386`):** The stdlib-only root `rrule` package passes all tests on `GOARCH=386`; `laravelrrule` is excluded from `test-386` because `go.laravel.com@v0.3.0/pagination` overflows 32-bit `int`.

## Installation and configuration

Install the module with Go 1.27 or newer:

```sh
go get github.com/bowerbird-si/laravel-go-rrule
```

- Use `github.com/bowerbird-si/laravel-go-rrule` directly in any Go service or CLI with zero third-party dependencies.
- Register `github.com/bowerbird-si/laravel-go-rrule/laravelrrule` in `laravel.Options.Packages` for default timezone, locale, resource limits, Laravel's testable application clock (`date.Now`), and `laravelrrule.Rule()` form validation.

See the [guide](https://github.com/bowerbird-si/laravel-go-rrule/blob/main/docs/index.md) for `RRule`/`RSet` usage, all 18 locales, cookbook recipes, security bounds, and PHP migration notes.

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-rrule` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
47 tests · 215 PHP fixtures · 7 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-rrule`](https://github.com/bowerbird-si/laravel-rust-rrule): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [rlanvin/php-rrule](https://github.com/rlanvin/php-rrule) v3.0.0 (MIT), including its 18 localization catalogs and 137 Windows timezone mappings (from [Unicode CLDR](https://github.com/unicode-org/cldr) `territory="001"`, `Unicode-DFS-2016`) generated via `scripts/sync-i18n.py`, and its upstream basis [python-dateutil](https://github.com/dateutil/dateutil) (BSD-3-Clause). Full third-party licence notices are preserved in [NOTICE](NOTICE) and [LICENSES/](LICENSES/).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause AND Unicode-DFS-2016`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
