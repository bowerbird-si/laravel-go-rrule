// Ported from rlanvin/php-rrule v3.0.0 (93a083db12dcb6f58e4840392a22e158ce96f1ff)
// Source: https://github.com/rlanvin/php-rrule
// Licence: MIT (see NOTICE).

package rrule

import (
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Version is the current package version.
const Version = "0.1.0-dev"

// stepBudget tracks aggregate expansion and query work across a rule or set.
type stepBudget struct {
	used  int
	limit int
}

func (b *stepBudget) charge(n int) error {
	if n > b.limit-b.used {
		b.used = b.limit + 1
		return fmt.Errorf("%w: exceeded max iterations (%d)", ErrLimitExceeded, b.limit)
	}
	b.used += n
	return nil
}

// budgetedRecurrence is implemented by *RRule and *RSet so parent sets share a
// single operation budget across all nested children.
type budgetedRecurrence interface {
	allWithBudget(budget *stepBudget) iter.Seq2[time.Time, error]
	occursAtWithBudget(date time.Time, budget *stepBudget) (bool, error)
}

// timeRange represents a Cartesian product of sorted, deduplicated hours,
// minutes, and seconds without materializing it into a slice.
type timeRange struct {
	hours   []int
	minutes []int
	seconds []int
}

func (tr timeRange) len() int {
	return len(tr.hours) * len(tr.minutes) * len(tr.seconds)
}

func (tr timeRange) at(idx int) (h, m, s int) {
	ms := len(tr.minutes) * len(tr.seconds)
	hi := idx / ms
	rem := idx % ms
	mi := rem / len(tr.seconds)
	si := rem % len(tr.seconds)
	return tr.hours[hi], tr.minutes[mi], tr.seconds[si]
}

// RRule represents a validated, immutable RFC 5545 recurrence rule.
// An *RRule is safe for concurrent use by multiple goroutines.
//
// PHP equivalent: RRule\RRule.
type RRule struct {
	rule     RuleParts // original user-supplied parts (before BYxxx inference)
	limits   Limits
	dtstart  time.Time
	hasDT    bool // whether DTSTART was explicitly supplied
	freq     Frequency
	until    *time.Time
	count    int
	interval int
	wkst     Weekday

	bysecond      []int
	byminute      []int
	byhour        []int
	byweekday     []Weekday
	byweekdayNth  []NthWeekday
	bymonthday    []int
	bymonthdayNeg []int
	byyearday     []int
	byweekno      []int
	bymonth       []int
	bysetpos      []int
}

// New constructs and validates an immutable [*RRule] from structured [RuleParts].
//
// PHP equivalent: new RRule($parts).
func New(parts RuleParts, opts ...Option) (*RRule, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}
	if cfg.hasDTStartOpt {
		return nil, fmt.Errorf("%w: WithDTStart has no effect when constructing from RuleParts", ErrInvalidRule)
	}
	return newRRule(parts, cfg)
}

func newRRule(in RuleParts, cfg config) (*RRule, error) {
	// Validate caller-supplied slice lengths BEFORE cloning to prevent
	// oversized allocations on untrusted structured input.
	checkLen := func(name string, n int) error {
		if n > cfg.limits.MaxPartValues {
			return fmt.Errorf("%w: %s has %d values, max %d", ErrLimitExceeded, name, n, cfg.limits.MaxPartValues)
		}
		return nil
	}
	if err := checkLen("BYDAY", len(in.ByDay)); err != nil {
		return nil, err
	}
	if err := checkLen("BYMONTHDAY", len(in.ByMonthDay)); err != nil {
		return nil, err
	}
	if err := checkLen("BYYEARDAY", len(in.ByYearDay)); err != nil {
		return nil, err
	}
	if err := checkLen("BYWEEKNO", len(in.ByWeekNo)); err != nil {
		return nil, err
	}
	if err := checkLen("BYMONTH", len(in.ByMonth)); err != nil {
		return nil, err
	}
	if err := checkLen("BYSETPOS", len(in.BySetPos)); err != nil {
		return nil, err
	}
	if err := checkLen("BYHOUR", len(in.ByHour)); err != nil {
		return nil, err
	}
	if err := checkLen("BYMINUTE", len(in.ByMinute)); err != nil {
		return nil, err
	}
	if err := checkLen("BYSECOND", len(in.BySecond)); err != nil {
		return nil, err
	}

	orig := in.Clone()
	if orig.Interval == 0 {
		orig.Interval = 1
	}
	if orig.Wkst == 0 {
		orig.Wkst = Monday
	}

	if !orig.Wkst.Valid() {
		return nil, fmt.Errorf("%w: invalid WKST %d", ErrInvalidRule, orig.Wkst)
	}
	if !orig.Freq.Valid() {
		return nil, fmt.Errorf("%w: FREQ must be YEARLY..SECONDLY", ErrInvalidRule)
	}
	if orig.Interval < 1 {
		return nil, fmt.Errorf("%w: INTERVAL must be > 0", ErrInvalidRule)
	}
	if orig.Interval > cfg.limits.MaxInterval {
		return nil, fmt.Errorf("%w: INTERVAL %d exceeds max %d", ErrLimitExceeded, orig.Interval, cfg.limits.MaxInterval)
	}
	if orig.Count < 0 {
		return nil, fmt.Errorf("%w: COUNT must be > 0", ErrInvalidRule)
	}
	if orig.Until != nil && orig.Count > 0 {
		return nil, ErrConflictingBounds
	}

	r := &RRule{
		rule:     orig,
		limits:   cfg.limits,
		freq:     orig.Freq,
		interval: orig.Interval,
		wkst:     orig.Wkst,
		count:    orig.Count,
	}

	// DTSTART
	if orig.DTStart != nil {
		r.hasDT = true
		r.dtstart = NormalizeTime(*orig.DTStart)
		dtCopy := r.dtstart
		r.rule.DTStart = &dtCopy
	} else {
		now := cfg.now()
		if cfg.defaultLoc != nil && now.Location() == nil {
			now = now.In(cfg.defaultLoc)
		}
		r.dtstart = NormalizeTime(now)
	}
	if r.dtstart.Year() < cfg.limits.MinYear || r.dtstart.Year() > cfg.limits.MaxYear {
		return nil, fmt.Errorf("%w: DTSTART year %d outside [%d, %d]", ErrInvalidDate, r.dtstart.Year(), cfg.limits.MinYear, cfg.limits.MaxYear)
	}

	// UNTIL
	if orig.Until != nil {
		u := NormalizeTime(*orig.Until)
		if u.Year() < cfg.limits.MinYear || u.Year() > cfg.limits.MaxYear {
			return nil, fmt.Errorf("%w: UNTIL year %d outside [%d, %d]", ErrInvalidDate, u.Year(), cfg.limits.MinYear, cfg.limits.MaxYear)
		}
		r.until = &u
		uCopy := u
		r.rule.Until = &uCopy
	}

	// Infer BYxxx parts from DTSTART when not supplied (working copy only; r.rule preserves original).
	effByMonth := slices.Clone(orig.ByMonth)
	effByMonthDay := slices.Clone(orig.ByMonthDay)
	effByDay := slices.Clone(orig.ByDay)

	if len(orig.ByWeekNo) == 0 && len(orig.ByYearDay) == 0 && len(orig.ByMonthDay) == 0 && len(orig.ByDay) == 0 {
		switch r.freq {
		case Yearly:
			if len(effByMonth) == 0 {
				effByMonth = []int{int(r.dtstart.Month())}
			}
			effByMonthDay = []int{r.dtstart.Day()}
		case Monthly:
			effByMonthDay = []int{r.dtstart.Day()}
		case Weekly:
			effByDay = []NthWeekday{{Weekday: WeekdayFromTime(r.dtstart.Weekday())}}
		}
	}

	// BYDAY
	if len(effByDay) > 0 {
		for _, nw := range effByDay {
			if !nw.Weekday.Valid() || nw.N > 53 || nw.N < -53 {
				return nil, fmt.Errorf("%w: invalid BYDAY value %+v", ErrInvalidRule, nw)
			}
			if nw.N != 0 {
				r.byweekdayNth = append(r.byweekdayNth, nw)
			} else {
				r.byweekday = append(r.byweekday, nw.Weekday)
			}
		}
		r.byweekday = dedupPreserveOrder(r.byweekday)
		r.byweekdayNth = dedupPreserveOrder(r.byweekdayNth)
		if len(r.byweekdayNth) > 0 {
			if r.freq != Monthly && r.freq != Yearly {
				return nil, fmt.Errorf("%w: numeric BYDAY is only valid with MONTHLY or YEARLY frequency", ErrInvalidRule)
			}
			if r.freq == Yearly && len(orig.ByWeekNo) > 0 {
				return nil, fmt.Errorf("%w: numeric BYDAY cannot be combined with BYWEEKNO on YEARLY frequency", ErrInvalidRule)
			}
		}
	}

	// BYMONTHDAY
	if len(effByMonthDay) > 0 {
		if r.freq == Weekly {
			return nil, fmt.Errorf("%w: BYMONTHDAY must not be specified when FREQ is WEEKLY", ErrInvalidRule)
		}
		for _, d := range effByMonthDay {
			if d == 0 || d < -31 || d > 31 {
				return nil, fmt.Errorf("%w: invalid BYMONTHDAY value %d", ErrInvalidRule, d)
			}
			if d < 0 {
				r.bymonthdayNeg = append(r.bymonthdayNeg, d)
			} else {
				r.bymonthday = append(r.bymonthday, d)
			}
		}
		r.bymonthday = dedupPreserveOrder(r.bymonthday)
		r.bymonthdayNeg = dedupPreserveOrder(r.bymonthdayNeg)
	}

	// BYYEARDAY
	if len(orig.ByYearDay) > 0 {
		if r.freq == Daily || r.freq == Weekly || r.freq == Monthly {
			return nil, fmt.Errorf("%w: BYYEARDAY must not be specified with DAILY, WEEKLY, or MONTHLY frequency", ErrInvalidRule)
		}
		for _, yd := range orig.ByYearDay {
			if yd == 0 || yd < -366 || yd > 366 {
				return nil, fmt.Errorf("%w: invalid BYYEARDAY value %d", ErrInvalidRule, yd)
			}
			r.byyearday = append(r.byyearday, yd)
		}
		r.byyearday = dedupPreserveOrder(r.byyearday)
	}

	// BYWEEKNO
	if len(orig.ByWeekNo) > 0 {
		if r.freq != Yearly {
			return nil, fmt.Errorf("%w: BYWEEKNO is only valid with YEARLY frequency", ErrInvalidRule)
		}
		for _, wn := range orig.ByWeekNo {
			if wn == 0 || wn < -53 || wn > 53 {
				return nil, fmt.Errorf("%w: invalid BYWEEKNO value %d", ErrInvalidRule, wn)
			}
			r.byweekno = append(r.byweekno, wn)
		}
		r.byweekno = dedupPreserveOrder(r.byweekno)
	}

	// BYMONTH
	if len(effByMonth) > 0 {
		for _, m := range effByMonth {
			if m < 1 || m > 12 {
				return nil, fmt.Errorf("%w: invalid BYMONTH value %d", ErrInvalidRule, m)
			}
			r.bymonth = append(r.bymonth, m)
		}
		r.bymonth = dedupPreserveOrder(r.bymonth)
	}

	// BYSETPOS
	if len(orig.BySetPos) > 0 {
		hasOtherBy := len(orig.ByWeekNo) > 0 || len(orig.ByYearDay) > 0 ||
			len(orig.ByMonthDay) > 0 || len(orig.ByDay) > 0 ||
			len(orig.ByMonth) > 0 || len(orig.ByHour) > 0 ||
			len(orig.ByMinute) > 0 || len(orig.BySecond) > 0
		if !hasOtherBy && len(effByMonth) == 0 && len(effByMonthDay) == 0 && len(effByDay) == 0 {
			return nil, fmt.Errorf("%w: BYSETPOS must be used with another BYxxx rule part", ErrInvalidRule)
		}
		// Match PHP: BYSETPOS check uses post-inference parts for YEARLY/MONTHLY/WEEKLY
		// and requires an explicit BYxxx for DAILY/HOURLY/MINUTELY/SECONDLY.
		if !hasOtherBy && r.freq >= Daily {
			return nil, fmt.Errorf("%w: BYSETPOS must be used with another BYxxx rule part", ErrInvalidRule)
		}
		for _, pos := range orig.BySetPos {
			if pos == 0 || pos < -366 || pos > 366 {
				return nil, fmt.Errorf("%w: invalid BYSETPOS value %d", ErrInvalidRule, pos)
			}
			r.bysetpos = append(r.bysetpos, pos)
		}
		r.bysetpos = dedupPreserveOrder(r.bysetpos)
	}

	// BYHOUR
	if len(orig.ByHour) > 0 {
		for _, h := range orig.ByHour {
			if h < 0 || h > 23 {
				return nil, fmt.Errorf("%w: invalid BYHOUR value %d", ErrInvalidRule, h)
			}
			r.byhour = append(r.byhour, h)
		}
		slices.Sort(r.byhour)
		r.byhour = slices.Compact(r.byhour)
	} else if r.freq < Hourly {
		r.byhour = []int{r.dtstart.Hour()}
	}

	// BYMINUTE
	if len(orig.ByMinute) > 0 {
		for _, m := range orig.ByMinute {
			if m < 0 || m > 59 {
				return nil, fmt.Errorf("%w: invalid BYMINUTE value %d", ErrInvalidRule, m)
			}
			r.byminute = append(r.byminute, m)
		}
		slices.Sort(r.byminute)
		r.byminute = slices.Compact(r.byminute)
	} else if r.freq < Minutely {
		r.byminute = []int{r.dtstart.Minute()}
	}

	// BYSECOND
	if len(orig.BySecond) > 0 {
		for _, s := range orig.BySecond {
			if s < 0 || s > 60 {
				return nil, fmt.Errorf("%w: invalid BYSECOND value %d", ErrInvalidRule, s)
			}
			r.bysecond = append(r.bysecond, s)
		}
		slices.Sort(r.bysecond)
		r.bysecond = slices.Compact(r.bysecond)
	} else if r.freq < Secondly {
		r.bysecond = []int{r.dtstart.Second()}
	}

	return r, nil
}

func dedupPreserveOrder[T comparable](in []T) []T {
	if len(in) <= 1 {
		return in
	}
	seen := make(map[T]struct{}, len(in))
	out := in[:0]
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// Rule returns a defensive copy of the original [RuleParts] supplied when
// constructing r.
//
// PHP equivalent: RRule::getRule().
func (r *RRule) Rule() RuleParts {
	return r.rule.Clone()
}

// DTStart returns the effective start date-time of the recurrence rule.
func (r *RRule) DTStart() time.Time {
	return r.dtstart
}

// Until returns the UNTIL bound if present.
func (r *RRule) Until() (time.Time, bool) {
	if r.until == nil {
		return time.Time{}, false
	}
	return *r.until, true
}

// RuleCount returns the COUNT bound if present.
func (r *RRule) RuleCount() (int, bool) {
	if r.count <= 0 {
		return 0, false
	}
	return r.count, true
}

// IsFinite reports whether the rule has a COUNT or UNTIL end condition.
//
// PHP equivalent: RRule::isFinite().
func (r *RRule) IsFinite() bool {
	return r.count > 0 || r.until != nil
}

// IsInfinite reports whether the rule has neither COUNT nor UNTIL.
//
// PHP equivalent: RRule::isInfinite().
func (r *RRule) IsInfinite() bool {
	return !r.IsFinite()
}

// String formats r as an RFC 5545 string including timezone information.
//
// PHP equivalent: RRule::__toString() / RRule::rfcString(true).
func (r *RRule) String() string {
	return r.RFCString(true)
}

// RFCString formats r according to RFC 5545. When includeTimezone is true,
// DTSTART uses Z or TZID and UNTIL is normalized to UTC; when false, both
// DTSTART and UNTIL are emitted in DTSTART's local wall-clock time without a
// timezone designator.
//
// PHP equivalent: RRule::rfcString($include_timezone).
func (r *RRule) RFCString(includeTimezone bool) string {
	var b strings.Builder

	if r.hasDT {
		if !includeTimezone {
			fmt.Fprintf(&b, "DTSTART:%s\nRRULE:", r.dtstart.Format("20060102T150405"))
		} else {
			dt := r.dtstart
			tzName := timezoneName(dt.Location())
			if tzName == "" || strings.ContainsRune(tzName, ':') || strings.HasPrefix(tzName, "+") || strings.HasPrefix(tzName, "-") {
				dt = dt.UTC()
				tzName = "UTC"
			}
			if tzName == "UTC" || tzName == "GMT" || tzName == "Z" {
				fmt.Fprintf(&b, "DTSTART:%s\nRRULE:", dt.UTC().Format("20060102T150405Z"))
			} else {
				fmt.Fprintf(&b, "DTSTART;TZID=%s:%s\nRRULE:", tzName, dt.Format("20060102T150405"))
			}
		}
	}

	parts := make([]string, 0, 14)
	parts = append(parts, "FREQ="+r.rule.Freq.String())

	if r.until != nil {
		if !includeTimezone {
			u := r.until.In(r.dtstart.Location())
			parts = append(parts, "UNTIL="+u.Format("20060102T150405"))
		} else {
			parts = append(parts, "UNTIL="+r.until.UTC().Format("20060102T150405Z"))
		}
	}
	if r.rule.Count > 0 {
		parts = append(parts, "COUNT="+strconv.Itoa(r.rule.Count))
	}
	if r.rule.Interval != 1 {
		parts = append(parts, "INTERVAL="+strconv.Itoa(r.rule.Interval))
	}
	if len(r.rule.BySecond) > 0 {
		parts = append(parts, "BYSECOND="+joinInts(r.rule.BySecond))
	}
	if len(r.rule.ByMinute) > 0 {
		parts = append(parts, "BYMINUTE="+joinInts(r.rule.ByMinute))
	}
	if len(r.rule.ByHour) > 0 {
		parts = append(parts, "BYHOUR="+joinInts(r.rule.ByHour))
	}
	if len(r.rule.ByDay) > 0 {
		days := make([]string, len(r.rule.ByDay))
		for i, d := range r.rule.ByDay {
			days[i] = d.String()
		}
		parts = append(parts, "BYDAY="+strings.Join(days, ","))
	}
	if len(r.rule.ByMonthDay) > 0 {
		parts = append(parts, "BYMONTHDAY="+joinInts(r.rule.ByMonthDay))
	}
	if len(r.rule.ByYearDay) > 0 {
		parts = append(parts, "BYYEARDAY="+joinInts(r.rule.ByYearDay))
	}
	if len(r.rule.ByWeekNo) > 0 {
		parts = append(parts, "BYWEEKNO="+joinInts(r.rule.ByWeekNo))
	}
	if len(r.rule.ByMonth) > 0 {
		parts = append(parts, "BYMONTH="+joinInts(r.rule.ByMonth))
	}
	if len(r.rule.BySetPos) > 0 {
		parts = append(parts, "BYSETPOS="+joinInts(r.rule.BySetPos))
	}
	if r.rule.Wkst != Monday {
		parts = append(parts, "WKST="+r.rule.Wkst.String())
	}

	b.WriteString(strings.Join(parts, ";"))
	return b.String()
}

func joinInts(nums []int) string {
	s := make([]string, len(nums))
	for i, n := range nums {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ",")
}

// Occurrences returns up to limit occurrences (or all occurrences of a finite
// rule when limit is 0). Calling Occurrences(0) on an infinite rule returns
// [ErrInfiniteRule]; passing limit < 0 returns [ErrInvalidLimit].
//
// PHP equivalent: RRule::getOccurrences($limit).
func (r *RRule) Occurrences(limit int) ([]time.Time, error) {
	return collectOccurrences(r, limit, r.limits.MaxOccurrences)
}

// OccurrencesBetween returns occurrences within [begin, end] (inclusive). Either
// begin or end may be nil; passing nil end and limit 0 on an infinite rule
// returns [ErrInfiniteRule].
//
// PHP equivalent: RRule::getOccurrencesBetween($begin, $end, $limit).
func (r *RRule) OccurrencesBetween(begin, end *time.Time, limit int) ([]time.Time, error) {
	return collectOccurrencesBetween(r, begin, end, limit, r.limits.MaxOccurrences)
}

// OccurrencesAfter returns occurrences after date (or on/after date when
// inclusive is true), bounded by limit (0 means all).
//
// PHP equivalent: RRule::getOccurrencesAfter($date, $inclusive, $limit).
func (r *RRule) OccurrencesAfter(date time.Time, inclusive bool, limit int) ([]time.Time, error) {
	return collectOccurrencesAfter(r, date, inclusive, limit, r.limits.MaxOccurrences)
}

// OccurrencesBefore returns occurrences before date (or on/before date when
// inclusive is true). When limit > 0, the last limit occurrences before date
// are returned.
//
// PHP equivalent: RRule::getOccurrencesBefore($date, $inclusive, $limit).
func (r *RRule) OccurrencesBefore(date time.Time, inclusive bool, limit int) ([]time.Time, error) {
	return collectOccurrencesBefore(r, date, inclusive, limit, r.limits.MaxOccurrences)
}

// NthOccurrenceAfter returns the 1-based Nth occurrence strictly after date.
//
// PHP equivalent: RRule::getNthOccurrenceAfter($date, $index).
func (r *RRule) NthOccurrenceAfter(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceAfter(r, date, index)
}

// NthOccurrenceBefore returns the 1-based Nth occurrence strictly before date
// (counting backwards from date).
//
// PHP equivalent: RRule::getNthOccurrenceBefore($date, $index).
func (r *RRule) NthOccurrenceBefore(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceBefore(r, date, index)
}

// NthOccurrenceFrom returns the Nth occurrence relative to date: index 0 checks
// whether date itself occurs, index > 0 searches forward, and index < 0 searches
// backward.
//
// PHP equivalent: RRule::getNthOccurrenceFrom($date, $index).
func (r *RRule) NthOccurrenceFrom(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceFrom(r, date, index)
}

// At returns the 0-based occurrence at offset.
//
// PHP equivalent: RRule::offsetGet($offset) / $rrule[$offset].
func (r *RRule) At(offset int) (time.Time, bool, error) {
	return findAt(r, offset, r.limits.MaxOccurrences)
}

// HasOffset reports whether a 0-based occurrence exists at offset.
//
// PHP equivalent: RRule::offsetExists($offset) / isset($rrule[$offset]).
func (r *RRule) HasOffset(offset int) (bool, error) {
	return checkHasOffset(r, offset)
}

// Count returns the total number of occurrences in a finite rule. Calling Count
// on an infinite rule returns [ErrInfiniteRule].
//
// PHP equivalent: RRule::count().
func (r *RRule) Count() (int, error) {
	return countRecurrence(r, r.limits.MaxOccurrences)
}

// OccursAt reports whether date is an occurrence of r. Sub-second precision is
// truncated without altering the instant, and date is compared in DTSTART's
// timezone.
//
// PHP equivalent: RRule::occursAt($date).
func (r *RRule) OccursAt(date time.Time) (bool, error) {
	budget := &stepBudget{limit: r.limits.MaxIterations}
	return r.occursAtWithBudget(date, budget)
}

func (r *RRule) occursAtWithBudget(date time.Time, budget *stepBudget) (bool, error) {
	if err := budget.charge(1); err != nil {
		return false, err
	}

	d := NormalizeTime(date).In(r.dtstart.Location())

	if d.Year() < r.limits.MinYear || d.Year() > r.limits.MaxYear {
		return false, fmt.Errorf("%w: date year %d outside [%d, %d]", ErrLimitExceeded, d.Year(), r.limits.MinYear, r.limits.MaxYear)
	}
	if d.Before(r.dtstart) {
		return false, nil
	}
	if r.until != nil && d.After(*r.until) {
		return false, nil
	}

	if !r.matchesAnalytical(d) {
		return false, nil
	}

	// If neither COUNT nor BYSETPOS is set, the analytical check above is exact.
	if r.count == 0 && len(r.bysetpos) == 0 {
		return true, nil
	}

	// Fallback: iterate up to d under the shared step budget.
	for occ, err := range r.allWithBudget(budget) {
		if err != nil {
			return false, err
		}
		if occ.Equal(d) {
			return true, nil
		}
		if occ.After(d) {
			break
		}
	}
	return false, nil
}

func (r *RRule) matchesAnalytical(d time.Time) bool {
	loc := r.dtstart.Location()
	checkCand := func(y, m, day, hh, mm, ss int) bool {
		if y < 1 || y > 9999 {
			return false
		}
		t, _ := localWallTime(y, time.Month(m), day, hh, mm, ss, loc)
		if !t.Equal(d) {
			return false
		}
		return r.matchesWallClock(y, m, day, hh, mm, ss)
	}

	// 1. Direct wall-clock match (also verifies DST fall-back offset agreement).
	if checkCand(d.Year(), int(d.Month()), d.Day(), d.Hour(), d.Minute(), d.Second()) {
		return true
	}

	// 2. Spring-forward DST gap or dateline jump candidate: probe both a short
	// DST lookback (3h) and a full-day lookback (25h, e.g. Pacific/Apia 2011).
	var gapSecs []int
	if loc != time.UTC {
		_, offNow := d.Zone()
		for _, lookback := range [...]time.Duration{3 * time.Hour, 25 * time.Hour} {
			_, offBefore := d.Add(-lookback).Zone()
			if offNow > offBefore {
				g := offNow - offBefore
				if !slices.Contains(gapSecs, g) {
					gapSecs = append(gapSecs, g)
					pre := time.Date(d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), d.Second(), 0, time.UTC).Add(-time.Duration(g) * time.Second)
					if checkCand(pre.Year(), int(pre.Month()), pre.Day(), pre.Hour(), pre.Minute(), pre.Second()) {
						return true
					}
				}
			}
		}
	}

	// 3. Leap second BYSECOND=60 candidate (normalizes to next minute :00).
	if d.Second() == 0 && slices.Contains(r.bysecond, 60) {
		prev := time.Date(d.Year(), d.Month(), d.Day(), d.Hour(), d.Minute(), 0, 0, time.UTC).Add(-time.Minute)
		if checkCand(prev.Year(), int(prev.Month()), prev.Day(), prev.Hour(), prev.Minute(), 60) {
			return true
		}
		for _, g := range gapSecs {
			preLeap := prev.Add(-time.Duration(g) * time.Second)
			if checkCand(preLeap.Year(), int(preLeap.Month()), preLeap.Day(), preLeap.Hour(), preLeap.Minute(), 60) {
				return true
			}
		}
	}

	return false
}

func (r *RRule) matchesWallClock(year, month, day, hour, minute, second int) bool {
	if r.freq == Secondly && second == 60 {
		return false
	}
	if len(r.byhour) > 0 && !slices.Contains(r.byhour, hour) {
		return false
	}
	if len(r.byminute) > 0 && !slices.Contains(r.byminute, minute) {
		return false
	}
	if len(r.bysecond) > 0 && !slices.Contains(r.bysecond, second) {
		return false
	}
	if len(r.bymonth) > 0 && !slices.Contains(r.bymonth, month) {
		return false
	}

	masks := buildYearMasks(year)
	yearday := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).YearDay() - 1
	weekday := masks.yeardayToWeekday[yearday]
	monthLen := masks.lastDayOfMonth[month] - masks.lastDayOfMonth[month-1]

	if len(r.bymonthday) > 0 || len(r.bymonthdayNeg) > 0 {
		negDay := -(monthLen - day + 1)
		if !slices.Contains(r.bymonthday, day) && !slices.Contains(r.bymonthdayNeg, negDay) {
			return false
		}
	}

	if len(r.byyearday) > 0 {
		negYD := -(masks.yearLen - yearday)
		if !slices.Contains(r.byyearday, yearday+1) && !slices.Contains(r.byyearday, negYD) {
			return false
		}
	}

	if len(r.byweekday) > 0 || len(r.byweekdayNth) > 0 {
		nthMask := r.buildNthWeekdayMask(month, &masks)
		if !slices.Contains(r.byweekday, weekday) && !nthMask[yearday] {
			return false
		}
	}

	if len(r.byweekno) > 0 {
		weekMask := r.buildWeeknoMask(year, &masks)
		if !weekMask[yearday] {
			return false
		}
	}

	// Frequency and interval check against DTSTART's initial period.
	startYear := r.dtstart.Year()
	startMonth := int(r.dtstart.Month())

	switch r.freq {
	case Yearly:
		diff := year - startYear
		if diff < 0 || diff%r.interval != 0 {
			return false
		}
	case Monthly:
		diff := (12 - startMonth) + 12*(year-startYear-1) + month
		if diff < 0 || diff%r.interval != 0 {
			return false
		}
	case Weekly:
		days := signedCalendarDaysBetween(r.dtstart, year, month, day)
		startWD := int(WeekdayFromTime(r.dtstart.Weekday()))
		shiftedDays := days + int64(pymod(startWD-int(r.wkst), 7))
		if shiftedDays < 0 {
			return false
		}
		weeks := shiftedDays / 7
		if weeks%int64(r.interval) != 0 {
			return false
		}
	case Daily:
		days := signedCalendarDaysBetween(r.dtstart, year, month, day)
		if days < 0 || days%int64(r.interval) != 0 {
			return false
		}
	case Hourly:
		hours := signedWallClockHoursBetween(r.dtstart, year, month, day, hour)
		if hours < 0 || hours%int64(r.interval) != 0 {
			return false
		}
	case Minutely:
		mins := signedWallClockMinutesBetween(r.dtstart, year, month, day, hour, minute)
		if mins < 0 || mins%int64(r.interval) != 0 {
			return false
		}
	case Secondly:
		secs := signedWallClockSecondsBetween(r.dtstart, year, month, day, hour, minute, second)
		if secs < 0 || secs%int64(r.interval) != 0 {
			return false
		}
	}

	return true
}

func signedCalendarDaysBetween(a time.Time, year, month, day int) int64 {
	aDay := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bDay := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	return (bDay.Unix() - aDay.Unix()) / 86400
}

func signedWallClockHoursBetween(a time.Time, year, month, day, hour int) int64 {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), a.Hour(), 0, 0, 0, time.UTC)
	bUTC := time.Date(year, time.Month(month), day, hour, 0, 0, 0, time.UTC)
	return (bUTC.Unix() - aUTC.Unix()) / 3600
}

func signedWallClockMinutesBetween(a time.Time, year, month, day, hour, minute int) int64 {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), a.Hour(), a.Minute(), 0, 0, time.UTC)
	bUTC := time.Date(year, time.Month(month), day, hour, minute, 0, 0, time.UTC)
	return (bUTC.Unix() - aUTC.Unix()) / 60
}

func signedWallClockSecondsBetween(a time.Time, year, month, day, hour, minute, second int) int64 {
	aUTC := time.Date(a.Year(), a.Month(), a.Day(), a.Hour(), a.Minute(), a.Second(), 0, time.UTC)
	bUTC := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	return bUTC.Unix() - aUTC.Unix()
}

// localDateTime builds a wall-clock time in loc for (year, yearday, hour,
// minute, second), returning the forward shift duration if shifted by a DST gap
// or leap second.
func localDateTime(year, yearday, hour, minute, second int, loc *time.Location) (time.Time, time.Duration) {
	return localWallTime(year, time.January, 1+yearday, hour, minute, second, loc)
}

// All returns a lazy Go iterator yielding each occurrence in strictly
// chronological, deduplicated order. If an iteration step budget or year bound
// in [Limits] is exceeded, the iterator yields a zero [time.Time] and
// [ErrLimitExceeded] and stops.
//
// PHP equivalent: RRule::getIterator() / foreach ($rrule as $occurrence).
func (r *RRule) All() iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		budget := &stepBudget{limit: r.limits.MaxIterations}
		r.allWithBudget(budget)(yield)
	}
}

func (r *RRule) allWithBudget(budget *stepBudget) iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		loc := r.dtstart.Location()
		dtstart := r.dtstart

		var year, month, day, hour, minute, second int
		if r.freq == Weekly {
			wd := int(WeekdayFromTime(dtstart.Weekday()))
			shift := pymod(wd-int(r.wkst), 7)
			aligned := time.Date(dtstart.Year(), dtstart.Month(), dtstart.Day()-shift, dtstart.Hour(), dtstart.Minute(), dtstart.Second(), 0, loc)
			year, month, day = aligned.Year(), int(aligned.Month()), aligned.Day()
			hour, minute, second = aligned.Hour(), aligned.Minute(), aligned.Second()
		} else {
			year, month, day = dtstart.Year(), int(dtstart.Month()), dtstart.Day()
			hour, minute, second = dtstart.Hour(), dtstart.Minute(), dtstart.Second()
		}

		var tr timeRange
		if r.freq < Hourly {
			tr = timeRange{hours: r.byhour, minutes: r.byminute, seconds: r.bysecond}
		} else {
			skipFirst := (r.freq >= Hourly && len(r.byhour) > 0 && !slices.Contains(r.byhour, hour)) ||
				(r.freq >= Minutely && len(r.byminute) > 0 && !slices.Contains(r.byminute, minute)) ||
				(r.freq >= Secondly && len(r.bysecond) > 0 && !slices.Contains(r.bysecond, second))
			if !skipFirst {
				tr = r.getTimeRange(hour, minute, second)
			}
		}

		maxEmptyCycles := maxCyclesForFreq(r.freq)
		total := 0
		hasLast := false
		var lastEmitted time.Time
		var pending []time.Time
		var flushWatermark time.Time

		emitFinal := func(occ time.Time) bool {
			if occ.Before(dtstart) {
				return false
			}
			if r.until != nil && occ.After(*r.until) {
				return true
			}
			if occ.Year() < r.limits.MinYear || occ.Year() > r.limits.MaxYear {
				yield(time.Time{}, fmt.Errorf("%w: occurrence year %d outside [%d, %d]", ErrLimitExceeded, occ.Year(), r.limits.MinYear, r.limits.MaxYear))
				return true
			}
			if hasLast && !occ.After(lastEmitted) {
				return false
			}
			if r.count > 0 && total >= r.count {
				return true
			}
			total++
			hasLast = true
			lastEmitted = occ
			if !yield(occ, nil) {
				return true
			}
			return r.count > 0 && total >= r.count
		}

		drainPending := func() bool {
			for len(pending) > 0 {
				occ := pending[0]
				pending = pending[1:]
				if emitFinal(occ) {
					return true
				}
			}
			return false
		}

		drainPendingBefore := func(cutoff time.Time) bool {
			for len(pending) > 0 && pending[0].Before(cutoff) {
				occ := pending[0]
				pending = pending[1:]
				if emitFinal(occ) {
					return true
				}
			}
			return false
		}

		insertPending := func(occ time.Time) bool {
			idx, found := slices.BinarySearchFunc(pending, occ, time.Time.Compare)
			if found {
				return false
			}
			if len(pending) >= r.limits.MaxOccurrences {
				yield(time.Time{}, fmt.Errorf("%w: reorder buffer exceeded max occurrences (%d)", ErrLimitExceeded, r.limits.MaxOccurrences))
				return true
			}
			pending = slices.Insert(pending, idx, occ)
			return false
		}

		var masks yearMasks
		var weekMask map[int]bool
		var nthMask map[int]bool
		masksYear := -1
		masksMonth := -1

		for emptyCycles := 0; emptyCycles < maxEmptyCycles; emptyCycles++ {
			if err := budget.charge(1); err != nil {
				yield(time.Time{}, err)
				return
			}
			minLoopYear := r.limits.MinYear
			if r.freq == Weekly && minLoopYear > 0 {
				minLoopYear--
			}
			if year < minLoopYear || year > r.limits.MaxYear {
				if drainPending() {
					return
				}
				if r.until != nil && year > r.until.Year() {
					return
				}
				yield(time.Time{}, fmt.Errorf("%w: expansion year %d outside [%d, %d]", ErrLimitExceeded, year, r.limits.MinYear, r.limits.MaxYear))
				return
			}

			if masksYear != year || masksMonth != month {
				if masksYear != year {
					masks = buildYearMasks(year)
					if len(r.byweekno) > 0 {
						weekMask = r.buildWeeknoMask(year, &masks)
					} else {
						weekMask = nil
					}
					masksYear = year
				}
				if len(r.byweekdayNth) > 0 {
					nthMask = r.buildNthWeekdayMask(month, &masks)
				} else {
					nthMask = nil
				}
				masksMonth = month
			}

			dayset := r.getDaySet(year, month, day, &masks)

			// Filter dayset against BYxxx day rules.
			filtered := dayset[:0]
			for _, yd := range dayset {
				if yd < 0 || yd >= len(masks.yeardayToMonth) {
					continue
				}
				if len(r.bymonth) > 0 && !slices.Contains(r.bymonth, masks.yeardayToMonth[yd]) {
					continue
				}
				if len(r.byweekno) > 0 && !weekMask[yd] {
					continue
				}
				if len(r.byyearday) > 0 {
					if !slices.Contains(r.byyearday, yd+1) && !slices.Contains(r.byyearday, -masks.yearLen+yd) {
						continue
					}
				}
				if (len(r.bymonthday) > 0 || len(r.bymonthdayNeg) > 0) &&
					!slices.Contains(r.bymonthday, masks.yeardayToMonthDay[yd]) &&
					!slices.Contains(r.bymonthdayNeg, masks.yeardayToNegMonthDay[yd]) {
					continue
				}
				if (len(r.byweekday) > 0 || len(r.byweekdayNth) > 0) &&
					!slices.Contains(r.byweekday, masks.yeardayToWeekday[yd]) &&
					!nthMask[yd] {
					continue
				}
				filtered = append(filtered, yd)
			}
			dayset = filtered

			// Step 2: generate dates and yield.
			handleCandidate := func(occ time.Time, shift time.Duration) (stop bool) {
				if shift > 0 {
					// Drain any previously buffered items that lie strictly
					// before this candidate's unshifted time window.
					if len(pending) > 0 {
						window := shift
						if loc != time.UTC && window < 3*time.Hour {
							window = 3 * time.Hour
						}
						if drainPendingBefore(occ.Add(-window)) {
							return true
						}
					}
					if occ.After(flushWatermark) {
						flushWatermark = occ
					}
					if r.until == nil || !occ.After(*r.until) {
						if insertPending(occ) {
							return true
						}
						if !occ.Before(dtstart) {
							emptyCycles = 0
						}
					}
					return false
				}
				if len(pending) > 0 {
					if !occ.After(flushWatermark) {
						if r.until == nil || !occ.After(*r.until) {
							if insertPending(occ) {
								return true
							}
							if !occ.Before(dtstart) {
								emptyCycles = 0
							}
						}
						return false
					}
					if drainPending() {
						return true
					}
				}
				if r.until != nil && occ.After(*r.until) {
					return true
				}
				if !occ.Before(dtstart) {
					emptyCycles = 0
				}
				return emitFinal(occ)
			}

			nTimes := tr.len()
			if len(r.bysetpos) > 0 && nTimes > 0 {
				totalSet := nTimes * len(dayset)
				type posKey struct {
					yd int
					h  int
					m  int
					s  int
				}
				type shiftedCand struct {
					occ   time.Time
					shift time.Duration
				}
				seen := make(map[posKey]struct{}, len(r.bysetpos))
				candidates := make([]shiftedCand, 0, len(r.bysetpos))

				for _, rawPos := range r.bysetpos {
					if err := budget.charge(1); err != nil {
						yield(time.Time{}, err)
						return
					}
					var pos int
					if rawPos < 0 {
						pos = totalSet + rawPos
					} else {
						pos = rawPos - 1
					}
					if pos < 0 || pos >= totalSet {
						continue
					}
					div := pos / nTimes
					mod := pos % nTimes
					yd := dayset[div]
					h, m, s := tr.at(mod)
					key := posKey{yd: yd, h: h, m: m, s: s}
					if _, dup := seen[key]; dup {
						continue
					}
					seen[key] = struct{}{}
					occ, shift := localDateTime(year, yd, h, m, s, loc)
					candidates = append(candidates, shiftedCand{occ: occ, shift: shift})
				}
				slices.SortFunc(candidates, func(a, b shiftedCand) int {
					return a.occ.Compare(b.occ)
				})

				for _, cand := range candidates {
					if handleCandidate(cand.occ, cand.shift) {
						return
					}
				}
			} else if nTimes > 0 {
				for _, yd := range dayset {
					for _, h := range tr.hours {
						for _, m := range tr.minutes {
							for _, s := range tr.seconds {
								if err := budget.charge(1); err != nil {
									yield(time.Time{}, err)
									return
								}
								occ, shift := localDateTime(year, yd, h, m, s, loc)
								if handleCandidate(occ, shift) {
									return
								}
							}
						}
					}
				}
			}

			// If COUNT is already reached, stop immediately without advancing further.
			if r.count > 0 && total >= r.count {
				return
			}

			// Step 3: advance to the next interval.
			daysIncrement := 0
			switch r.freq {
			case Yearly:
				year += r.interval
			case Monthly:
				month += r.interval
				if month > 12 {
					div := month / 12
					mod := month % 12
					month = mod
					year += div
					if month == 0 {
						month = 12
						year--
					}
				}
			case Weekly:
				daysIncrement = r.interval * 7
			case Daily:
				daysIncrement = r.interval
			case Hourly:
				if len(dayset) == 0 {
					hour += ((23 - hour) / r.interval) * r.interval
				}
				found := false
				for j := 0; j < maxCyclesHourly; j++ {
					if err := budget.charge(1); err != nil {
						yield(time.Time{}, err)
						return
					}
					hour += r.interval
					if div := hour / 24; div > 0 {
						hour %= 24
						daysIncrement += div
					}
					if len(r.byhour) == 0 || slices.Contains(r.byhour, hour) {
						found = true
						break
					}
				}
				if !found {
					drainPending()
					return
				}
				tr = r.getTimeRange(hour, minute, second)
			case Minutely:
				if len(dayset) == 0 {
					minute += ((1439 - (hour*60 + minute)) / r.interval) * r.interval
				}
				found := false
				for j := 0; j < maxCyclesMinutely; j++ {
					if err := budget.charge(1); err != nil {
						yield(time.Time{}, err)
						return
					}
					minute += r.interval
					if div := minute / 60; div > 0 {
						minute %= 60
						hour += div
						if hdiv := hour / 24; hdiv > 0 {
							hour %= 24
							daysIncrement += hdiv
						}
					}
					if (len(r.byhour) == 0 || slices.Contains(r.byhour, hour)) &&
						(len(r.byminute) == 0 || slices.Contains(r.byminute, minute)) {
						found = true
						break
					}
				}
				if !found {
					drainPending()
					return
				}
				tr = r.getTimeRange(hour, minute, second)
			case Secondly:
				if len(dayset) == 0 {
					second += ((86399 - (hour*3600 + minute*60 + second)) / r.interval) * r.interval
				}
				found := false
				for j := 0; j < maxCyclesSecondly; j++ {
					if err := budget.charge(1); err != nil {
						yield(time.Time{}, err)
						return
					}
					second += r.interval
					if div := second / 60; div > 0 {
						second %= 60
						minute += div
						if mdiv := minute / 60; mdiv > 0 {
							minute %= 60
							hour += mdiv
							if hdiv := hour / 24; hdiv > 0 {
								hour %= 24
								daysIncrement += hdiv
							}
						}
					}
					if (len(r.byhour) == 0 || slices.Contains(r.byhour, hour)) &&
						(len(r.byminute) == 0 || slices.Contains(r.byminute, minute)) &&
						(len(r.bysecond) == 0 || slices.Contains(r.bysecond, second)) {
						found = true
						break
					}
				}
				if !found {
					drainPending()
					return
				}
				tr = r.getTimeRange(hour, minute, second)
			}

			if daysIncrement > 0 {
				next := time.Date(year, time.Month(month), day+daysIncrement, 0, 0, 0, 0, time.UTC)
				year, month, day = next.Year(), int(next.Month()), next.Day()
			}
		}

		drainPending()
	}
}

func (r *RRule) getTimeRange(hour, minute, second int) timeRange {
	switch r.freq {
	case Hourly:
		return timeRange{hours: []int{hour}, minutes: r.byminute, seconds: r.bysecond}
	case Minutely:
		return timeRange{hours: []int{hour}, minutes: []int{minute}, seconds: r.bysecond}
	case Secondly:
		return timeRange{hours: []int{hour}, minutes: []int{minute}, seconds: []int{second}}
	default:
		return timeRange{}
	}
}

func (r *RRule) getDaySet(year, month, day int, masks *yearMasks) []int {
	switch r.freq {
	case Yearly:
		out := make([]int, masks.yearLen)
		for i := range out {
			out[i] = i
		}
		return out
	case Monthly:
		start := masks.lastDayOfMonth[month-1]
		stop := masks.lastDayOfMonth[month]
		out := make([]int, stop-start)
		for i := range out {
			out[i] = start + i
		}
		return out
	case Weekly:
		i := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).YearDay() - 1
		out := make([]int, 0, 7)
		for j := 0; j < 7; j++ {
			out = append(out, i)
			i++
			if i < len(masks.yeardayToWeekday) && masks.yeardayToWeekday[i] == r.wkst {
				break
			}
		}
		return out
	default:
		i := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC).YearDay() - 1
		return []int{i}
	}
}

func (r *RRule) buildNthWeekdayMask(month int, masks *yearMasks) map[int]bool {
	res := make(map[int]bool)
	if len(r.byweekdayNth) == 0 {
		return res
	}

	type dayRange struct{ first, last int }
	var ranges []dayRange
	switch r.freq {
	case Yearly:
		if len(r.bymonth) > 0 {
			for _, bm := range r.bymonth {
				ranges = append(ranges, dayRange{
					first: masks.lastDayOfMonth[bm-1],
					last:  masks.lastDayOfMonth[bm] - 1,
				})
			}
		} else {
			ranges = []dayRange{{first: 0, last: masks.yearLen - 1}}
		}
	case Monthly:
		ranges = []dayRange{{
			first: masks.lastDayOfMonth[month-1],
			last:  masks.lastDayOfMonth[month] - 1,
		}}
	}

	for _, rng := range ranges {
		for _, nw := range r.byweekdayNth {
			var idx int
			if nw.N < 0 {
				idx = rng.last + (nw.N+1)*7
				if idx < rng.first || idx >= len(masks.yeardayToWeekday) {
					continue
				}
				idx -= pymod(int(masks.yeardayToWeekday[idx])-int(nw.Weekday), 7)
			} else {
				idx = rng.first + (nw.N-1)*7
				if idx > rng.last || idx < 0 || idx >= len(masks.yeardayToWeekday) {
					continue
				}
				idx += (7 - int(masks.yeardayToWeekday[idx]) + int(nw.Weekday)) % 7
			}
			if idx >= rng.first && idx <= rng.last {
				res[idx] = true
			}
		}
	}
	return res
}

func (r *RRule) buildWeeknoMask(year int, masks *yearMasks) map[int]bool {
	res := make(map[int]bool)
	wd1 := int(masks.weekdayOfJan1)
	wkst := int(r.wkst)

	firstWkst := (7 - wd1 + wkst) % 7
	var firstWkstOffset, nbDays int
	if firstWkst >= 4 {
		firstWkstOffset = 0
		nbDays = masks.yearLen + wd1 - wkst
	} else {
		firstWkstOffset = firstWkst
		nbDays = masks.yearLen - firstWkst
	}
	nbWeeks := (nbDays / 7) + ((nbDays % 7) / 4)

	for _, n := range r.byweekno {
		if n < 0 {
			n = n + nbWeeks + 1
		}
		if n <= 0 || n > nbWeeks {
			continue
		}
		var i int
		if n > 1 {
			i = firstWkstOffset + (n-1)*7
			if firstWkstOffset != firstWkst {
				i -= 7 - firstWkst
			}
		} else {
			i = firstWkstOffset
		}

		for j := 0; j < 7; j++ {
			if i >= 0 && i < len(masks.yeardayToWeekday) {
				res[i] = true
			}
			i++
			if i >= 0 && i < len(masks.yeardayToWeekday) && masks.yeardayToWeekday[i] == r.wkst {
				break
			}
		}
	}

	// Week 1 of next year may start in December of this year.
	if slices.Contains(r.byweekno, 1) {
		i := firstWkstOffset + nbWeeks*7
		if firstWkstOffset != firstWkst {
			i -= 7 - firstWkst
		}
		if i < masks.yearLen {
			for j := 0; j < 7; j++ {
				if i >= 0 && i < len(masks.yeardayToWeekday) {
					res[i] = true
				}
				i++
				if i >= 0 && i < len(masks.yeardayToWeekday) && masks.yeardayToWeekday[i] == r.wkst {
					break
				}
			}
		}
	}

	// Last week of previous year may spill into January of this year.
	if firstWkstOffset > 0 {
		var nbWeeksLastYear int
		if !slices.Contains(r.byweekno, -1) {
			wdPrev := int(WeekdayFromTime(time.Date(year-1, time.January, 1, 0, 0, 0, 0, time.UTC).Weekday()))
			firstWkstPrev := (7 - wdPrev + wkst) % 7
			lastYearLen := 365
			if isLeapYear(year - 1) {
				lastYearLen = 366
			}
			if firstWkstPrev >= 4 {
				nbWeeksLastYear = 52 + (((lastYearLen + (wdPrev-wkst)%7) % 7) / 4)
			} else {
				nbWeeksLastYear = 52 + (((masks.yearLen - firstWkstOffset) % 7) / 4)
			}
		} else {
			nbWeeksLastYear = -1
		}
		if slices.Contains(r.byweekno, nbWeeksLastYear) {
			for i := 0; i < firstWkstOffset; i++ {
				res[i] = true
			}
		}
	}

	return res
}

// Calendar lookup masks (extended by 7 days for cross-year weekly periods,
// matching rlanvin/php-rrule / python-dateutil).

const (
	maxCyclesYearly   = 28
	maxCyclesMonthly  = 336
	maxCyclesWeekly   = 1461
	maxCyclesDaily    = 10227
	maxCyclesHourly   = 24
	maxCyclesMinutely = 1440
	maxCyclesSecondly = 86400
)

func maxCyclesForFreq(f Frequency) int {
	switch f {
	case Yearly:
		return maxCyclesYearly
	case Monthly:
		return maxCyclesMonthly
	case Weekly:
		return maxCyclesWeekly
	default:
		return maxCyclesDaily
	}
}

type yearMasks struct {
	yearLen              int
	weekdayOfJan1        Weekday
	yeardayToWeekday     []Weekday
	yeardayToMonth       []int
	yeardayToMonthDay    []int
	yeardayToNegMonthDay []int
	lastDayOfMonth       [13]int
}

var (
	lastDayOfMonthCommon = [13]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334, 365}
	lastDayOfMonthLeap   = [13]int{0, 31, 60, 91, 121, 152, 182, 213, 244, 274, 305, 335, 366}

	weekdayMaskBase    []Weekday
	monthMaskCommon    []int
	monthMaskLeap      []int
	monthDayMaskCommon []int
	monthDayMaskLeap   []int
	negMonthDayCommon  []int
	negMonthDayLeap    []int
)

func init() {
	// 55 weeks = 385 entries (covers 366 + 7 + 6 start-offset cleanly).
	weekdayMaskBase = make([]Weekday, 55*7)
	for i := range weekdayMaskBase {
		weekdayMaskBase[i] = Weekday((i % 7) + 1)
	}

	buildCalendarTables := func(leap bool) (mMask, mdMask, negMDMask []int) {
		days := [12]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
		if leap {
			days[1] = 29
		}
		capLen := 365 + 7
		if leap {
			capLen = 366 + 7
		}
		mMask = make([]int, 0, capLen)
		mdMask = make([]int, 0, capLen)
		negMDMask = make([]int, 0, capLen)
		for m := 1; m <= 12; m++ {
			dim := days[m-1]
			for d := 1; d <= dim; d++ {
				mMask = append(mMask, m)
				mdMask = append(mdMask, d)
				negMDMask = append(negMDMask, d-dim-1)
			}
		}
		// 7-day spillover into January of the following year.
		for d := 1; d <= 7; d++ {
			mMask = append(mMask, 1)
			mdMask = append(mdMask, d)
			negMDMask = append(negMDMask, d-31-1)
		}
		return
	}

	monthMaskCommon, monthDayMaskCommon, negMonthDayCommon = buildCalendarTables(false)
	monthMaskLeap, monthDayMaskLeap, negMonthDayLeap = buildCalendarTables(true)
}

func buildYearMasks(year int) yearMasks {
	wd1 := WeekdayFromTime(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Weekday())
	if isLeapYear(year) {
		return yearMasks{
			yearLen:              366,
			weekdayOfJan1:        wd1,
			yeardayToWeekday:     weekdayMaskBase[int(wd1)-1:],
			yeardayToMonth:       monthMaskLeap,
			yeardayToMonthDay:    monthDayMaskLeap,
			yeardayToNegMonthDay: negMonthDayLeap,
			lastDayOfMonth:       lastDayOfMonthLeap,
		}
	}
	return yearMasks{
		yearLen:              365,
		weekdayOfJan1:        wd1,
		yeardayToWeekday:     weekdayMaskBase[int(wd1)-1:],
		yeardayToMonth:       monthMaskCommon,
		yeardayToMonthDay:    monthDayMaskCommon,
		yeardayToNegMonthDay: negMonthDayCommon,
		lastDayOfMonth:       lastDayOfMonthCommon,
	}
}

// Shared helpers for Recurrence implementations (RRule and RSet).

func collectOccurrences(rec Recurrence, limit, maxOcc int) ([]time.Time, error) {
	if limit < 0 {
		return nil, fmt.Errorf("%w: limit cannot be negative (%d)", ErrInvalidLimit, limit)
	}
	if limit == 0 && rec.IsInfinite() {
		return nil, ErrInfiniteRule
	}
	if limit > maxOcc {
		return nil, fmt.Errorf("%w: limit %d exceeds max occurrences %d", ErrLimitExceeded, limit, maxOcc)
	}

	res := make([]time.Time, 0)
	for occ, err := range rec.All() {
		if err != nil {
			return nil, err
		}
		if len(res) >= maxOcc {
			return nil, fmt.Errorf("%w: occurrences exceeded max %d", ErrLimitExceeded, maxOcc)
		}
		res = append(res, occ)
		if limit > 0 && len(res) >= limit {
			break
		}
	}
	return res, nil
}

func collectOccurrencesBetween(rec Recurrence, begin, end *time.Time, limit, maxOcc int) ([]time.Time, error) {
	if limit < 0 {
		return nil, fmt.Errorf("%w: limit cannot be negative (%d)", ErrInvalidLimit, limit)
	}
	if end == nil && limit == 0 && rec.IsInfinite() {
		return nil, ErrInfiniteRule
	}
	if limit > maxOcc {
		return nil, fmt.Errorf("%w: limit %d exceeds max occurrences %d", ErrLimitExceeded, limit, maxOcc)
	}

	var bNorm, eNorm time.Time
	if begin != nil {
		bNorm = NormalizeTime(*begin)
	}
	if end != nil {
		eNorm = NormalizeTime(*end)
	}

	res := make([]time.Time, 0)
	for occ, err := range rec.All() {
		if err != nil {
			return nil, err
		}
		if begin != nil && occ.Before(bNorm) {
			continue
		}
		if end != nil && occ.After(eNorm) {
			break
		}
		if len(res) >= maxOcc {
			return nil, fmt.Errorf("%w: occurrences exceeded max %d", ErrLimitExceeded, maxOcc)
		}
		res = append(res, occ)
		if limit > 0 && len(res) >= limit {
			break
		}
	}
	return res, nil
}

func collectOccurrencesAfter(rec Recurrence, date time.Time, inclusive bool, limit, maxOcc int) ([]time.Time, error) {
	if limit < 0 {
		return nil, fmt.Errorf("%w: limit cannot be negative (%d)", ErrInvalidLimit, limit)
	}
	d := NormalizeTime(date)
	if inclusive {
		return collectOccurrencesBetween(rec, &d, nil, limit, maxOcc)
	}
	if limit == 0 && rec.IsInfinite() {
		return nil, ErrInfiniteRule
	}
	if limit > maxOcc {
		return nil, fmt.Errorf("%w: limit %d exceeds max occurrences %d", ErrLimitExceeded, limit, maxOcc)
	}

	res := make([]time.Time, 0)
	for occ, err := range rec.All() {
		if err != nil {
			return nil, err
		}
		if !occ.After(d) {
			continue
		}
		if len(res) >= maxOcc {
			return nil, fmt.Errorf("%w: occurrences exceeded max %d", ErrLimitExceeded, maxOcc)
		}
		res = append(res, occ)
		if limit > 0 && len(res) >= limit {
			break
		}
	}
	return res, nil
}

func collectOccurrencesBefore(rec Recurrence, date time.Time, inclusive bool, limit, maxOcc int) ([]time.Time, error) {
	if limit < 0 {
		return nil, fmt.Errorf("%w: limit cannot be negative (%d)", ErrInvalidLimit, limit)
	}
	if limit > maxOcc {
		return nil, fmt.Errorf("%w: limit %d exceeds max occurrences %d", ErrLimitExceeded, limit, maxOcc)
	}
	d := NormalizeTime(date)
	all, err := collectOccurrencesBetween(rec, nil, &d, 0, maxOcc)
	if err != nil {
		return nil, err
	}
	if !inclusive && len(all) > 0 && all[len(all)-1].Equal(d) {
		all = all[:len(all)-1]
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	return all, nil
}

func findNthOccurrenceAfter(rec Recurrence, date time.Time, index int) (time.Time, bool, error) {
	if index <= 0 {
		return time.Time{}, false, fmt.Errorf("%w: index must be positive, got %d", ErrInvalidOffset, index)
	}
	d := NormalizeTime(date)
	seen := 0
	for occ, err := range rec.All() {
		if err != nil {
			return time.Time{}, false, err
		}
		if !occ.After(d) {
			continue
		}
		seen++
		if seen == index {
			return occ, true, nil
		}
	}
	return time.Time{}, false, nil
}

func findNthOccurrenceBefore(rec Recurrence, date time.Time, index int) (time.Time, bool, error) {
	if index <= 0 {
		return time.Time{}, false, fmt.Errorf("%w: index must be positive, got %d", ErrInvalidOffset, index)
	}
	occs, err := rec.OccurrencesBefore(date, false, index)
	if err != nil {
		return time.Time{}, false, err
	}
	if len(occs) < index {
		return time.Time{}, false, nil
	}
	return occs[0], true, nil
}

func findNthOccurrenceFrom(rec Recurrence, date time.Time, index int) (time.Time, bool, error) {
	if index == 0 {
		ok, err := rec.OccursAt(date)
		if err != nil || !ok {
			return time.Time{}, false, err
		}
		return NormalizeTime(date), true, nil
	}
	if index > 0 {
		return rec.NthOccurrenceAfter(date, index)
	}
	return rec.NthOccurrenceBefore(date, -index)
}

func findAt(rec Recurrence, offset, maxOcc int) (time.Time, bool, error) {
	if offset < 0 {
		return time.Time{}, false, fmt.Errorf("%w: offset cannot be negative (%d)", ErrInvalidOffset, offset)
	}
	if offset >= maxOcc {
		return time.Time{}, false, fmt.Errorf("%w: offset %d exceeds max occurrences %d", ErrLimitExceeded, offset, maxOcc)
	}
	i := 0
	for occ, err := range rec.All() {
		if err != nil {
			return time.Time{}, false, err
		}
		if i == offset {
			return occ, true, nil
		}
		i++
	}
	return time.Time{}, false, nil
}

func checkHasOffset(rec Recurrence, offset int) (bool, error) {
	if offset < 0 {
		return false, nil
	}
	total, err := rec.Count()
	if err != nil {
		return false, err
	}
	return offset < total, nil
}

func countRecurrence(rec Recurrence, maxOcc int) (int, error) {
	if rec.IsInfinite() {
		return 0, ErrInfiniteRule
	}
	total := 0
	for _, err := range rec.All() {
		if err != nil {
			return 0, err
		}
		total++
		if total > maxOcc {
			return 0, fmt.Errorf("%w: count exceeded max occurrences %d", ErrLimitExceeded, maxOcc)
		}
	}
	return total, nil
}
