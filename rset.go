// Ported from rlanvin/php-rrule v3.0.0 (93a083db12dcb6f58e4840392a22e158ce96f1ff)
// Source: https://github.com/rlanvin/php-rrule
// Licence: MIT (see NOTICE).

package rrule

import (
	"container/heap"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
)

// RSet combines multiple inclusion rules (RRULE), single inclusion dates
// (RDATE), exclusion rules (EXRULE), and single exclusion dates (EXDATE) into
// one sorted, deduplicated recurrence stream.
//
// An *RSet is safe for concurrent use by multiple goroutines. Adding a nested
// *RSet via [RSet.AddRRule] or [RSet.AddExRule] captures an immutable
// point-in-time snapshot so later mutations to the child set cannot alter the
// parent or exceed its [Limits.MaxNestingDepth].
//
// PHP equivalent: RRule\RSet.
type RSet struct {
	mu         sync.RWMutex
	limits     Limits
	defaultLoc *time.Location
	now        func() time.Time

	rrules     []Recurrence
	exrules    []Recurrence
	rdates     []time.Time
	exdates    []time.Time
	maxDepth   int
	totalNodes int
	frozen     bool
}

// NewSet creates an empty [*RSet] configured with opts.
//
// PHP equivalent: new RSet().
func NewSet(opts ...Option) (*RSet, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}
	return &RSet{
		limits:     cfg.limits,
		defaultLoc: cfg.defaultLoc,
		now:        cfg.now,
	}, nil
}

// ParseSet parses a multi-line RFC 5545 recurrence set block containing
// DTSTART, RRULE, EXRULE, RDATE, and EXDATE lines into an [*RSet].
//
// PHP equivalent: new RSet($string, $default_dtstart).
func ParseSet(input string, opts ...Option) (*RSet, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}

	if err := validateRawInput(input, cfg.limits); err != nil {
		return nil, err
	}

	set := &RSet{
		limits:     cfg.limits,
		defaultLoc: cfg.defaultLoc,
		now:        cfg.now,
	}

	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return set, nil
	}

	lines, err := splitRFCLines(trimmed, cfg.limits)
	if err != nil {
		return nil, err
	}

	var dtstartLine string
	var rruleLines []string
	var exruleLines []string
	var rdates []time.Time
	var exdates []time.Time

	for _, line := range lines {
		colonIdx := strings.IndexByte(line, ':')
		if colonIdx < 0 {
			return nil, fmt.Errorf("%w: line must start with property name followed by ':'", ErrInvalidRFC)
		}
		propHead := line[:colonIdx]
		semiIdx := strings.IndexByte(propHead, ';')
		propName := propHead
		if semiIdx >= 0 {
			propName = propHead[:semiIdx]
		}

		switch strings.ToUpper(strings.TrimSpace(propName)) {
		case "DTSTART":
			if cfg.hasDTStartOpt || dtstartLine != "" {
				return nil, fmt.Errorf("%w: multiple DTSTART found", ErrMultipleDTStart)
			}
			prop, err := parseRFCLine(line, "")
			if err != nil {
				return nil, err
			}
			if _, _, err := parseDTStartProperty(prop, cfg.defaultLoc); err != nil {
				return nil, err
			}
			dtstartLine = line
		case "RRULE":
			if len(rruleLines) >= cfg.limits.MaxRules {
				return nil, fmt.Errorf("%w: RRULE count exceeds max %d", ErrLimitExceeded, cfg.limits.MaxRules)
			}
			rruleLines = append(rruleLines, line)
		case "EXRULE":
			if len(exruleLines) >= cfg.limits.MaxRules {
				return nil, fmt.Errorf("%w: EXRULE count exceeds max %d", ErrLimitExceeded, cfg.limits.MaxRules)
			}
			exruleLines = append(exruleLines, line)
		case "RDATE":
			remaining := cfg.limits.MaxDates - len(rdates)
			if remaining <= 0 {
				return nil, fmt.Errorf("%w: RDATE count exceeds max %d", ErrLimitExceeded, cfg.limits.MaxDates)
			}
			parsed, err := parseRDateLine(line, cfg.defaultLoc, remaining)
			if err != nil {
				return nil, err
			}
			rdates = append(rdates, parsed...)
		case "EXDATE":
			remaining := cfg.limits.MaxDates - len(exdates)
			if remaining <= 0 {
				return nil, fmt.Errorf("%w: EXDATE count exceeds max %d", ErrLimitExceeded, cfg.limits.MaxDates)
			}
			parsed, err := parseExDateLine(line, cfg.defaultLoc, remaining)
			if err != nil {
				return nil, err
			}
			exdates = append(exdates, parsed...)
		default:
			return nil, fmt.Errorf("%w: unknown property %q", ErrUnsupportedProperty, propName)
		}
	}

	childCfg := cfg
	if dtstartLine != "" {
		childCfg.hasDTStartOpt = false
		childCfg.dtstart = nil
		childCfg.dtstartKind = dtstartNone
	}

	for _, rl := range rruleLines {
		raw := rl
		if dtstartLine != "" {
			raw = dtstartLine + "\n" + rl
		}
		parts, _, err := parseRRuleString(raw, childCfg)
		if err != nil {
			return nil, err
		}
		ruleCfg := childCfg
		ruleCfg.hasDTStartOpt = false
		r, err := newRRule(parts, ruleCfg)
		if err != nil {
			return nil, err
		}
		if err := set.AddRRule(r); err != nil {
			return nil, err
		}
	}

	for _, el := range exruleLines {
		raw := el
		if dtstartLine != "" {
			raw = dtstartLine + "\n" + el
		}
		parts, _, err := parseRRuleString(raw, childCfg)
		if err != nil {
			return nil, err
		}
		ruleCfg := childCfg
		ruleCfg.hasDTStartOpt = false
		r, err := newRRule(parts, ruleCfg)
		if err != nil {
			return nil, err
		}
		if err := set.AddExRule(r); err != nil {
			return nil, err
		}
	}

	if len(rdates) > 0 {
		normDates := make([]time.Time, len(rdates))
		for i, d := range rdates {
			norm := NormalizeTime(d)
			if norm.Year() < cfg.limits.MinYear || norm.Year() > cfg.limits.MaxYear {
				return nil, fmt.Errorf("%w: RDATE year %d outside [%d, %d]", ErrInvalidDate, norm.Year(), cfg.limits.MinYear, cfg.limits.MaxYear)
			}
			normDates[i] = norm
		}
		slices.SortFunc(normDates, time.Time.Compare)
		set.rdates = normDates
	}
	if len(exdates) > 0 {
		normEx := make([]time.Time, len(exdates))
		for i, d := range exdates {
			norm := NormalizeTime(d)
			if norm.Year() < cfg.limits.MinYear || norm.Year() > cfg.limits.MaxYear {
				return nil, fmt.Errorf("%w: EXDATE year %d outside [%d, %d]", ErrInvalidDate, norm.Year(), cfg.limits.MinYear, cfg.limits.MaxYear)
			}
			normEx[i] = norm
		}
		slices.SortFunc(normEx, time.Time.Compare)
		set.exdates = normEx
	}

	return set, nil
}

func isNilRecurrence(r Recurrence) bool {
	if r == nil {
		return true
	}
	switch v := r.(type) {
	case *RRule:
		return v == nil
	case *RSet:
		return v == nil
	default:
		rv := reflect.ValueOf(r)
		switch rv.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
			return rv.IsNil()
		}
		return false
	}
}

// snapshot captures an immutable point-in-time copy of s. Because any nested
// *RSet already stored inside s is itself a frozen snapshot, snapshot acquires
// only s.mu.RLock and never nests locks.
func (s *RSet) snapshot() *RSet {
	s.mu.RLock()
	snap := &RSet{
		limits:     s.limits,
		defaultLoc: s.defaultLoc,
		now:        s.now,
		rrules:     slices.Clone(s.rrules),
		exrules:    slices.Clone(s.exrules),
		rdates:     slices.Clone(s.rdates),
		exdates:    slices.Clone(s.exdates),
		maxDepth:   s.maxDepth,
		totalNodes: s.totalNodes,
		frozen:     true,
	}
	s.mu.RUnlock()
	return snap
}

func (s *RSet) cloneDetached() *RSet {
	snap := s.snapshot()
	snap.frozen = false
	return snap
}

func cloneRecurrenceSlice(in []Recurrence) []Recurrence {
	if len(in) == 0 {
		return nil
	}
	out := make([]Recurrence, len(in))
	for i, r := range in {
		if cs, ok := r.(*RSet); ok {
			out[i] = cs.cloneDetached()
		} else {
			out[i] = r
		}
	}
	return out
}

func (s *RSet) maxTotalNodes() int {
	return s.limits.MaxRules * (s.limits.MaxNestingDepth + 1)
}

func validateSnapshotYears(snap *RSet, minYear, maxYear int) error {
	for _, d := range snap.rdates {
		if d.Year() < minYear || d.Year() > maxYear {
			return fmt.Errorf("%w: nested RDATE year %d outside [%d, %d]", ErrInvalidDate, d.Year(), minYear, maxYear)
		}
	}
	for _, d := range snap.exdates {
		if d.Year() < minYear || d.Year() > maxYear {
			return fmt.Errorf("%w: nested EXDATE year %d outside [%d, %d]", ErrInvalidDate, d.Year(), minYear, maxYear)
		}
	}
	for _, r := range snap.rrules {
		if cs, ok := r.(*RSet); ok {
			if err := validateSnapshotYears(cs, minYear, maxYear); err != nil {
				return err
			}
		}
	}
	for _, r := range snap.exrules {
		if cs, ok := r.(*RSet); ok {
			if err := validateSnapshotYears(cs, minYear, maxYear); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddRRule adds an inclusion recurrence ([*RRule] or nested [*RSet]) to s.
// When r is an [*RSet], an immutable snapshot of r is captured before attaching
// so subsequent mutations to r do not modify s or exceed [Limits.MaxNestingDepth].
//
// PHP equivalent: RSet::addRRule($rrule).
func (s *RSet) AddRRule(r Recurrence) error {
	return s.addRecurrence(r, false)
}

func (s *RSet) addRecurrence(r Recurrence, exclusion bool) error {
	if isNilRecurrence(r) {
		return fmt.Errorf("%w: recurrence cannot be nil", ErrInvalidRule)
	}

	var toStore Recurrence = r
	addDepth := 0
	addNodes := 1

	if child, ok := r.(*RSet); ok {
		if child == s {
			return fmt.Errorf("%w: cyclic RSet nesting", ErrInvalidRule)
		}
		snap := child.snapshot()
		toStore = snap
		addDepth = 1 + snap.maxDepth
		addNodes = 1 + snap.totalNodes
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return fmt.Errorf("%w: cannot mutate an immutable nested RSet snapshot", ErrInvalidRule)
	}
	if exclusion {
		if len(s.exrules) >= s.limits.MaxRules {
			return fmt.Errorf("%w: EXRULE count exceeds max %d", ErrLimitExceeded, s.limits.MaxRules)
		}
	} else {
		if len(s.rrules) >= s.limits.MaxRules {
			return fmt.Errorf("%w: RRULE count exceeds max %d", ErrLimitExceeded, s.limits.MaxRules)
		}
	}
	if addDepth > s.limits.MaxNestingDepth {
		return fmt.Errorf("%w: RSet nesting depth %d exceeds max %d", ErrLimitExceeded, addDepth, s.limits.MaxNestingDepth)
	}
	if maxNodes := s.maxTotalNodes(); s.totalNodes+addNodes > maxNodes {
		return fmt.Errorf("%w: total nested rules %d exceeds max %d", ErrLimitExceeded, s.totalNodes+addNodes, maxNodes)
	}
	if snap, ok := toStore.(*RSet); ok {
		if err := validateSnapshotYears(snap, s.limits.MinYear, s.limits.MaxYear); err != nil {
			return err
		}
	}

	if exclusion {
		s.exrules = append(s.exrules, toStore)
	} else {
		s.rrules = append(s.rrules, toStore)
	}
	if addDepth > s.maxDepth {
		s.maxDepth = addDepth
	}
	s.totalNodes += addNodes
	return nil
}

// AddRRuleString parses an RFC 5545 RRULE string and adds it to s.
func (s *RSet) AddRRuleString(str string, opts ...Option) error {
	baseOpts := append([]Option{WithLimits(s.limits), WithDefaultLocation(s.defaultLoc), WithNow(s.now)}, opts...)
	r, err := Parse(str, baseOpts...)
	if err != nil {
		return err
	}
	return s.AddRRule(r)
}

// RRules returns a defensive copy of the inclusion rules in s. Any nested [*RSet]
// entries are returned as detached copies.
//
// PHP equivalent: RSet::getRRules().
func (s *RSet) RRules() []Recurrence {
	s.mu.RLock()
	raw := slices.Clone(s.rrules)
	s.mu.RUnlock()
	return cloneRecurrenceSlice(raw)
}

// AddExRule adds an exclusion recurrence ([*RRule] or nested [*RSet]) to s.
// When r is an [*RSet], an immutable snapshot of r is captured before attaching.
//
// PHP equivalent: RSet::addExRule($rrule).
func (s *RSet) AddExRule(r Recurrence) error {
	return s.addRecurrence(r, true)
}

// AddExRuleString parses an RFC 5545 EXRULE/RRULE string and adds it as an exclusion rule.
func (s *RSet) AddExRuleString(str string, opts ...Option) error {
	baseOpts := append([]Option{WithLimits(s.limits), WithDefaultLocation(s.defaultLoc), WithNow(s.now)}, opts...)
	r, err := Parse(str, baseOpts...)
	if err != nil {
		return err
	}
	return s.AddExRule(r)
}

// ExRules returns a defensive copy of the exclusion rules in s. Any nested
// [*RSet] entries are returned as detached copies.
//
// PHP equivalent: RSet::getExRules().
func (s *RSet) ExRules() []Recurrence {
	s.mu.RLock()
	raw := slices.Clone(s.exrules)
	s.mu.RUnlock()
	return cloneRecurrenceSlice(raw)
}

// AddDate adds a single inclusion date (RDATE) to s.
//
// PHP equivalent: RSet::addDate($date).
func (s *RSet) AddDate(d time.Time) error {
	norm := NormalizeTime(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return fmt.Errorf("%w: cannot mutate an immutable nested RSet snapshot", ErrInvalidRule)
	}
	if norm.Year() < s.limits.MinYear || norm.Year() > s.limits.MaxYear {
		return fmt.Errorf("%w: RDATE year %d outside [%d, %d]", ErrInvalidDate, norm.Year(), s.limits.MinYear, s.limits.MaxYear)
	}
	if len(s.rdates) >= s.limits.MaxDates {
		return fmt.Errorf("%w: RDATE count exceeds max %d", ErrLimitExceeded, s.limits.MaxDates)
	}
	s.rdates = insertSortedTime(s.rdates, norm)
	return nil
}

// RemoveDate removes the first matching RDATE equal to d from s.
//
// PHP equivalent: RSet::removeDate($date).
func (s *RSet) RemoveDate(d time.Time) {
	norm := NormalizeTime(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return
	}
	for i, existing := range s.rdates {
		if existing.Equal(norm) {
			s.rdates = slices.Delete(s.rdates, i, i+1)
			return
		}
	}
}

// ClearDates removes all RDATEs from s.
//
// PHP equivalent: RSet::clearDates().
func (s *RSet) ClearDates() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return
	}
	s.rdates = nil
}

// Dates returns a copy of the sorted RDATEs in s.
//
// PHP equivalent: RSet::getDates().
func (s *RSet) Dates() []time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.rdates)
}

// AddExDate adds a single exclusion date (EXDATE) to s.
//
// PHP equivalent: RSet::addExDate($date).
func (s *RSet) AddExDate(d time.Time) error {
	norm := NormalizeTime(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return fmt.Errorf("%w: cannot mutate an immutable nested RSet snapshot", ErrInvalidRule)
	}
	if norm.Year() < s.limits.MinYear || norm.Year() > s.limits.MaxYear {
		return fmt.Errorf("%w: EXDATE year %d outside [%d, %d]", ErrInvalidDate, norm.Year(), s.limits.MinYear, s.limits.MaxYear)
	}
	if len(s.exdates) >= s.limits.MaxDates {
		return fmt.Errorf("%w: EXDATE count exceeds max %d", ErrLimitExceeded, s.limits.MaxDates)
	}
	s.exdates = insertSortedTime(s.exdates, norm)
	return nil
}

// RemoveExDate removes the first matching EXDATE equal to d from s.
//
// PHP equivalent: RSet::removeExDate($date).
func (s *RSet) RemoveExDate(d time.Time) {
	norm := NormalizeTime(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return
	}
	for i, existing := range s.exdates {
		if existing.Equal(norm) {
			s.exdates = slices.Delete(s.exdates, i, i+1)
			return
		}
	}
}

// ClearExDates removes all EXDATEs from s.
//
// PHP equivalent: RSet::clearExDates().
func (s *RSet) ClearExDates() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return
	}
	s.exdates = nil
}

// ExDates returns a copy of the sorted EXDATEs in s.
//
// PHP equivalent: RSet::getExDates().
func (s *RSet) ExDates() []time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.exdates)
}

func insertSortedTime(slice []time.Time, t time.Time) []time.Time {
	idx, _ := slices.BinarySearchFunc(slice, t, time.Time.Compare)
	return slices.Insert(slice, idx, t)
}

// IsFinite reports whether all inclusion rules in s are finite.
//
// PHP equivalent: RSet::isFinite().
func (s *RSet) IsFinite() bool {
	return !s.IsInfinite()
}

// IsInfinite reports whether any inclusion rule in s is infinite.
//
// PHP equivalent: RSet::isInfinite().
func (s *RSet) IsInfinite() bool {
	s.mu.RLock()
	rrules := slices.Clone(s.rrules)
	s.mu.RUnlock()
	for _, r := range rrules {
		if r.IsInfinite() {
			return true
		}
	}
	return false
}

// OccursAt reports whether date is included by an RRULE or RDATE and not
// excluded by any EXRULE or EXDATE. All child checks share s's
// [Limits.MaxIterations] budget.
//
// PHP equivalent: RSet::occursAt($date).
func (s *RSet) OccursAt(date time.Time) (bool, error) {
	budget := &stepBudget{limit: s.limits.MaxIterations}
	return s.occursAtWithBudget(date, budget)
}

func (s *RSet) occursAtWithBudget(date time.Time, budget *stepBudget) (bool, error) {
	if err := budget.charge(1); err != nil {
		return false, err
	}
	d := NormalizeTime(date)

	s.mu.RLock()
	rdates := slices.Clone(s.rdates)
	rrules := slices.Clone(s.rrules)
	exdates := slices.Clone(s.exdates)
	exrules := slices.Clone(s.exrules)
	limits := s.limits
	s.mu.RUnlock()

	if d.Year() < limits.MinYear || d.Year() > limits.MaxYear {
		return false, fmt.Errorf("%w: date year %d outside [%d, %d]", ErrLimitExceeded, d.Year(), limits.MinYear, limits.MaxYear)
	}

	occurs := false
	if _, found := slices.BinarySearchFunc(rdates, d, time.Time.Compare); found {
		occurs = true
	}
	if !occurs {
		for _, r := range rrules {
			var ok bool
			var err error
			if br, hasBudget := r.(budgetedRecurrence); hasBudget {
				ok, err = br.occursAtWithBudget(d, budget)
			} else {
				if err := budget.charge(1); err != nil {
					return false, err
				}
				ok, err = r.OccursAt(d)
			}
			if err != nil {
				return false, err
			}
			if ok {
				occurs = true
				break
			}
		}
	}
	if !occurs {
		return false, nil
	}

	if _, found := slices.BinarySearchFunc(exdates, d, time.Time.Compare); found {
		return false, nil
	}
	for _, exr := range exrules {
		var ok bool
		var err error
		if br, hasBudget := exr.(budgetedRecurrence); hasBudget {
			ok, err = br.occursAtWithBudget(d, budget)
		} else {
			if err := budget.charge(1); err != nil {
				return false, err
			}
			ok, err = exr.OccursAt(d)
		}
		if err != nil {
			return false, err
		}
		if ok {
			return false, nil
		}
	}
	return true, nil
}

// Occurrences returns up to limit occurrences of s (or all occurrences when
// limit is 0 on a finite set).
//
// PHP equivalent: RSet::getOccurrences($limit).
func (s *RSet) Occurrences(limit int) ([]time.Time, error) {
	return collectOccurrences(s, limit, s.limits.MaxOccurrences)
}

// OccurrencesBetween returns occurrences of s within [begin, end] (inclusive).
//
// PHP equivalent: RSet::getOccurrencesBetween($begin, $end, $limit).
func (s *RSet) OccurrencesBetween(begin, end *time.Time, limit int) ([]time.Time, error) {
	return collectOccurrencesBetween(s, begin, end, limit, s.limits.MaxOccurrences)
}

// OccurrencesAfter returns occurrences of s after date.
//
// PHP equivalent: RSet::getOccurrencesAfter($date, $inclusive, $limit).
func (s *RSet) OccurrencesAfter(date time.Time, inclusive bool, limit int) ([]time.Time, error) {
	return collectOccurrencesAfter(s, date, inclusive, limit, s.limits.MaxOccurrences)
}

// OccurrencesBefore returns occurrences of s before date.
//
// PHP equivalent: RSet::getOccurrencesBefore($date, $inclusive, $limit).
func (s *RSet) OccurrencesBefore(date time.Time, inclusive bool, limit int) ([]time.Time, error) {
	return collectOccurrencesBefore(s, date, inclusive, limit, s.limits.MaxOccurrences)
}

// NthOccurrenceAfter returns the 1-based Nth occurrence strictly after date.
//
// PHP equivalent: RSet::getNthOccurrenceAfter($date, $index).
func (s *RSet) NthOccurrenceAfter(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceAfter(s, date, index)
}

// NthOccurrenceBefore returns the 1-based Nth occurrence strictly before date.
//
// PHP equivalent: RSet::getNthOccurrenceBefore($date, $index).
func (s *RSet) NthOccurrenceBefore(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceBefore(s, date, index)
}

// NthOccurrenceFrom returns the Nth occurrence relative to date.
//
// PHP equivalent: RSet::getNthOccurrenceFrom($date, $index).
func (s *RSet) NthOccurrenceFrom(date time.Time, index int) (time.Time, bool, error) {
	return findNthOccurrenceFrom(s, date, index)
}

// At returns the 0-based occurrence at offset.
//
// PHP equivalent: RSet::offsetGet($offset).
func (s *RSet) At(offset int) (time.Time, bool, error) {
	return findAt(s, offset, s.limits.MaxOccurrences)
}

// HasOffset reports whether an occurrence exists at offset.
//
// PHP equivalent: RSet::offsetExists($offset).
func (s *RSet) HasOffset(offset int) (bool, error) {
	return checkHasOffset(s, offset)
}

// Count returns the total number of occurrences in a finite set.
//
// PHP equivalent: RSet::count().
func (s *RSet) Count() (int, error) {
	return countRecurrence(s, s.limits.MaxOccurrences)
}

// streamNode represents one active inclusion or exclusion pull iterator in the
// k-way min-heap merge.
type streamNode struct {
	cur  time.Time
	next func() (time.Time, error, bool)
	stop func()
	seq  int // deterministic tie-breaker
}

type streamHeap []*streamNode

func (h streamHeap) Len() int { return len(h) }
func (h streamHeap) Less(i, j int) bool {
	if c := h[i].cur.Compare(h[j].cur); c != 0 {
		return c < 0
	}
	return h[i].seq < h[j].seq
}
func (h streamHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *streamHeap) Push(x any)   { *h = append(*h, x.(*streamNode)) }
func (h *streamHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	*h = old[:n-1]
	return item
}

func sliceSeq(dates []time.Time) iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		for _, d := range dates {
			if !yield(d, nil) {
				return
			}
		}
	}
}

// All returns a lazy Go iterator merging all inclusion rules/dates in
// strictly chronological, deduplicated order while filtering out all exclusion
// rules/dates. Total child initialization, expansion, merge, and exclusion steps
// share one [Limits.MaxIterations] budget.
//
// PHP equivalent: RSet::getIterator().
func (s *RSet) All() iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		budget := &stepBudget{limit: s.limits.MaxIterations}
		s.allWithBudget(budget)(yield)
	}
}

func (s *RSet) allWithBudget(budget *stepBudget) iter.Seq2[time.Time, error] {
	return func(yield func(time.Time, error) bool) {
		s.mu.RLock()
		rdates := slices.Clone(s.rdates)
		rrules := slices.Clone(s.rrules)
		exdates := slices.Clone(s.exdates)
		exrules := slices.Clone(s.exrules)
		limits := s.limits
		s.mu.RUnlock()

		var stops []func()
		defer func() {
			for _, stop := range stops {
				stop()
			}
		}()

		var rHeap streamHeap
		var exHeap streamHeap
		seqNum := 0

		attach := func(h *streamHeap, seq iter.Seq2[time.Time, error]) error {
			if err := budget.charge(1); err != nil {
				return err
			}
			next, stop := iter.Pull2(seq)
			stops = append(stops, stop)
			t, err, ok := next()
			if !ok {
				return nil
			}
			if err != nil {
				return err
			}
			seqNum++
			heap.Push(h, &streamNode{cur: t, next: next, stop: stop, seq: seqNum})
			return nil
		}

		childSeq := func(r Recurrence) iter.Seq2[time.Time, error] {
			if br, ok := r.(budgetedRecurrence); ok {
				return br.allWithBudget(budget)
			}
			return r.All()
		}

		if len(rdates) > 0 {
			if err := attach(&rHeap, sliceSeq(rdates)); err != nil {
				yield(time.Time{}, err)
				return
			}
		}
		for _, r := range rrules {
			if err := attach(&rHeap, childSeq(r)); err != nil {
				yield(time.Time{}, err)
				return
			}
		}
		if len(exdates) > 0 {
			if err := attach(&exHeap, sliceSeq(exdates)); err != nil {
				yield(time.Time{}, err)
				return
			}
		}
		for _, ex := range exrules {
			if err := attach(&exHeap, childSeq(ex)); err != nil {
				yield(time.Time{}, err)
				return
			}
		}

		popAndAdvance := func(h *streamHeap) (time.Time, error) {
			node := heap.Pop(h).(*streamNode)
			val := node.cur
			t, err, ok := node.next()
			if ok {
				if err != nil {
					return time.Time{}, err
				}
				if t.Before(val) {
					return time.Time{}, fmt.Errorf("%w: non-chronological child recurrence stream", ErrInvalidRule)
				}
				node.cur = t
				heap.Push(h, node)
			}
			return val, nil
		}

		hasPrev := false
		var prev time.Time

		for rHeap.Len() > 0 {
			if err := budget.charge(1); err != nil {
				yield(time.Time{}, err)
				return
			}

			occ, err := popAndAdvance(&rHeap)
			if err != nil {
				yield(time.Time{}, err)
				return
			}
			if occ.Year() < limits.MinYear || occ.Year() > limits.MaxYear {
				yield(time.Time{}, fmt.Errorf("%w: occurrence year %d outside [%d, %d]", ErrLimitExceeded, occ.Year(), limits.MinYear, limits.MaxYear))
				return
			}

			if hasPrev && occ.Equal(prev) {
				continue
			}

			excluded := false
			for exHeap.Len() > 0 {
				top := exHeap[0].cur
				if top.Before(occ) {
					if err := budget.charge(1); err != nil {
						yield(time.Time{}, err)
						return
					}
					if _, err := popAndAdvance(&exHeap); err != nil {
						yield(time.Time{}, err)
						return
					}
					continue
				}
				if top.Equal(occ) {
					excluded = true
				}
				break
			}

			prev = occ
			hasPrev = true

			if excluded {
				continue
			}

			if !yield(occ, nil) {
				return
			}
		}
	}
}
