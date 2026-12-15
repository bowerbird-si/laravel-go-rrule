package rrule

import "errors"

var (
	// ErrInvalidRule is returned when a recurrence rule contains invalid or
	// incompatible RFC 5545 parts (for example missing FREQ, out-of-range BYxxx
	// values, or BYMONTHDAY combined with FREQ=WEEKLY).
	ErrInvalidRule = errors.New("rrule: invalid recurrence rule")

	// ErrInvalidRFC is returned when an RFC 5545 property line or block is
	// syntactically malformed.
	ErrInvalidRFC = errors.New("rrule: invalid RFC 5545 string")

	// ErrInvalidDate is returned when a date or date-time value cannot be parsed.
	ErrInvalidDate = errors.New("rrule: invalid date")

	// ErrInvalidTimezone is returned when a TZID parameter is malformed or
	// cannot be resolved to a valid timezone.
	ErrInvalidTimezone = errors.New("rrule: invalid timezone")

	// ErrInvalidOffset is returned when an array-style offset or Nth index is
	// negative or out of range.
	ErrInvalidOffset = errors.New("rrule: invalid offset")

	// ErrInvalidLimit is returned when a negative limit or invalid [Limits]
	// configuration is supplied.
	ErrInvalidLimit = errors.New("rrule: invalid limit")

	// ErrInvalidLocale is returned when a locale identifier passed to
	// [RRule.HumanReadable] is syntactically invalid.
	ErrInvalidLocale = errors.New("rrule: invalid locale")

	// ErrLocaleNotFound is returned when no translation catalog exists for the
	// requested locale or its fallback.
	ErrLocaleNotFound = errors.New("rrule: locale translations not found")

	// ErrInfiniteRule is returned when an operation requires a finite rule or
	// set (such as [RRule.Count], [RRule.Occurrences] with limit 0, or
	// [RRule.OccurrencesBetween] with nil end and limit 0) on an infinite
	// recurrence.
	ErrInfiniteRule = errors.New("rrule: cannot materialize all occurrences of an infinite recurrence")

	// ErrLimitExceeded is returned when input size, rule count, occurrence
	// count, nesting depth, or iteration step limits in [Limits] are exceeded.
	ErrLimitExceeded = errors.New("rrule: resource limit exceeded")

	// ErrUnsupportedProperty is returned when an RFC 5545 string contains a
	// property name not supported by the target parser.
	ErrUnsupportedProperty = errors.New("rrule: unsupported RFC 5545 property")

	// ErrMultipleDTStart is returned when more than one DTSTART is specified.
	ErrMultipleDTStart = errors.New("rrule: multiple DTSTART properties")

	// ErrMultipleRRule is returned when an [RRule] string contains more than
	// one RRULE or EXRULE property.
	ErrMultipleRRule = errors.New("rrule: multiple RRULE properties")

	// ErrConflictingBounds is returned when both UNTIL and COUNT appear in the
	// same recurrence rule, which RFC 5545 forbids.
	ErrConflictingBounds = errors.New("rrule: UNTIL and COUNT cannot occur in the same rule")
)
