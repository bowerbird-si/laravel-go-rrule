# Troubleshooting

Diagnose and resolve common parsing, validation, timezone, locale, and resource-limit errors in `laravel-go-rrule`.

## `ErrInfiniteRule` on `Occurrences(0)` or `Count()`

- **Symptom:** Calling `rule.Occurrences(0)`, `rule.Count()`, or `rule.OccurrencesBetween(&start, nil, 0)` returns `rrule.ErrInfiniteRule`.
- **Cause:** The rule (or at least one `RRULE` in an `RSet`) has neither `COUNT` nor `UNTIL`, so the series has no end.
- **Fix:** Pass a positive `limit` (`rule.Occurrences(10)`), pass a non-nil `end` time to `OccurrencesBetween`, or stream lazily with `for occ, err := range rule.All()` and `break` when done.

## `ErrInvalidRFC` on `UNTIL` format mismatch

- **Symptom:** `rrule.Parse` returns `ErrInvalidRFC` mentioning `UNTIL` and `DTSTART`.
- **Cause:** RFC 5545 requires `UNTIL` to match `DTSTART`'s form:
  - Date-only `DTSTART:20260101` requires date-only `UNTIL=20260110`.
  - Floating local `DTSTART:20260101T090000` requires floating local `UNTIL=20260110T090000`.
  - UTC (`Z`) or `TZID` `DTSTART` requires UTC `UNTIL=20260110T090000Z`.
- **Fix:** Match the `UNTIL` format to `DTSTART`, or when supplying `DTSTART` programmatically choose `WithDTStartDate`, `WithDTStartLocalTime`, or `WithDTStart`.

## `ErrLimitExceeded` during parsing or expansion

- **Symptom:** `Parse`, `Occurrences`, `Count`, or `All()` returns `rrule.ErrLimitExceeded`.
- **Cause:** The input or recurrence exceeded one of the defaults in `rrule.DefaultLimits()` (for example `MaxOccurrences = 100_000`, `MaxIterations = 1_000_000`, or `MaxInputLength = 16_384`), often due to a high-frequency rule (`FREQ=SECONDLY`) with sparse `BYxxx` filters or an `EXRULE` that excludes every occurrence.
- **Fix:** For trusted internal rules that genuinely need larger budgets, raise the relevant field via `rrule.WithLimits(...)`, `rrule.WithMaxOccurrences(...)`, or `rrule.WithMaxIterations(...)` (up to the `MaxAllowed*` ceiling). For untrusted input, treat `ErrLimitExceeded` as a validation failure.

## `ErrInvalidTimezone` on `TZID`

- **Symptom:** Parsing `DTSTART;TZID=...`, `RDATE;TZID=...`, or `EXDATE;TZID=...` returns `ErrInvalidTimezone`.
- **Cause:** The timezone is neither a valid IANA name, a known Windows timezone name, nor a fixed offset (`+02:00`), or the host container lacks the system `tzdata` database.
- **Fix:** Verify the timezone name (all 137 CLDR Windows names are built in), and in minimal scratch/Alpine containers import `_ "time/tzdata"` or install the OS `tzdata` package.

## `ErrLocaleNotFound` or `ErrInvalidLocale` in `HumanReadable`

- **Symptom:** `HumanReadable` returns `ErrInvalidLocale` or `ErrLocaleNotFound`.
- **Cause:** `ErrInvalidLocale` means the tag does not match RFC/POSIX locale syntax (for example `"english"` instead of `"en"` or `"en_US"`). `ErrLocaleNotFound` means the tag is valid (for example `"xx"`) and fallback was disabled with `WithoutFallback()`.
- **Fix:** Pass a two-letter language code (from `rrule.SupportedLocales()`) or a `lang_REGION` tag, or register a custom translation with `WithCustomLocale`.

## `laravelrrule.From(ctx)` panics

- **Symptom:** Calling `laravelrrule.Parse(ctx, ...)` or `laravelrrule.Rule()` panics.
- **Cause:** `laravelrrule.New()` was not added to `laravel.Options.Packages` when booting the application.
- **Fix:** Register `laravelrrule.New()` in `laravel.Options.Packages`, or pass `laravelrrule.Rule().WithLimits(rrule.DefaultLimits())` when validating outside a Laravel app context.
