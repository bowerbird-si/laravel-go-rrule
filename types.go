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

// Frequency represents the RFC 5545 FREQ rule part.
//
// PHP equivalent: RRule::YEARLY through RRule::SECONDLY constants.
type Frequency int

const (
	// Yearly repeats once per year (RRule::YEARLY = 1).
	Yearly Frequency = 1
	// Monthly repeats once per month (RRule::MONTHLY = 2).
	Monthly Frequency = 2
	// Weekly repeats once per week (RRule::WEEKLY = 3).
	Weekly Frequency = 3
	// Daily repeats once per day (RRule::DAILY = 4).
	Daily Frequency = 4
	// Hourly repeats once per hour (RRule::HOURLY = 5).
	Hourly Frequency = 5
	// Minutely repeats once per minute (RRule::MINUTELY = 6).
	Minutely Frequency = 6
	// Secondly repeats once per second (RRule::SECONDLY = 7).
	Secondly Frequency = 7
)

var freqNames = [...]string{
	Yearly:   "YEARLY",
	Monthly:  "MONTHLY",
	Weekly:   "WEEKLY",
	Daily:    "DAILY",
	Hourly:   "HOURLY",
	Minutely: "MINUTELY",
	Secondly: "SECONDLY",
}

// String returns the uppercase RFC 5545 frequency token (for example "DAILY").
func (f Frequency) String() string {
	if f >= Yearly && f <= Secondly {
		return freqNames[f]
	}
	return ""
}

// Valid reports whether f is one of the seven RFC 5545 frequencies.
func (f Frequency) Valid() bool {
	return f >= Yearly && f <= Secondly
}

// ParseFrequency parses a case-insensitive RFC 5545 FREQ name.
func ParseFrequency(s string) (Frequency, error) {
	if len(s) > 32 {
		return 0, fmt.Errorf("%w: FREQ length %d exceeds max 32", ErrInvalidRule, len(s))
	}
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "YEARLY":
		return Yearly, nil
	case "MONTHLY":
		return Monthly, nil
	case "WEEKLY":
		return Weekly, nil
	case "DAILY":
		return Daily, nil
	case "HOURLY":
		return Hourly, nil
	case "MINUTELY":
		return Minutely, nil
	case "SECONDLY":
		return Secondly, nil
	default:
		return 0, fmt.Errorf("%w: unknown FREQ %q", ErrInvalidRule, s)
	}
}

// Weekday represents an ISO-8601 day of the week numbered 1 (Monday) through 7 (Sunday).
//
// PHP equivalent: RRule::WEEKDAYS ('MO' => 1 .. 'SU' => 7).
type Weekday int

const (
	// Monday is ISO weekday 1 ("MO").
	Monday Weekday = 1
	// Tuesday is ISO weekday 2 ("TU").
	Tuesday Weekday = 2
	// Wednesday is ISO weekday 3 ("WE").
	Wednesday Weekday = 3
	// Thursday is ISO weekday 4 ("TH").
	Thursday Weekday = 4
	// Friday is ISO weekday 5 ("FR").
	Friday Weekday = 5
	// Saturday is ISO weekday 6 ("SA").
	Saturday Weekday = 6
	// Sunday is ISO weekday 7 ("SU").
	Sunday Weekday = 7
)

var weekdayNames = [...]string{
	Monday:    "MO",
	Tuesday:   "TU",
	Wednesday: "WE",
	Thursday:  "TH",
	Friday:    "FR",
	Saturday:  "SA",
	Sunday:    "SU",
}

// String returns the two-letter RFC 5545 weekday token ("MO".."SU").
func (w Weekday) String() string {
	if w >= Monday && w <= Sunday {
		return weekdayNames[w]
	}
	return ""
}

// Valid reports whether w is Monday..Sunday.
func (w Weekday) Valid() bool {
	return w >= Monday && w <= Sunday
}

// TimeWeekday converts w to Go's [time.Weekday] (Sunday=0..Saturday=6).
func (w Weekday) TimeWeekday() time.Weekday {
	if w == Sunday {
		return time.Sunday
	}
	return time.Weekday(w)
}

// WeekdayFromTime converts Go's [time.Weekday] to an ISO-8601 [Weekday].
func WeekdayFromTime(tw time.Weekday) Weekday {
	if tw == time.Sunday {
		return Sunday
	}
	return Weekday(tw)
}

// ParseWeekday parses a case-insensitive two-letter RFC 5545 weekday ("MO".."SU").
func ParseWeekday(s string) (Weekday, error) {
	if len(s) > 16 {
		return 0, fmt.Errorf("%w: weekday length %d exceeds max 16", ErrInvalidRule, len(s))
	}
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "MO":
		return Monday, nil
	case "TU":
		return Tuesday, nil
	case "WE":
		return Wednesday, nil
	case "TH":
		return Thursday, nil
	case "FR":
		return Friday, nil
	case "SA":
		return Saturday, nil
	case "SU":
		return Sunday, nil
	default:
		return 0, fmt.Errorf("%w: invalid weekday %q", ErrInvalidRule, s)
	}
}

// NthWeekday represents one entry of a BYDAY rule part (for example MO, 2TU, or -1FR).
// When N is 0, the entry matches every occurrence of Weekday within the period.
type NthWeekday struct {
	N       int
	Weekday Weekday
}

// Nth constructs an [NthWeekday] with an ordinal offset (for example Nth(2, Tuesday) is "2TU").
func Nth(n int, w Weekday) NthWeekday {
	return NthWeekday{N: n, Weekday: w}
}

// EveryWeekday constructs an [NthWeekday] with no ordinal offset (for example "MO").
func EveryWeekday(w Weekday) NthWeekday {
	return NthWeekday{Weekday: w}
}

// String formats n as an RFC 5545 BYDAY token (for example "MO", "2TU", or "-1FR").
func (n NthWeekday) String() string {
	if n.N == 0 {
		return n.Weekday.String()
	}
	return strconv.Itoa(n.N) + n.Weekday.String()
}

// ParseNthWeekday parses a BYDAY element such as "MO", "+2TU", or "-1FR".
func ParseNthWeekday(s string) (NthWeekday, error) {
	if len(s) > 16 {
		return NthWeekday{}, fmt.Errorf("%w: BYDAY element length %d exceeds max 16", ErrInvalidRule, len(s))
	}
	trimmed := strings.ToUpper(strings.TrimSpace(s))
	if len(trimmed) < 2 {
		return NthWeekday{}, fmt.Errorf("%w: invalid BYDAY value %q", ErrInvalidRule, s)
	}
	wdStr := trimmed[len(trimmed)-2:]
	wd, err := ParseWeekday(wdStr)
	if err != nil {
		return NthWeekday{}, fmt.Errorf("%w: invalid BYDAY value %q", ErrInvalidRule, s)
	}
	prefix := trimmed[:len(trimmed)-2]
	if prefix == "" {
		return NthWeekday{Weekday: wd}, nil
	}
	// Validate strict signed integer without spaces or extra signs.
	digits := prefix
	if digits[0] == '+' || digits[0] == '-' {
		digits = digits[1:]
	}
	if len(digits) == 0 || len(digits) > 4 {
		return NthWeekday{}, fmt.Errorf("%w: invalid BYDAY value %q", ErrInvalidRule, s)
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return NthWeekday{}, fmt.Errorf("%w: invalid BYDAY value %q", ErrInvalidRule, s)
		}
	}
	n, err := strconv.Atoi(prefix)
	if err != nil || n == 0 || n > 53 || n < -53 {
		return NthWeekday{}, fmt.Errorf("%w: invalid BYDAY value %q", ErrInvalidRule, s)
	}
	return NthWeekday{N: n, Weekday: wd}, nil
}

// RuleParts holds the structured parts of an RFC 5545 RRULE.
//
// PHP equivalent: the associative array accepted by new RRule($parts) and
// returned by RRule::getRule().
type RuleParts struct {
	DTStart    *time.Time
	Freq       Frequency
	Until      *time.Time
	Count      int
	Interval   int
	BySecond   []int
	ByMinute   []int
	ByHour     []int
	ByDay      []NthWeekday
	ByMonthDay []int
	ByYearDay  []int
	ByWeekNo   []int
	ByMonth    []int
	BySetPos   []int
	Wkst       Weekday
}

// Clone returns a deep copy of p so mutations to slices or time pointers do not
// affect the original.
func (p RuleParts) Clone() RuleParts {
	out := p
	if p.DTStart != nil {
		t := *p.DTStart
		out.DTStart = &t
	}
	if p.Until != nil {
		t := *p.Until
		out.Until = &t
	}
	out.BySecond = slices.Clone(p.BySecond)
	out.ByMinute = slices.Clone(p.ByMinute)
	out.ByHour = slices.Clone(p.ByHour)
	out.ByDay = slices.Clone(p.ByDay)
	out.ByMonthDay = slices.Clone(p.ByMonthDay)
	out.ByYearDay = slices.Clone(p.ByYearDay)
	out.ByWeekNo = slices.Clone(p.ByWeekNo)
	out.ByMonth = slices.Clone(p.ByMonth)
	out.BySetPos = slices.Clone(p.BySetPos)
	return out
}

// Recurrence is the common interface implemented by [*RRule] and [*RSet].
//
// PHP equivalent: RRule\RRuleInterface.
type Recurrence interface {
	IsFinite() bool
	IsInfinite() bool
	Count() (int, error)
	Occurrences(limit int) ([]time.Time, error)
	OccurrencesBetween(begin, end *time.Time, limit int) ([]time.Time, error)
	OccurrencesAfter(date time.Time, inclusive bool, limit int) ([]time.Time, error)
	OccurrencesBefore(date time.Time, inclusive bool, limit int) ([]time.Time, error)
	NthOccurrenceAfter(date time.Time, index int) (time.Time, bool, error)
	NthOccurrenceBefore(date time.Time, index int) (time.Time, bool, error)
	NthOccurrenceFrom(date time.Time, index int) (time.Time, bool, error)
	At(offset int) (time.Time, bool, error)
	HasOffset(offset int) (bool, error)
	OccursAt(date time.Time) (bool, error)
	All() iter.Seq2[time.Time, error]
}

type config struct {
	limits         Limits
	defaultLoc     *time.Location
	now            func() time.Time
	dtstart        *time.Time
	dtstartKind    dtstartKind
	hasDTStartOpt  bool
	maxOccurrences int
	maxIterations  int
	setMaxOcc      bool
	setMaxIter     bool
	explicitLimits bool
}

type dtstartKind int

const (
	dtstartNone dtstartKind = iota
	dtstartDate
	dtstartLocalTime
	dtstartUTC
	dtstartTZID
)

// Option configures [New], [Parse], [ParseSet], [NewSet], [ParseRFC], and [ParseRFCAsSet].
type Option func(*config)

func buildConfig(opts []Option) (config, error) {
	cfg := config{
		limits:     DefaultLimits(),
		defaultLoc: time.UTC,
		now:        time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.defaultLoc == nil {
		cfg.defaultLoc = time.UTC
	}
	if cfg.now == nil {
		cfg.now = time.Now
	}
	if cfg.setMaxOcc {
		cfg.limits.MaxOccurrences = cfg.maxOccurrences
	}
	if cfg.setMaxIter {
		cfg.limits.MaxIterations = cfg.maxIterations
	}
	validated, err := cfg.limits.Validate()
	if err != nil {
		return config{}, err
	}
	cfg.limits = validated
	return cfg, nil
}

// WithDTStart sets the default DTSTART when parsing an RFC string that does not
// include a DTSTART property (PHP equivalent: second argument $dtstart of
// new RRule($string, $dtstart) and new RSet($string, $default_dtstart)).
//
// Passing [WithDTStart] to [New] returns [ErrInvalidRule], matching PHP's
// rejection of $dtstart when constructing from an array.
func WithDTStart(t time.Time) Option {
	return func(c *config) {
		norm := NormalizeTime(t)
		c.dtstart = &norm
		c.dtstartKind = dtstartTZID
		c.hasDTStartOpt = true
	}
}

// WithDTStartDate sets a date-only default DTSTART (midnight in the time's
// location) when parsing an RFC string whose UNTIL is also date-only.
func WithDTStartDate(t time.Time) Option {
	return func(c *config) {
		loc := t.Location()
		if loc == nil {
			loc = time.UTC
		}
		d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
		c.dtstart = &d
		c.dtstartKind = dtstartDate
		c.hasDTStartOpt = true
	}
}

// WithDTStartLocalTime sets a floating local-time default DTSTART when parsing
// an RFC string whose UNTIL is also a floating local date-time.
func WithDTStartLocalTime(t time.Time) Option {
	return func(c *config) {
		norm := NormalizeTime(t)
		c.dtstart = &norm
		c.dtstartKind = dtstartLocalTime
		c.hasDTStartOpt = true
	}
}

// WithDefaultLocation sets the [time.Location] used for floating RFC dates and
// date-times without a TZID or Z suffix. Defaults to [time.UTC].
func WithDefaultLocation(loc *time.Location) Option {
	return func(c *config) {
		if loc != nil {
			c.defaultLoc = loc
		}
	}
}

// WithNow overrides the clock used when DTSTART is omitted.
func WithNow(fn func() time.Time) Option {
	return func(c *config) {
		if fn != nil {
			c.now = fn
		}
	}
}

// WithLimits sets custom resource limits on parsing and expansion.
func WithLimits(limits Limits) Option {
	return func(c *config) {
		c.limits = limits
		c.explicitLimits = true
	}
}

// WithMaxOccurrences overrides [Limits.MaxOccurrences].
func WithMaxOccurrences(n int) Option {
	return func(c *config) {
		c.maxOccurrences = n
		c.setMaxOcc = true
	}
}

// WithMaxIterations overrides [Limits.MaxIterations].
func WithMaxIterations(n int) Option {
	return func(c *config) {
		c.maxIterations = n
		c.setMaxIter = true
	}
}
