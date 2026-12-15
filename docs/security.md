# Security

Understand what `laravel-go-rrule` enforces when parsing and expanding untrusted RFC 5545 recurrence strings, and which limits your application should still configure.

## Trust boundaries

- **Untrusted:** `RRULE`, `EXRULE`, `DTSTART`, `RDATE`, and `EXDATE` strings, `TZID` parameters, and locale tags supplied by users, `.ics` imports, webhooks, or HTTP payloads.
- **Trusted:** `rrule.Limits` and `laravelrrule.Config` set by the application operator.

See the full [threat model](../design/threat-model.md) for threat scenarios and mitigations.

## What this package enforces

- **Bounded input size and syntax:** `Parse`, `ParseSet`, and `ParseRFC` reject inputs larger than `Limits.MaxInputLength` (default 16 KiB, ceiling 1 MiB), inputs containing NUL bytes, blocks with more than `Limits.MaxLines` lines (default 1024), and `BYxxx` lists with more than `Limits.MaxPartValues` entries (default 512).
- **Bounded expansion and iteration work:** Every iterator (`RRule.All`, `RSet.All`) enforces both consecutive empty-cycle limits and a total step counter (`Limits.MaxIterations`, default 1,000,000, ceiling 10,000,000) covering outer cycles, inner `HOURLY`/`MINUTELY`/`SECONDLY` loops, and `RSet` exclusion scans. Exceeding the budget stops immediately with `ErrLimitExceeded`.
- **Bounded memory allocation:** `Occurrences`, `OccurrencesBetween`, `OccurrencesAfter`, `OccurrencesBefore`, `At`, and `Count` enforce `Limits.MaxOccurrences` (default 100,000, ceiling 1,000,000). Infinite rules reject unbounded materialization immediately with `ErrInfiniteRule`. Neither `*RRule` nor `*RSet` retains an unbounded occurrence cache.
- **Bounded `RSet` size and nesting:** `RSet` caps inclusion/exclusion rules (`Limits.MaxRules`, default 64), inclusion/exclusion dates (`Limits.MaxDates`, default 10,000), and nested `RSet` depth (`Limits.MaxNestingDepth`, default 8), rejecting self-cycles and cyclic graphs with `ErrInvalidRule`.
- **Safe timezone and locale handling:** `ParseTimeZone` bounds `TZID` length (`MaxTimezoneLength = 128`) and rejects NUL bytes, control characters, backslashes, leading `/`, and `..` before loading timezones. `HumanReadable` embeds compiled locale tables and never loads or executes files from disk.
- **Calendar overflow protection:** `INTERVAL` is bounded (`Limits.MaxInterval`, default 1,000,000), years stay within `[1, 9999]`, and `OccursAt` date arithmetic uses `int64` Unix seconds so 32-bit targets (`GOARCH=386`) cannot overflow.
- **Fuzz testing:** Native Go fuzz targets (`FuzzParse`, `FuzzParseSet`, `FuzzParseRFC`, `FuzzHumanReadable`, and `FuzzParseTimeZone`) run against committed corpora in `testdata/fuzz/`.

## What your application must still do

- **Require finite rules when appropriate:** Attach `laravelrrule.Rule().FiniteOnly()` on endpoints where users must specify an end date or count.
- **Tighten per-endpoint budgets:** Lower `WithMaxOccurrences` and `WithMaxIterations` on public or high-traffic endpoints to match your HTTP request timeout and memory budget.
- **Avoid expanding huge date windows:** Always supply a bounded `[begin, end]` window or a small `limit` when rendering calendar views.

## Reporting a vulnerability

Report security issues privately through GitHub's private vulnerability reporting as described in [SECURITY.md](../SECURITY.md).
