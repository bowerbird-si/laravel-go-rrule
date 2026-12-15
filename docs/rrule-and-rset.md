# RRule and RSet

Construct RFC 5545 recurrence rules from strings or structs, stream occurrences lazily with Go iterators, query windows and offsets, and combine rules with `RSet`.

## Parsing and constructing an `RRule`

`rrule.Parse` parses single-line `RRULE` strings and multi-line `DTSTART` + `RRULE` blocks. `rrule.New` builds a rule from a typed `RuleParts` struct:

```go
start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
rule, err := rrule.New(rrule.RuleParts{
	Freq:     rrule.Monthly,
	DTStart:  &start,
	ByDay:    []rrule.NthWeekday{rrule.Nth(-1, rrule.Friday)},
	Count:    3,
})
```

Both `*rrule.RRule` and `*rrule.RSet` implement the `rrule.Recurrence` interface. Parsed `*rrule.RRule` values are immutable and safe to share across goroutines.

Use `rrule.ParseRFC` when an RFC block may contain either a single `RRULE` or a full set (`EXDATE`, `RDATE`, `EXRULE`, or multiple `RRULE` lines). Use `rrule.ParseRFCAsSet` to always receive an `*rrule.RSet`.

## Streaming and querying occurrences

`All()` returns a lazy `iter.Seq2[time.Time, error]` iterator so you can stop early on infinite rules without allocating a slice:

```go
for occ, err := range rule.All() {
	if err != nil {
		return err
	}
	fmt.Println(occ.Format(time.RFC3339))
}
```

Convenience query methods on `Recurrence`:

| Method | Behaviour |
| --- | --- |
| `Occurrences(limit)` | Returns up to `limit` dates (`0` = all finite dates; returns `ErrInfiniteRule` on infinite rules with `limit == 0`). |
| `OccurrencesBetween(begin, end, limit)` | Inclusive `[begin, end]` window; either bound may be `nil`. |
| `OccurrencesAfter(date, inclusive, limit)` | Occurrences after (or on/after) `date`. |
| `OccurrencesBefore(date, inclusive, limit)` | Occurrences before (or on/before) `date`; `limit` keeps the last `limit` matches before `date`. |
| `NthOccurrenceAfter(date, index)` | 1-based `index`-th occurrence strictly after `date`. |
| `NthOccurrenceBefore(date, index)` | 1-based `index`-th occurrence strictly before `date`. |
| `NthOccurrenceFrom(date, index)` | `0` checks `date` itself, positive searches forward, negative searches backward. |
| `At(offset)` / `HasOffset(offset)` | 0-based random access (`ErrInvalidOffset` if negative). |
| `Count()` | Total occurrences in a finite rule or set (`ErrInfiniteRule` if infinite). |
| `OccursAt(date)` | Tests membership in DTSTART's timezone after truncating sub-second precision. |

## Formatting RFC strings

`RFCString(true)` (also `String()`) emits `DTSTART` with `Z` or `TZID` and converts `UNTIL` to UTC. Fixed-offset zones such as `+06:00` are normalized to UTC so the emitted string stays RFC 5545 compliant. `RFCString(false)` emits local wall-clock timestamps without timezone identifiers.

## Combining rules with `RSet`

`RSet` merges any combination of inclusion rules (`RRULE`), inclusion dates (`RDATE`), exclusion rules (`EXRULE`), exclusion dates (`EXDATE`), and nested `*RSet` values into a single chronologically sorted, deduplicated stream:

```go
set, err := rrule.ParseSet(
	"DTSTART;TZID=America/New_York:20260901T090000\n" +
		"RRULE:FREQ=DAILY;COUNT=4\n" +
		"EXDATE;TZID=America/New_York:20260902T090000\n" +
		"RDATE;TZID=America/New_York:20260910T090000",
)
```

Mutate an existing set with `AddRRule`, `AddRRuleString`, `AddExRule`, `AddExRuleString`, `AddDate`, `RemoveDate`, `ClearDates`, `AddExDate`, `RemoveExDate`, and `ClearExDates`. `*RSet` synchronizes internal access with an `RWMutex`; attaching a nested `*RSet` via `AddRRule` or `AddExRule` captures an immutable point-in-time snapshot so subsequent edits to the child set do not mutate the parent or bypass `Limits.MaxNestingDepth`.

## Timezones and DST

`DTSTART`, `RDATE`, and `EXDATE` accept IANA timezone names (such as `America/Chicago`) and all 137 Windows timezone names mapped from CLDR (such as `W. Europe Standard Time` -> `Europe/Berlin`). Wall-clock times are preserved across DST transitions: spring-forward gap times advance forward across the gap consistently across parsing, expansion, and `OccursAt`, fall-back overlaps select the earlier (pre-transition) offset, and both `RRule` and `RSet` emit strictly chronological, deduplicated timestamps even when a gap shift collides with an adjacent hour.
