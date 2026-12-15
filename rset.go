package rrule

import (
	"container/heap"
	"fmt"
	"iter"
	"slices"
	"strings"
	"sync"
	"time"
)

// RSet combines multiple inclusion rules (RRULE), single inclusion dates
// (RDATE), exclusion rules (EXRULE), and single exclusion dates (EXDATE) into
// one sorted, deduplicated recurrence stream.
//
// An *RSet is safe for concurrent use by multiple goroutines.
//
// PHP equivalent: RRule\RSet.
type RSet struct {
	mu         sync.RWMutex
	limits     Limits
	defaultLoc *time.Location
	now        func() time.Time

	rrules  []Recurrence
	exrules []Recurrence
	rdates  []time.Time
	exdates []time.Time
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

	for _, d := range rdates {
		if err := set.AddDate(d); err != nil {
			return nil, err
		}
	}
	for _, d := range exdates {
		if err := set.AddExDate(d); err != nil {
			return nil, err
		}
	}

	return set, nil
}

// AddRRule adds an inclusion recurrence ([*RRule] or nested [*RSet]) to s.
//
// PHP equivalent: RSet::addRRule($rrule).
func (s *RSet) AddRRule(r Recurrence) error {
	if r == nil {
		return fmt.Errorf("%w: recurrence cannot be nil", ErrInvalidRule)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rrules) >= s.limits.MaxRules {
		return fmt.Errorf("%w: RRULE count exceeds max %d", ErrLimitExceeded, s.limits.MaxRules)
	}
	if err := s.checkNestingLocked(r); err != nil {
		return err
	}
	s.rrules = append(s.rrules, r)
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

// RRules returns a shallow copy of the inclusion rules in s.
//
// PHP equivalent: RSet::getRRules().
func (s *RSet) RRules() []Recurrence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.rrules)
}

// AddExRule adds an exclusion recurrence ([*RRule] or nested [*RSet]) to s.
//
// PHP equivalent: RSet::addExRule($rrule).
func (s *RSet) AddExRule(r Recurrence) error {
	if r == nil {
		return fmt.Errorf("%w: exclusion recurrence cannot be nil", ErrInvalidRule)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.exrules) >= s.limits.MaxRules {
		return fmt.Errorf("%w: EXRULE count exceeds max %d", ErrLimitExceeded, s.limits.MaxRules)
	}
	if err := s.checkNestingLocked(r); err != nil {
		return err
	}
	s.exrules = append(s.exrules, r)
	return nil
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

// ExRules returns a shallow copy of the exclusion rules in s.
//
// PHP equivalent: RSet::getExRules().
func (s *RSet) ExRules() []Recurrence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.exrules)
}

func (s *RSet) checkNestingLocked(r Recurrence) error {
	child, ok := r.(*RSet)
	if !ok {
		return nil
	}
	if child == s {
		return fmt.Errorf("%w: cyclic RSet nesting", ErrInvalidRule)
	}
	depth, err := child.subtreeDepth(s, 1, s.limits.MaxNestingDepth)
	if err != nil {
		return err
	}
	if depth > s.limits.MaxNestingDepth {
		return fmt.Errorf("%w: RSet nesting depth %d exceeds max %d", ErrLimitExceeded, depth, s.limits.MaxNestingDepth)
	}
	return nil
}

func (s *RSet) subtreeDepth(root *RSet, cur, maxDepth int) (int, error) {
	if cur > maxDepth {
		return cur, fmt.Errorf("%w: RSet nesting depth exceeds max %d", ErrLimitExceeded, maxDepth)
	}
	s.mu.RLock()
	rrules := slices.Clone(s.rrules)
	exrules := slices.Clone(s.exrules)
	s.mu.RUnlock()

	maxSeen := cur
	for _, child := range append(rrules, exrules...) {
		cs, ok := child.(*RSet)
		if !ok {
			continue
		}
		if cs == root || cs == s {
			return 0, fmt.Errorf("%w: cyclic RSet nesting", ErrInvalidRule)
		}
		d, err := cs.subtreeDepth(root, cur+1, maxDepth)
		if err != nil {
			return 0, err
		}
		if d > maxSeen {
			maxSeen = d
		}
	}
	return maxSeen, nil
}

// AddDate adds a single inclusion date (RDATE) to s.
//
// PHP equivalent: RSet::addDate($date).
func (s *RSet) AddDate(d time.Time) error {
	norm := NormalizeTime(d)
	s.mu.Lock()
	defer s.mu.Unlock()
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
	idx, _ := slices.BinarySearchFunc(slice, t, func(a, b time.Time) int {
		return a.Compare(b)
	})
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
	defer s.mu.RUnlock()
	for _, r := range s.rrules {
		if r.IsInfinite() {
			return true
		}
	}
	return false
}

// OccursAt reports whether date is included by an RRULE or RDATE and not
// excluded by any EXRULE or EXDATE.
//
// PHP equivalent: RSet::occursAt($date).
func (s *RSet) OccursAt(date time.Time) (bool, error) {
	d := NormalizeTime(date)

	s.mu.RLock()
	rdates := slices.Clone(s.rdates)
	rrules := slices.Clone(s.rrules)
	exdates := slices.Clone(s.exdates)
	exrules := slices.Clone(s.exrules)
	s.mu.RUnlock()

	occurs := false
	for _, rd := range rdates {
		if rd.Equal(d) {
			occurs = true
			break
		}
	}
	if !occurs {
		for _, r := range rrules {
			ok, err := r.OccursAt(d)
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

	for _, exd := range exdates {
		if exd.Equal(d) {
			return false, nil
		}
	}
	for _, exr := range exrules {
		ok, err := exr.OccursAt(d)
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
// chronological order while deduplicating and filtering out all exclusion
// rules/dates. Total merge and exclusion steps are bounded by
// [Limits.MaxIterations].
//
// PHP equivalent: RSet::getIterator().
func (s *RSet) All() iter.Seq2[time.Time, error] {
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

		if len(rdates) > 0 {
			if err := attach(&rHeap, sliceSeq(rdates)); err != nil {
				yield(time.Time{}, err)
				return
			}
		}
		for _, r := range rrules {
			if err := attach(&rHeap, r.All()); err != nil {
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
			if err := attach(&exHeap, ex.All()); err != nil {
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
				node.cur = t
				heap.Push(h, node)
			}
			return val, nil
		}

		steps := 0
		hasPrev := false
		var prev time.Time

		for rHeap.Len() > 0 {
			steps++
			if steps > limits.MaxIterations {
				yield(time.Time{}, fmt.Errorf("%w: RSet exceeded max iterations (%d)", ErrLimitExceeded, limits.MaxIterations))
				return
			}

			occ, err := popAndAdvance(&rHeap)
			if err != nil {
				yield(time.Time{}, err)
				return
			}

			if hasPrev && occ.Equal(prev) {
				continue
			}

			excluded := false
			for exHeap.Len() > 0 {
				top := exHeap[0].cur
				if top.Before(occ) {
					steps++
					if steps > limits.MaxIterations {
						yield(time.Time{}, fmt.Errorf("%w: RSet exclusion scan exceeded max iterations (%d)", ErrLimitExceeded, limits.MaxIterations))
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
