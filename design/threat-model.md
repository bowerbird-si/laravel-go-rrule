# Threat model: `laravel-go-rrule`

This package parses and expands RFC 5545 recurrence rules (`RRULE`, `EXRULE`, `DTSTART`, `RDATE`, `EXDATE`) and renders human-readable recurrence descriptions. Applications commonly accept recurrence strings from end users, calendar imports (`.ics`), webhook payloads, and API requests, so all string inputs are treated as untrusted.

## Assets and trust boundaries

1. **Application CPU and wall-clock time** — untrusted `RRULE`/`RSet` strings must not trigger unbounded loops, catastrophic backtracking, or quadratic work during parsing, expansion, `OccursAt`, or `Count`.
2. **Application memory** — untrusted rules must not cause unbounded slice allocations (via huge `COUNT`, large `RDATE`/`EXDATE` lists, deeply nested `RSet`s, or retained occurrence caches).
3. **Host filesystem and timezone database** — untrusted `TZID` parameters and locale identifiers must not trigger filesystem path traversal or load arbitrary files.
4. **Calendar correctness** — date/time arithmetic must not overflow integers or wrap around year boundaries silently.

## Threats and mitigations

### 1. Denial of service via infinite or sparse recurrence rules

- **Threat:** An attacker supplies an infinite rule (`FREQ=DAILY` with no `COUNT`/`UNTIL`), a rule with a huge `COUNT` (for example `COUNT=999999999`), a far-future `UNTIL` (`UNTIL=99991231T235959Z`), or an unsatisfiable `BYxxx` combination (`FREQ=SECONDLY;BYMONTH=2;BYMONTHDAY=30`, `FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29;INTERVAL=4;DTSTART=20010101`).
- **Mitigation:**
  - `Occurrences(0)`, `OccurrencesBetween(begin, nil, 0)`, and `Count()` reject infinite rules immediately with `ErrInfiniteRule`.
  - Every `RRule` and `RSet` carries configurable `Limits` with safe defaults and hard upper caps (`MaxOccurrences` default `100_000`, `MaxIterations` default `1_000_000`, `MinYear = 1`, `MaxYear = 9999`).
  - Both consecutive empty cycles (matching PHP `MAX_CYCLES`) and total iteration steps (including inner `HOURLY`/`MINUTELY`/`SECONDLY` loops) are accounted against `MaxIterations`. Exceeding the budget stops iteration and returns `ErrLimitExceeded`.
  - `INTERVAL` and `COUNT` are validated against safe upper bounds (`MaxInterval = 1_000_000`, `COUNT` bounded against overflow) so calendar increments cannot overflow `int` or wrap `time.Time`.
  - `RRule` and `RSet` do not retain an unbounded internal occurrence cache; iteration streams lazily via `All() iter.Seq2[time.Time, error]`.

### 2. Denial of service via `RSet` exclusion scanning and nesting

- **Threat:** An attacker crafts an `RSet` with an `EXRULE` that starts decades before `RRULE`, or an `EXRULE` that excludes every occurrence of an infinite `RRULE` (causing an infinite scan while looking for the first non-excluded occurrence), or a deeply nested / cyclic `RSet` graph.
- **Mitigation:**
  - `RSet` enforces `MaxRules` (default `64`), `MaxDates` (default `10_000`), `MaxLines` (default `1024`), and `MaxNestingDepth` (default `8`), rejecting self-cycles and excessive depth.
  - The `RSet` min-heap merge iterator charges every candidate popped from the inclusion and exclusion heaps against `MaxIterations`, bounding total work even when every inclusion is excluded or an `EXRULE` starts far in the past.

### 3. Oversized or malformed RFC input

- **Threat:** Multi-megabyte `RRULE`/`RSet` strings, thousands of `BYxxx` list items, NUL bytes, control characters, or malformed parameter lists.
- **Mitigation:**
  - `Parse`, `ParseSet`, and `ParseRFC` reject inputs exceeding `MaxInputLength` (default `16_384` bytes), inputs containing NUL bytes, lines exceeding `MaxLines`, and `BYxxx` lists exceeding `MaxPartValues` (default `512`).
  - Parsing uses linear-time scanning without backtracking regular expressions.

### 4. Untrusted `TZID` and locale values

- **Threat:** `TZID=../../../etc/passwd`, overly long timezone names, or arbitrary `custom_path` file inclusion in `HumanReadable`.
- **Mitigation:**
  - `ParseTimeZone` validates length (`<= 128` bytes) and restricts characters before consulting the pinned Windows-to-IANA table or `time.LoadLocation`, rejecting path traversal (`..`), leading `/`, backslashes, and control characters.
  - `HumanReadable` embeds all 18 upstream locales in compiled Go data (`i18n_data_gen.go`) and accepts custom translations only as in-memory `LocaleTable` values (`WithCustomLocale`), never loading or executing files from a caller-supplied filesystem path.
  - Locale strings are length-bounded (`<= 64` bytes) and validated against a strict ASCII locale-tag grammar.

### 5. Application responsibilities

- Applications accepting recurrence rules from untrusted users should still enforce domain-specific caps (for example lower `WithMaxOccurrences` / `WithMaxIterations`, or requiring `IsFinite()` via `laravelrrule.Rule().FiniteOnly()`) appropriate for their request timeouts and memory budgets.
- See [SECURITY.md](../SECURITY.md) for reporting vulnerabilities.
