package rrule

import "fmt"

// Default and maximum allowed resource limits enforced when parsing and
// expanding untrusted RFC 5545 recurrence strings.
const (
	// DefaultMaxInputLength is the default maximum byte length of an RFC string.
	DefaultMaxInputLength = 16 * 1024
	// MaxAllowedInputLength is the hard ceiling for [Limits.MaxInputLength].
	MaxAllowedInputLength = 1 << 20

	// DefaultMaxLines is the default maximum number of lines in an RFC block.
	DefaultMaxLines = 1024
	// MaxAllowedLines is the hard ceiling for [Limits.MaxLines].
	MaxAllowedLines = 100_000

	// DefaultMaxRules is the default maximum number of RRULE or EXRULE entries in an [RSet].
	DefaultMaxRules = 64
	// MaxAllowedRules is the hard ceiling for [Limits.MaxRules].
	MaxAllowedRules = 1024

	// DefaultMaxDates is the default maximum number of RDATE or EXDATE entries in an [RSet].
	DefaultMaxDates = 10_000
	// MaxAllowedDates is the hard ceiling for [Limits.MaxDates].
	MaxAllowedDates = 100_000

	// DefaultMaxPartValues is the default maximum number of comma-separated values in a BYxxx part.
	DefaultMaxPartValues = 512
	// MaxAllowedPartValues is the hard ceiling for [Limits.MaxPartValues].
	MaxAllowedPartValues = 4096

	// DefaultMaxOccurrences is the default maximum occurrences materialized into a slice.
	DefaultMaxOccurrences = 100_000
	// MaxAllowedOccurrences is the hard ceiling for [Limits.MaxOccurrences].
	MaxAllowedOccurrences = 1_000_000

	// DefaultMaxIterations is the default maximum loop steps during expansion or search.
	DefaultMaxIterations = 1_000_000
	// MaxAllowedIterations is the hard ceiling for [Limits.MaxIterations].
	MaxAllowedIterations = 10_000_000

	// DefaultMaxNestingDepth is the default maximum nesting depth of an [RSet] inside another [RSet].
	DefaultMaxNestingDepth = 8
	// MaxAllowedNestingDepth is the hard ceiling for [Limits.MaxNestingDepth].
	MaxAllowedNestingDepth = 32

	// DefaultMaxInterval is the default maximum INTERVAL value to prevent calendar arithmetic overflow.
	DefaultMaxInterval = 1_000_000
	// MaxAllowedInterval is the hard ceiling for [Limits.MaxInterval].
	MaxAllowedInterval = 10_000_000

	// DefaultMinYear is the lowest calendar year accepted or generated.
	DefaultMinYear = 1
	// DefaultMaxYear is the highest calendar year accepted or generated (RFC 5545 4-digit year).
	DefaultMaxYear = 9999

	// MaxTimezoneLength is the maximum byte length accepted for a TZID parameter.
	MaxTimezoneLength = 128

	// MaxLocaleLength is the maximum byte length accepted for a locale identifier.
	MaxLocaleLength = 64
)

// Limits bounds parsing, memory allocation, and iteration work for untrusted
// recurrence inputs. Zero fields fall back to their Default* constants when
// normalized.
type Limits struct {
	MaxInputLength  int
	MaxLines        int
	MaxRules        int
	MaxDates        int
	MaxPartValues   int
	MaxOccurrences  int
	MaxIterations   int
	MaxNestingDepth int
	MaxInterval     int
	MinYear         int
	MaxYear         int
}

// DefaultLimits returns a [Limits] value populated with safe defaults.
func DefaultLimits() Limits {
	return Limits{
		MaxInputLength:  DefaultMaxInputLength,
		MaxLines:        DefaultMaxLines,
		MaxRules:        DefaultMaxRules,
		MaxDates:        DefaultMaxDates,
		MaxPartValues:   DefaultMaxPartValues,
		MaxOccurrences:  DefaultMaxOccurrences,
		MaxIterations:   DefaultMaxIterations,
		MaxNestingDepth: DefaultMaxNestingDepth,
		MaxInterval:     DefaultMaxInterval,
		MinYear:         DefaultMinYear,
		MaxYear:         DefaultMaxYear,
	}
}

// Validate normalizes zero fields to their defaults and checks that every field
// stays within the hard safety ceilings.
func (l Limits) Validate() (Limits, error) {
	d := DefaultLimits()
	check := func(name string, v, def, max int) (int, error) {
		if v == 0 {
			return def, nil
		}
		if v < 0 || v > max {
			return 0, fmt.Errorf("%w: %s %d out of range [1, %d]", ErrInvalidLimit, name, v, max)
		}
		return v, nil
	}

	var err error
	if l.MaxInputLength, err = check("MaxInputLength", l.MaxInputLength, d.MaxInputLength, MaxAllowedInputLength); err != nil {
		return Limits{}, err
	}
	if l.MaxLines, err = check("MaxLines", l.MaxLines, d.MaxLines, MaxAllowedLines); err != nil {
		return Limits{}, err
	}
	if l.MaxRules, err = check("MaxRules", l.MaxRules, d.MaxRules, MaxAllowedRules); err != nil {
		return Limits{}, err
	}
	if l.MaxDates, err = check("MaxDates", l.MaxDates, d.MaxDates, MaxAllowedDates); err != nil {
		return Limits{}, err
	}
	if l.MaxPartValues, err = check("MaxPartValues", l.MaxPartValues, d.MaxPartValues, MaxAllowedPartValues); err != nil {
		return Limits{}, err
	}
	if l.MaxOccurrences, err = check("MaxOccurrences", l.MaxOccurrences, d.MaxOccurrences, MaxAllowedOccurrences); err != nil {
		return Limits{}, err
	}
	if l.MaxIterations, err = check("MaxIterations", l.MaxIterations, d.MaxIterations, MaxAllowedIterations); err != nil {
		return Limits{}, err
	}
	if l.MaxNestingDepth, err = check("MaxNestingDepth", l.MaxNestingDepth, d.MaxNestingDepth, MaxAllowedNestingDepth); err != nil {
		return Limits{}, err
	}
	if l.MaxInterval, err = check("MaxInterval", l.MaxInterval, d.MaxInterval, MaxAllowedInterval); err != nil {
		return Limits{}, err
	}
	if l.MinYear == 0 {
		l.MinYear = d.MinYear
	}
	if l.MaxYear == 0 {
		l.MaxYear = d.MaxYear
	}
	if l.MinYear < 1 || l.MaxYear > 9999 || l.MinYear > l.MaxYear {
		return Limits{}, fmt.Errorf("%w: year range [%d, %d] must be within [1, 9999]", ErrInvalidLimit, l.MinYear, l.MaxYear)
	}
	return l, nil
}
