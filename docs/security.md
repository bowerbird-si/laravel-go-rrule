# Security

Understand what `laravel-go-rrule` enforces when parsing and expanding untrusted RFC 5545 recurrence strings, and which limits your application should still configure.

## Trust boundaries

- **Untrusted:** `RRULE`, `EXRULE`, `DTSTART`, `RDATE`, and `EXDATE` strings, `TZID` parameters, and locale tags supplied by users, `.ics` imports, webhooks, or HTTP payloads.
- **Trusted:** `rrule.Limits` and `laravelrrule.Config` set by the application operator.

See the full [threat model](../design/threat-model.md) for threat scenarios and mitigations.

## What this package enforces

- **Bounded input size and syntax before normalization:** `Parse`, `ParseSet`, `ParseRFC`, `ParseRFCAsSet`, and `laravelrrule.Rule()` check raw byte length (`Limits.MaxInputLength`, default 16 KiB, ceiling 1 MiB), raw line count (`Limits.MaxLines`, default 1024), and NUL bytes before trimming, unfolding, or splitting. `New` and `NewFromMap` check map size, slice lengths, and delimiter counts (`Limits.MaxPartValues`, default 512) before cloning or splitting.
- **Bounded expansion and aggregate query work:** `RRule.All`, `RRule.OccursAt`, `RSet.All`, and `RSet.OccursAt` share one operation budget (`Limits.MaxIterations`, default 1,000,000, ceiling 10,000,000) covering outer periods, every candidate evaluated before date construction (including skipped candidates), inner `HOURLY`/`MINUTELY`/`SECONDLY` loops, `RSet` child initialization, merge pops, and exclusion scans. Exceeding the budget stops immediately with `ErrLimitExceeded`.
- **Bounded memory allocation:** Time-of-day combinations are iterated lazily from compact slices rather than materialized into a Cartesian slice during parsing. `Occurrences`, `OccurrencesBetween`, `OccurrencesAfter`, `OccurrencesBefore`, `At`, and `Count` enforce `Limits.MaxOccurrences` (default 100,000, ceiling 1,000,000), and infinite rules reject unbounded materialization immediately with `ErrInfiniteRule`. Neither `*RRule` nor `*RSet` retains an unbounded occurrence cache.
- **Bounded `RSet` size, parsing, and immutable nesting:** `RSet` caps inclusion/exclusion rules (`Limits.MaxRules`, default 64), inclusion/exclusion dates (`Limits.MaxDates`, default 10,000, sorted in `O(n log n)` during `ParseSet`), nesting depth (`Limits.MaxNestingDepth`, default 8), and total nested nodes. Nested `*RSet` attachments capture an immutable snapshot before acquiring the parent lock, rejecting typed-nil children and self-cycles while preventing deadlocks and post-attachment depth bypasses.
- **Safe timezone, locale, and translation handling:** `ParseTimeZone` checks raw `TZID` length (`MaxTimezoneLength = 128`), ASCII fixed-offset digits, and rejects NUL bytes, control characters, backslashes, leading `/`, and `..` before loading timezones. `HumanReadable` uses compiled locale catalogs and deep-cloned in-memory `LocaleTable` overrides (`WithCustomLocale`), never loading files from disk.
- **Calendar and integer safety:** `INTERVAL` is bounded (`Limits.MaxInterval`, default 1,000,000), numeric map inputs are range-checked in their original width before narrowing, `[MinYear, MaxYear]` is enforced across constructors, stored dates, `OccursAt`, and emitted candidates, and date differences use `int64` Unix seconds so 32-bit targets (`GOARCH=386`) cannot overflow.
- **Fuzz testing:** Seven native Go fuzz targets (`FuzzParse`, `FuzzParseSet`, `FuzzParseRFC`, `FuzzParseDate`, `FuzzNewFromMap`, `FuzzHumanReadable`, and `FuzzParseTimeZone`) run against committed corpora in `testdata/fuzz/`.

## What your application must still do

- **Require finite inclusion rules when appropriate:** Attach `laravelrrule.Rule().FiniteOnly()` on endpoints where users must specify an end date or count on every inclusion rule (an infinite exclusion rule still cannot add occurrences to a finite inclusion set, though callers should still pair it with an iteration budget).
- **Tighten per-endpoint budgets:** Lower `WithMaxOccurrences` and `WithMaxIterations` on public or high-traffic endpoints to match your HTTP request timeout and memory budget.
- **Avoid expanding huge date windows:** Always supply a bounded `[begin, end]` window or a small `limit` when rendering calendar views.

## Reporting a vulnerability

Report security issues privately through GitHub's private vulnerability reporting as described in [SECURITY.md](../SECURITY.md).
