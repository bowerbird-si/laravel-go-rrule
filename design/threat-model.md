# Threat model: `laravel-go-rrule`

This package parses and expands RFC 5545 recurrence rules (`RRULE`, `EXRULE`, `DTSTART`, `RDATE`, `EXDATE`) and renders human-readable recurrence descriptions. Applications commonly accept recurrence strings from end users, calendar imports (`.ics`), webhook payloads, and API requests, so all string and untyped map inputs are treated as untrusted.

## Assets and trust boundaries

1. **Application CPU and wall-clock time** — untrusted `RRULE`/`RSet` strings and maps must not trigger unbounded loops, catastrophic backtracking, Cartesian candidate scans, or quadratic work during parsing, expansion, `OccursAt`, or `Count`.
2. **Application memory** — untrusted rules must not cause unbounded slice allocations (via huge `COUNT`, parse-time Cartesian time-of-day tables, large `RDATE`/`EXDATE` lists, deeply nested `RSet` graphs, or retained occurrence caches).
3. **Host filesystem and timezone database** — untrusted `TZID` parameters and locale identifiers must not trigger filesystem path traversal or load arbitrary files.
4. **Calendar correctness and concurrency** — date/time arithmetic must not overflow integers on 32-bit or 64-bit targets, wrap around year boundaries silently, emit unsorted/duplicate instants that skip exclusions, or deadlock under concurrent `RSet` mutations.

## Threats and mitigations

### 1. Denial of service via infinite, dense, or sparse recurrence rules

- **Threat:** An attacker supplies an infinite rule (`FREQ=DAILY` with no `COUNT`/`UNTIL`), a rule with a huge `COUNT` (for example `COUNT=999999999`), a far-future `UNTIL` (`UNTIL=99991231T235959Z`), a dense rule with many `BYHOUR`/`BYMINUTE`/`BYSECOND` values queried after a later date, duplicate `BYxxx` filters, or an unsatisfiable `BYxxx` combination (`FREQ=SECONDLY;BYMONTH=2;BYMONTHDAY=30`, `FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29;INTERVAL=4;DTSTART=20010101`).
- **Mitigation:**
  - `Occurrences(0)`, `OccurrencesBetween(begin, nil, 0)`, and `Count()` reject infinite rules immediately with `ErrInfiniteRule`.
  - Every `RRule` and `RSet` carries configurable `Limits` with safe defaults and hard upper caps (`MaxOccurrences` default `100_000`, `MaxIterations` default `1_000_000`, `MinYear = 1`, `MaxYear = 9999`).
  - Effective filter lists are deduplicated internally while preserving original parts for serialization, and time-of-day combinations are iterated lazily from compact `byhour`/`byminute`/`bysecond` slices rather than materializing a Cartesian slice during parsing.
  - Both consecutive empty cycles and total operation steps—including outer cycles, every candidate evaluated before date construction (including skipped candidates), inner `HOURLY`/`MINUTELY`/`SECONDLY` loops, and `OccursAt` fallback scans—are charged against a single `MaxIterations` budget. Exceeding the budget stops immediately and returns `ErrLimitExceeded`.
  - `INTERVAL`, `COUNT`, and untyped numeric inputs in `NewFromMap` are range-checked in their original width before narrowing, preventing 32-bit (`GOARCH=386`) wraparound or calendar arithmetic overflow.
  - Year bounds (`[MinYear, MaxYear]`) are enforced consistently on construction, `RDATE`/`EXDATE` storage, `OccursAt`, and emitted candidates (including weekly year-boundary spillover).
  - `RRule` and `RSet` do not retain an unbounded internal occurrence cache; iteration streams lazily via `All() iter.Seq2[time.Time, error]`.

### 2. Denial of service via `RSet` exclusion scanning, nesting, and concurrent mutation

- **Threat:** An attacker crafts an `RSet` with many dense or sparse child rules, an `EXRULE` that starts decades before `RRULE`, an `EXRULE` that excludes every occurrence of an infinite `RRULE`, thousands of descending `RDATE`/`EXDATE` values, or a deeply nested, cyclic, or concurrently mutated `RSet` graph.
- **Mitigation:**
  - `RSet` enforces `MaxRules` (default `64`), `MaxDates` (default `10_000`), `MaxLines` (default `1024`), `MaxNestingDepth` (default `8`), and a total descendant node cap (`MaxRules * (MaxNestingDepth + 1)`), rejecting nil/typed-nil children and self-cycles with `ErrInvalidRule`.
  - `AddRRule` and `AddExRule` capture an immutable point-in-time snapshot of any nested `*RSet` before acquiring the parent's lock, preventing lock-order deadlocks, shared-DAG exponential revisits, and post-attachment depth-limit bypasses.
  - `ParseSet` validates and sorts parsed `RDATE` and `EXDATE` batches once in `O(n log n)` time rather than inserting one-by-one.
  - `RSet.All` and `RSet.OccursAt` pass one shared `MaxIterations` operation budget across child initialization, child expansion/membership checks, merge pops, and exclusion scans.
  - `RRule.All` guarantees strictly chronological, deduplicated output (including across DST spring-forward gaps and `BYSECOND=60`), and `RSet.All` verifies monotonic child streams so exclusions cannot be skipped prematurely.

### 3. Oversized or malformed inputs

- **Threat:** Multi-megabyte or whitespace-padded `RRULE`/`RSet` strings, thousands of lines or `BYxxx` list items, oversized structured slices or maps in `New`/`NewFromMap`, NUL bytes, control characters, or recursive error formatting of untrusted map values.
- **Mitigation:**
  - `Parse`, `ParseSet`, `ParseRFC`, `ParseRFCAsSet`, and `laravelrrule.Rule()` (via `Implicit()`) enforce `MaxInputLength` (default `16_384` bytes), raw line count (`MaxLines`), and NUL-byte checks before trimming, unfolding, or splitting.
  - `New` checks slice lengths against `MaxPartValues` before cloning. `NewFromMap` caps map key count, checks string lengths and delimiter counts before splitting, and formats rejected element errors by type (`%T`) rather than recursive `%v`.
  - Parsing uses linear-time scanning without backtracking regular expressions.

### 4. Untrusted `TZID`, locale values, and mutable translation config

- **Threat:** `TZID=../../../etc/passwd`, overly long timezone or locale names, or concurrent mutation of custom translation tables registered with the Laravel adapter.
- **Mitigation:**
  - `ParseTimeZone` checks raw byte length (`<= 128`) before trimming, validates fixed-offset ASCII digits, and rejects NUL bytes, control characters, path traversal (`..`), leading `/`, and backslashes before consulting the pinned Windows-to-IANA table or `time.LoadLocation`.
  - `HumanReadable` embeds all 18 compiled locale catalogs (`i18n_data_gen.go`) and accepts custom translations strictly as in-memory `LocaleTable` values (`WithCustomLocale`), never loading files from disk.
  - Locale strings are length-bounded (`<= 64` bytes, without echoing oversized values in errors) and validated against a strict ASCII locale-tag and charset grammar.
  - `WithCustomLocale`, `laravelrrule.Config.Clone()`, and `laravelrrule.Package.Register()` deep-clone all nested `PluralForms.Exact` maps so caller mutations cannot race with `HumanReadable`.

### 5. Application responsibilities

- Applications accepting recurrence rules from untrusted users should still enforce domain-specific caps (for example lower `WithMaxOccurrences` / `WithMaxIterations`, or requiring finite inclusion rules via `laravelrrule.Rule().FiniteOnly()`) appropriate for their request timeouts and memory budgets.
- See [SECURITY.md](../SECURITY.md) for reporting vulnerabilities.
