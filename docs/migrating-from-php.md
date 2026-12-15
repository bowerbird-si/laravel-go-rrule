# Migrating from PHP

Map `rlanvin/php-rrule` v3.0.0 classes, methods, and options to `laravel-go-rrule`, and review intentional differences in typing, caching, internationalization, and security bounds.

## Side-by-side example

PHP (`rlanvin/php-rrule`):

```php
$rrule = new \RRule\RRule([
    'FREQ' => 'WEEKLY',
    'INTERVAL' => 2,
    'BYDAY' => ['MO', 'FR'],
    'DTSTART' => '2026-01-05 09:00:00',
    'COUNT' => 4,
]);

$dates = $rrule->getOccurrences();
$text = $rrule->humanReadable(['locale' => 'en', 'include_start' => false]);
```

Go (`laravel-go-rrule`):

```go
start := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
rule, err := rrule.New(rrule.RuleParts{
	Freq:     rrule.Weekly,
	Interval: 2,
	ByDay:    []rrule.NthWeekday{rrule.EveryWeekday(rrule.Monday), rrule.EveryWeekday(rrule.Friday)},
	DTStart:  &start,
	Count:    4,
})
if err != nil {
	return err
}

dates, err := rule.Occurrences(0)
text, err := rule.HumanReadable(rrule.WithLocale("en"), rrule.WithIncludeStart(false))
```

## API mapping

| PHP (`rlanvin/php-rrule`) | Go (`laravel-go-rrule`) |
| --- | --- |
| `new RRule($string, $dtstart)` | `rrule.Parse(str, rrule.WithDTStart(dt))` |
| `new RRule($array)` | `rrule.New(rrule.RuleParts{...})` or `rrule.NewFromMap(map[string]any{...})` |
| `RRule::createFromRfcString($s, false)` | `rrule.ParseRFC(s)` |
| `RRule::createFromRfcString($s, true)` | `rrule.ParseRFCAsSet(s)` |
| `$r->getRule()` | `r.Rule()` |
| `$r->rfcString($includeTz)` / `(string)$r` | `r.RFCString(includeTz)` / `r.String()` |
| `$r->isFinite()` / `$r->isInfinite()` | `r.IsFinite()` / `r.IsInfinite()` |
| `foreach ($r as $dt)` | `for dt, err := range r.All()` |
| `$r->getOccurrences($limit)` | `r.Occurrences(limit)` (`0` = all) |
| `$r->getOccurrencesBetween($b, $e, $l)` | `r.OccurrencesBetween(b, e, l)` |
| `$r->getOccurrencesAfter($d, $inc, $l)` | `r.OccurrencesAfter(d, inc, l)` |
| `$r->getOccurrencesBefore($d, $inc, $l)` | `r.OccurrencesBefore(d, inc, l)` |
| `$r->getNthOccurrenceAfter($d, $i)` | `r.NthOccurrenceAfter(d, i)` |
| `$r->getNthOccurrenceBefore($d, $i)` | `r.NthOccurrenceBefore(d, i)` |
| `$r->getNthOccurrenceFrom($d, $i)` | `r.NthOccurrenceFrom(d, i)` |
| `$r[$offset]` / `isset($r[$offset])` | `r.At(offset)` / `r.HasOffset(offset)` |
| `count($r)` | `r.Count()` |
| `$r->occursAt($date)` | `r.OccursAt(date)` |
| `$r->humanReadable($opt)` | `r.HumanReadable(opts...)` |
| `new RSet($string, $dtstart)` | `rrule.ParseSet(s, rrule.WithDTStart(dt))` |
| `$set->addRRule($r)` / `addExRule($r)` | `set.AddRRule(r)` / `set.AddExRule(r)` |
| `$set->addDate($d)` / `removeDate($d)` / `clearDates()` | `set.AddDate(d)` / `set.RemoveDate(d)` / `set.ClearDates()` |
| `$set->addExDate($d)` / `removeExDate($d)` / `clearExDates()` | `set.AddExDate(d)` / `set.RemoveExDate(d)` / `set.ClearExDates()` |
| `RRule::parseDate($d)` | `rrule.ParseDate(s, loc)` / `rrule.NormalizeTime(t)` |
| `RfcParser::parseTimeZone($tz)` | `rrule.ParseTimeZone(tz)` |

## Differences from PHP

- **No `ext-intl` / ICU date formatter:** `HumanReadable` defaults to ISO-8601 date formatting (`"2006-01-02 15:04:05"` or `"15:04:05"` with `WithStartTimeOnly(true)`), matching PHP's `use_intl = false` mode. Pass `WithDateFormatter` for localized calendar dates.
- **In-memory custom locales instead of `custom_path`:** PHP accepts a filesystem directory path (`custom_path`) and executes `.php` files via `include`. Go accepts explicit in-memory `rrule.LocaleTable` values via `WithCustomLocale(tag, table)` so untrusted input cannot trigger file inclusion.
- **Stateless, concurrency-safe iteration instead of internal cache:** PHP mutates `$this->cache` and `$this->total` and exposes `clearCache()`. Go keeps `*RRule` immutable and streams occurrences lazily via `All()` without retaining an unbounded cache, so one `*RRule` can be shared across goroutines safely.
- **Explicit resource limits (`Limits`):** Parsing, rule/date counts, nesting depth, materialization, and total iteration steps (including inner `HOURLY`/`MINUTELY`/`SECONDLY` loops and `RSet` exclusion scans) are bounded by default and return `ErrLimitExceeded` instead of running indefinitely or exhausting memory.
- **Consistent `OccursAt` with `INTERVAL > 1` and `BYHOUR`:** Go computes calendar-day, hour, and minute differences without partial-day borrow, so `OccursAt` agrees with `Occurrences` even when an occurrence has an earlier time-of-day than `DTSTART`.
- **Errors instead of PHP notices or exceptions:** Unsupported features such as `RDATE;VALUE=PERIOD` or inline `RRULE:DTSTART=...` are handled cleanly without emitting process-wide notices, and invalid calls return typed sentinel errors (`errors.Is`).
- **Deprecated `parseRfcString()`:** Use `rrule.Parse` or `rrule.ParseRFC` instead of PHP's deprecated `RRule::parseRfcString()`.
