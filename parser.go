// Ported from rlanvin/php-rrule v3.0.0 (93a083db12dcb6f58e4840392a22e158ce96f1ff)
// Source: https://github.com/rlanvin/php-rrule
// Licence: MIT (see NOTICE).

package rrule

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	maxRFCLineParams = 32
	maxMapPartsKeys  = 32
	minUnixYear1     = int64(-62135596800) // 0001-01-01T00:00:00Z
	maxUnixYear9999  = int64(253402300799) // 9999-12-31T23:59:59Z
)

type rfcProperty struct {
	name   string
	params map[string]string
	value  string
}

func rawLineCount(input string) int {
	if len(input) == 0 {
		return 0
	}
	n := strings.Count(input, "\n")
	if input[len(input)-1] != '\n' {
		n++
	}
	return n
}

func validateRawInput(input string, limits Limits) error {
	if len(input) > limits.MaxInputLength {
		return fmt.Errorf("%w: input length %d exceeds max %d", ErrLimitExceeded, len(input), limits.MaxInputLength)
	}
	if rawLineCount(input) > limits.MaxLines {
		return fmt.Errorf("%w: line count exceeds max %d", ErrLimitExceeded, limits.MaxLines)
	}
	if strings.ContainsRune(input, 0) {
		return fmt.Errorf("%w: input contains NUL byte", ErrInvalidRFC)
	}
	return nil
}

func splitRFCLines(input string, limits Limits) ([]string, error) {
	if err := validateRawInput(input, limits); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty RFC string", ErrInvalidRFC)
	}
	rawLines := strings.Split(trimmed, "\n")
	if len(rawLines) > limits.MaxLines {
		return nil, fmt.Errorf("%w: line count %d exceeds max %d", ErrLimitExceeded, len(rawLines), limits.MaxLines)
	}
	lines := make([]string, len(rawLines))
	for i, line := range rawLines {
		lines[i] = strings.TrimSpace(line)
	}
	return lines, nil
}

// parseRFCLine splits a single RFC 5545 content line into property name,
// parameters, and value (PHP equivalent: RfcParser::parseLine).
func parseRFCLine(line string, defaultName string) (rfcProperty, error) {
	line = strings.TrimSpace(line)
	prop := rfcProperty{
		name:   defaultName,
		params: make(map[string]string),
	}

	colonIdx := strings.IndexByte(line, ':')
	if colonIdx < 0 {
		if prop.name == "" {
			return rfcProperty{}, fmt.Errorf("%w: missing property name followed by ':'", ErrInvalidRFC)
		}
		prop.value = line
		return prop, nil
	}

	left := line[:colonIdx]
	prop.value = line[colonIdx+1:]

	if strings.Count(left, ";") > maxRFCLineParams {
		return rfcProperty{}, fmt.Errorf("%w: too many property parameters (max %d)", ErrLimitExceeded, maxRFCLineParams)
	}
	parts := strings.Split(left, ";")
	prop.name = parts[0]
	for _, pair := range parts[1:] {
		eqIdx := strings.IndexByte(pair, '=')
		if eqIdx < 0 {
			return rfcProperty{}, fmt.Errorf("%w: invalid property parameter %q", ErrInvalidRFC, pair)
		}
		k := pair[:eqIdx]
		v := pair[eqIdx+1:]
		prop.params[k] = v
	}
	return prop, nil
}

// parseRRuleString parses DTSTART + RRULE/EXRULE lines into RuleParts and raw
// order metadata (PHP equivalent: RfcParser::parseRRule).
func parseRRuleString(input string, cfg config) (RuleParts, dtstartKind, error) {
	lines, err := splitRFCLines(input, cfg.limits)
	if err != nil {
		return RuleParts{}, dtstartNone, err
	}

	var parts RuleParts
	dtKind := dtstartNone
	nbDTStart := 0
	nbRRule := 0

	if cfg.hasDTStartOpt && cfg.dtstart != nil {
		nbDTStart = 1
		dt := *cfg.dtstart
		parts.DTStart = &dt
		dtKind = cfg.dtstartKind
	}

	defaultName := ""
	if len(lines) == 1 {
		defaultName = "RRULE"
	}

	var rruleVal string
	for _, line := range lines {
		prop, err := parseRFCLine(line, defaultName)
		if err != nil {
			return RuleParts{}, dtstartNone, err
		}

		switch strings.ToUpper(prop.name) {
		case "DTSTART":
			nbDTStart++
			if nbDTStart > 1 {
				return RuleParts{}, dtstartNone, fmt.Errorf("%w: there can be only one DTSTART", ErrMultipleDTStart)
			}
			dt, kind, err := parseDTStartProperty(prop, cfg.defaultLoc)
			if err != nil {
				return RuleParts{}, dtstartNone, err
			}
			parts.DTStart = &dt
			dtKind = kind

		case "RRULE", "EXRULE":
			nbRRule++
			if nbRRule > 1 {
				return RuleParts{}, dtstartNone, fmt.Errorf("%w: there can be only one RRULE", ErrMultipleRRule)
			}
			rruleVal = prop.value

		default:
			return RuleParts{}, dtstartNone, fmt.Errorf("%w: %q", ErrUnsupportedProperty, prop.name)
		}
	}

	if nbRRule > 0 {
		if err := parseRRuleValue(rruleVal, &parts, dtKind, cfg); err != nil {
			return RuleParts{}, dtstartNone, err
		}
	}

	return parts, dtKind, nil
}

func parseDTStartProperty(prop rfcProperty, defaultLoc *time.Location) (time.Time, dtstartKind, error) {
	val := strings.TrimSpace(prop.value)
	var tzid string
	hasTZID := false
	for k, v := range prop.params {
		if strings.EqualFold(k, "TZID") {
			tzid = v
			hasTZID = true
		}
	}

	hasT := strings.ContainsAny(val, "Tt")
	hasZ := strings.ContainsAny(val, "Zz")

	if hasTZID {
		if !hasT {
			return time.Time{}, dtstartNone, fmt.Errorf("%w: TZID must not be specified without a time component", ErrInvalidRFC)
		}
		if hasZ {
			return time.Time{}, dtstartNone, fmt.Errorf("%w: TZID must not be applied when time is in UTC", ErrInvalidRFC)
		}
		loc, err := ParseTimeZone(tzid)
		if err != nil {
			return time.Time{}, dtstartNone, err
		}
		t, _, _, err := parseRFCDateValue(val, loc)
		if err != nil {
			return time.Time{}, dtstartNone, err
		}
		return t, dtstartTZID, nil
	}

	if hasT {
		if hasZ {
			t, _, _, err := parseRFCDateValue(val, time.UTC)
			if err != nil {
				return time.Time{}, dtstartNone, err
			}
			return t, dtstartUTC, nil
		}
		t, _, _, err := parseRFCDateValue(val, defaultLoc)
		if err != nil {
			return time.Time{}, dtstartNone, err
		}
		return t, dtstartLocalTime, nil
	}

	t, _, _, err := parseRFCDateValue(val, defaultLoc)
	if err != nil {
		return time.Time{}, dtstartNone, err
	}
	return t, dtstartDate, nil
}

func parseRRuleValue(raw string, parts *RuleParts, dtKind dtstartKind, cfg config) error {
	if raw == "" {
		return fmt.Errorf("%w: empty RRULE value", ErrInvalidRFC)
	}
	if strings.Count(raw, ";")+1 > cfg.limits.MaxPartValues {
		return fmt.Errorf("%w: RRULE part count exceeds max %d", ErrLimitExceeded, cfg.limits.MaxPartValues)
	}
	pairs := strings.Split(raw, ";")

	for _, pair := range pairs {
		kv := strings.Split(pair, "=")
		if len(kv) != 2 {
			return fmt.Errorf("%w: malformed RRULE property %q", ErrInvalidRFC, raw)
		}
		key := strings.ToUpper(strings.TrimSpace(kv[0]))
		val := strings.TrimSpace(kv[1])

		switch key {
		case "FREQ":
			freq, err := ParseFrequency(val)
			if err != nil {
				return err
			}
			parts.Freq = freq

		case "UNTIL":
			hasT := strings.ContainsAny(val, "Tt")
			hasZ := strings.ContainsAny(val, "Zz")
			switch dtKind {
			case dtstartDate:
				if hasT {
					return fmt.Errorf("%w: UNTIL must be a date when DTSTART is a date", ErrInvalidRFC)
				}
			case dtstartLocalTime:
				if !hasT || hasZ {
					return fmt.Errorf("%w: UNTIL must be local date-time when DTSTART is local date-time", ErrInvalidRFC)
				}
			case dtstartTZID, dtstartUTC:
				if !hasT || !hasZ {
					return fmt.Errorf("%w: UNTIL must be UTC date-time when DTSTART has UTC or TZID", ErrInvalidRFC)
				}
			}
			loc := cfg.defaultLoc
			if hasZ {
				loc = time.UTC
			}
			t, _, _, err := parseRFCDateValue(val, loc)
			if err != nil {
				return fmt.Errorf("%w: invalid UNTIL %q: %v", ErrInvalidDate, val, err)
			}
			parts.Until = &t

		case "COUNT":
			n, err := parseStrictInt(val)
			if err != nil || n < 1 {
				return fmt.Errorf("%w: COUNT must be a positive integer (> 0), got %q", ErrInvalidRule, val)
			}
			parts.Count = n

		case "INTERVAL":
			n, err := parseStrictInt(val)
			if err != nil || n < 1 {
				return fmt.Errorf("%w: INTERVAL must be a positive integer (> 0), got %q", ErrInvalidRule, val)
			}
			parts.Interval = n

		case "WKST":
			wd, err := ParseWeekday(val)
			if err != nil {
				return fmt.Errorf("%w: invalid WKST %q", ErrInvalidRule, val)
			}
			parts.Wkst = wd

		case "BYSECOND":
			vals, err := parseIntList(val, 0, 60, false, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYSECOND", err)
			}
			parts.BySecond = vals

		case "BYMINUTE":
			vals, err := parseIntList(val, 0, 59, false, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYMINUTE", err)
			}
			parts.ByMinute = vals

		case "BYHOUR":
			vals, err := parseIntList(val, 0, 23, false, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYHOUR", err)
			}
			parts.ByHour = vals

		case "BYDAY":
			if strings.Count(val, ",")+1 > cfg.limits.MaxPartValues {
				return fmt.Errorf("%w: BYDAY entries exceed max %d", ErrLimitExceeded, cfg.limits.MaxPartValues)
			}
			items := strings.Split(val, ",")
			out := make([]NthWeekday, 0, len(items))
			for _, item := range items {
				nw, err := ParseNthWeekday(item)
				if err != nil {
					return err
				}
				out = append(out, nw)
			}
			parts.ByDay = out

		case "BYMONTHDAY":
			vals, err := parseIntList(val, -31, 31, true, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYMONTHDAY", err)
			}
			parts.ByMonthDay = vals

		case "BYYEARDAY":
			vals, err := parseIntList(val, -366, 366, true, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYYEARDAY", err)
			}
			parts.ByYearDay = vals

		case "BYWEEKNO":
			vals, err := parseIntList(val, -53, 53, true, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYWEEKNO", err)
			}
			parts.ByWeekNo = vals

		case "BYMONTH":
			vals, err := parseIntList(val, 1, 12, false, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYMONTH", err)
			}
			parts.ByMonth = vals

		case "BYSETPOS":
			vals, err := parseIntList(val, -366, 366, true, cfg.limits.MaxPartValues)
			if err != nil {
				return wrapIntListErr("BYSETPOS", err)
			}
			parts.BySetPos = vals

		case "DTSTART":
			// Non-RFC quirk accepted by rlanvin/php-rrule for JS rrule compatibility (#25).
			if parts.DTStart != nil {
				return fmt.Errorf("%w: DTSTART cannot be part of RRULE when already defined", ErrMultipleDTStart)
			}
			t, err := ParseDate(val, cfg.defaultLoc)
			if err != nil {
				return fmt.Errorf("%w: invalid inline DTSTART %q", ErrInvalidDate, val)
			}
			parts.DTStart = &t

		default:
			return fmt.Errorf("%w: unsupported parameter %q", ErrInvalidRule, key)
		}
	}
	return nil
}

func wrapIntListErr(name string, err error) error {
	if errors.Is(err, ErrLimitExceeded) {
		return err
	}
	return fmt.Errorf("%w: %s: %v", ErrInvalidRule, name, err)
}

func parseStrictInt(s string) (int, error) {
	if len(s) > 32 {
		return 0, fmt.Errorf("integer string length %d exceeds max 32", len(s))
	}
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 15 {
		return 0, fmt.Errorf("invalid integer %q", s)
	}
	start := 0
	if s[0] == '+' || s[0] == '-' {
		start = 1
	}
	if start == len(s) {
		return 0, fmt.Errorf("invalid integer %q", s)
	}
	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("invalid integer %q", s)
		}
	}
	return strconv.Atoi(s)
}

func parseIntList(raw string, minVal, maxVal int, forbidZero bool, maxItems int) ([]int, error) {
	if strings.Count(raw, ",")+1 > maxItems {
		return nil, fmt.Errorf("%w: list values exceed max %d", ErrLimitExceeded, maxItems)
	}
	items := strings.Split(raw, ",")
	out := make([]int, 0, len(items))
	for _, item := range items {
		n, err := parseStrictInt(item)
		if err != nil {
			return nil, err
		}
		if (forbidZero && n == 0) || n < minVal || n > maxVal {
			return nil, fmt.Errorf("value %d out of range [%d, %d]", n, minVal, maxVal)
		}
		out = append(out, n)
	}
	return out, nil
}

// parseRDateLine parses a single RFC 5545 RDATE line (PHP equivalent: RfcParser::parseRDate).
func parseRDateLine(line string, defaultLoc *time.Location, maxDates int) ([]time.Time, error) {
	prop, err := parseRFCLine(line, "")
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(prop.name, "RDATE") {
		return nil, fmt.Errorf("%w: expected RDATE property, got %q", ErrInvalidRFC, prop.name)
	}

	var tz *time.Location
	period := false
	for name, val := range prop.params {
		switch strings.ToUpper(name) {
		case "TZID":
			loc, err := ParseTimeZone(val)
			if err != nil {
				return nil, err
			}
			tz = loc
		case "VALUE":
			switch strings.ToUpper(val) {
			case "DATE", "DATE-TIME":
			case "PERIOD":
				period = true
			default:
				return nil, fmt.Errorf("%w: unknown VALUE %q for RDATE", ErrInvalidRFC, val)
			}
		default:
			return nil, fmt.Errorf("%w: unknown property parameter %q", ErrInvalidRFC, name)
		}
	}

	if strings.Count(prop.value, ",")+1 > maxDates {
		return nil, fmt.Errorf("%w: RDATE count exceeds max %d", ErrLimitExceeded, maxDates)
	}
	rawDates := strings.Split(prop.value, ",")

	dates := make([]time.Time, 0, len(rawDates))
	for _, item := range rawDates {
		item = strings.TrimSpace(item)
		if period {
			if !strings.ContainsRune(item, '/') {
				return nil, fmt.Errorf("%w: invalid PERIOD in RDATE %q", ErrInvalidRFC, item)
			}
			// Matches PHP: VALUE=PERIOD is unsupported and ignored.
			continue
		}
		hasZ := strings.ContainsAny(item, "Zz")
		if hasZ {
			if tz != nil {
				return nil, fmt.Errorf("%w: RDATE TZID must not be applied when time is in UTC", ErrInvalidRFC)
			}
			t, _, _, err := parseRFCDateValue(item, time.UTC)
			if err != nil {
				return nil, err
			}
			dates = append(dates, t)
		} else {
			loc := tz
			if loc == nil {
				loc = defaultLoc
			}
			t, _, _, err := parseRFCDateValue(item, loc)
			if err != nil {
				return nil, err
			}
			dates = append(dates, t)
		}
	}
	return dates, nil
}

// parseExDateLine parses a single RFC 5545 EXDATE line (PHP equivalent: RfcParser::parseExDate).
func parseExDateLine(line string, defaultLoc *time.Location, maxDates int) ([]time.Time, error) {
	prop, err := parseRFCLine(line, "")
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(prop.name, "EXDATE") {
		return nil, fmt.Errorf("%w: expected EXDATE property, got %q", ErrInvalidRFC, prop.name)
	}

	var tz *time.Location
	for name, val := range prop.params {
		switch strings.ToUpper(name) {
		case "VALUE":
			// Ignored to match PHP RfcParser::parseExDate.
		case "TZID":
			loc, err := ParseTimeZone(val)
			if err != nil {
				return nil, err
			}
			tz = loc
		default:
			return nil, fmt.Errorf("%w: unknown property parameter %q", ErrInvalidRFC, name)
		}
	}

	if strings.Count(prop.value, ",")+1 > maxDates {
		return nil, fmt.Errorf("%w: EXDATE count exceeds max %d", ErrLimitExceeded, maxDates)
	}
	rawDates := strings.Split(prop.value, ",")

	dates := make([]time.Time, 0, len(rawDates))
	for _, item := range rawDates {
		item = strings.TrimSpace(item)
		hasZ := strings.ContainsAny(item, "Zz")
		if hasZ {
			if tz != nil {
				return nil, fmt.Errorf("%w: EXDATE TZID must not be applied when time is in UTC", ErrInvalidRFC)
			}
			t, _, _, err := parseRFCDateValue(item, time.UTC)
			if err != nil {
				return nil, err
			}
			dates = append(dates, t)
		} else {
			loc := tz
			if loc == nil {
				loc = defaultLoc
			}
			t, _, _, err := parseRFCDateValue(item, loc)
			if err != nil {
				return nil, err
			}
			dates = append(dates, t)
		}
	}
	return dates, nil
}

// Parse parses an RFC 5545 recurrence rule string (optionally preceded by a
// DTSTART line) into an immutable [*RRule].
//
// PHP equivalent: new RRule($string, $dtstart).
func Parse(input string, opts ...Option) (*RRule, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}
	parts, _, err := parseRRuleString(input, cfg)
	if err != nil {
		return nil, err
	}
	// Clear hasDTStartOpt because it was already applied during string parsing.
	cfg.hasDTStartOpt = false
	return newRRule(parts, cfg)
}

// ParseRFC parses an RFC 5545 recurrence string and returns either an [*RRule]
// or an [*RSet] depending on the properties present (multiple RRULEs or any
// EXDATE, RDATE, or EXRULE returns an [*RSet]; otherwise an [*RRule]).
//
// PHP equivalent: RRule::createFromRfcString($string, false).
func ParseRFC(input string, opts ...Option) (Recurrence, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}
	if err := validateRawInput(input, cfg.limits); err != nil {
		return nil, err
	}

	upper := strings.ToUpper(input)
	nbRRule := strings.Count(upper, "RRULE")
	isSet := false
	if nbRRule > 1 {
		isSet = true
	} else if nbRRule == 1 {
		if strings.Contains(upper, "EXDATE") || strings.Contains(upper, "RDATE") || strings.Contains(upper, "EXRULE") {
			isSet = true
		}
	}

	if isSet {
		return ParseSet(input, opts...)
	}
	return Parse(input, opts...)
}

// ParseRFCAsSet parses an RFC 5545 recurrence string and always returns an [*RSet].
//
// PHP equivalent: RRule::createFromRfcString($string, true).
func ParseRFCAsSet(input string, opts ...Option) (*RSet, error) {
	return ParseSet(input, opts...)
}

// NewFromMap constructs an immutable [*RRule] from an untyped map of RFC 5545
// parts (case-insensitive keys, string or numeric FREQ, comma-separated strings
// or slices for BYxxx parts, and time.Time, string, or Unix integer timestamps
// for DTSTART and UNTIL).
//
// PHP equivalent: new RRule(array $parts).
func NewFromMap(raw map[string]any, opts ...Option) (*RRule, error) {
	cfg, err := buildConfig(opts)
	if err != nil {
		return nil, err
	}
	if cfg.hasDTStartOpt {
		return nil, fmt.Errorf("%w: WithDTStart has no effect when constructing from a map", ErrInvalidRule)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty parts map", ErrInvalidRule)
	}
	if len(raw) > maxMapPartsKeys {
		return nil, fmt.Errorf("%w: parts map has %d keys, max %d", ErrLimitExceeded, len(raw), maxMapPartsKeys)
	}

	var parts RuleParts
	for k, v := range raw {
		if len(k) > 64 {
			return nil, fmt.Errorf("%w: parameter key length %d exceeds max 64", ErrInvalidRule, len(k))
		}
		key := strings.ToUpper(strings.TrimSpace(k))
		if v == nil {
			if key == "WKST" {
				return nil, fmt.Errorf("%w: WKST cannot be nil", ErrInvalidRule)
			}
			continue
		}
		switch key {
		case "DTSTART":
			t, err := parseAnyDate(v, cfg.defaultLoc)
			if err != nil {
				return nil, err
			}
			parts.DTStart = &t
		case "UNTIL":
			t, err := parseAnyDate(v, cfg.defaultLoc)
			if err != nil {
				return nil, err
			}
			parts.Until = &t
		case "FREQ":
			freq, err := parseAnyFreq(v)
			if err != nil {
				return nil, err
			}
			parts.Freq = freq
		case "INTERVAL":
			n, err := parseAnyInt(v)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%w: INTERVAL must be a positive integer", ErrInvalidRule)
			}
			parts.Interval = n
		case "COUNT":
			n, err := parseAnyInt(v)
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%w: COUNT must be a positive integer", ErrInvalidRule)
			}
			parts.Count = n
		case "WKST":
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("%w: WKST must be a weekday string", ErrInvalidRule)
			}
			if len(s) > 16 {
				return nil, fmt.Errorf("%w: WKST length %d exceeds max 16", ErrInvalidRule, len(s))
			}
			wd, err := ParseWeekday(s)
			if err != nil {
				return nil, err
			}
			parts.Wkst = wd
		case "BYDAY":
			items, err := parseAnyStringList(v, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			if len(items) > 0 {
				out := make([]NthWeekday, 0, len(items))
				for _, item := range items {
					nw, err := ParseNthWeekday(item)
					if err != nil {
						return nil, err
					}
					out = append(out, nw)
				}
				parts.ByDay = out
			}
		case "BYMONTHDAY":
			vals, err := parseAnyIntList(v, -31, 31, true, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByMonthDay = vals
		case "BYYEARDAY":
			vals, err := parseAnyIntList(v, -366, 366, true, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByYearDay = vals
		case "BYWEEKNO":
			vals, err := parseAnyIntList(v, -53, 53, true, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByWeekNo = vals
		case "BYMONTH":
			vals, err := parseAnyIntList(v, 1, 12, false, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByMonth = vals
		case "BYSETPOS":
			vals, err := parseAnyIntList(v, -366, 366, true, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.BySetPos = vals
		case "BYHOUR":
			vals, err := parseAnyIntList(v, 0, 23, false, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByHour = vals
		case "BYMINUTE":
			vals, err := parseAnyIntList(v, 0, 59, false, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.ByMinute = vals
		case "BYSECOND":
			vals, err := parseAnyIntList(v, 0, 60, false, cfg.limits.MaxPartValues, cfg.limits.MaxInputLength)
			if err != nil {
				return nil, err
			}
			parts.BySecond = vals
		default:
			return nil, fmt.Errorf("%w: unsupported parameter %q", ErrInvalidRule, key)
		}
	}

	return newRRule(parts, cfg)
}

func parseAnyDate(v any, defaultLoc *time.Location) (time.Time, error) {
	switch x := v.(type) {
	case time.Time:
		return NormalizeTime(x), nil
	case *time.Time:
		if x == nil {
			return time.Time{}, fmt.Errorf("%w: nil time", ErrInvalidDate)
		}
		return NormalizeTime(*x), nil
	case string:
		return ParseDate(x, defaultLoc)
	case int:
		ts := int64(x)
		if ts < minUnixYear1 || ts > maxUnixYear9999 {
			return time.Time{}, fmt.Errorf("%w: timestamp %d out of supported year range", ErrInvalidDate, ts)
		}
		return time.Unix(ts, 0).UTC(), nil
	case int64:
		if x < minUnixYear1 || x > maxUnixYear9999 {
			return time.Time{}, fmt.Errorf("%w: timestamp %d out of supported year range", ErrInvalidDate, x)
		}
		return time.Unix(x, 0).UTC(), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Trunc(x) != x {
			return time.Time{}, fmt.Errorf("%w: non-integer timestamp", ErrInvalidDate)
		}
		if x < float64(minUnixYear1) || x > float64(maxUnixYear9999) {
			return time.Time{}, fmt.Errorf("%w: timestamp out of supported year range", ErrInvalidDate)
		}
		return time.Unix(int64(x), 0).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("%w: unsupported date type %T", ErrInvalidDate, v)
	}
}

func parseAnyFreq(v any) (Frequency, error) {
	switch x := v.(type) {
	case Frequency:
		if !x.Valid() {
			return 0, fmt.Errorf("%w: invalid FREQ %d", ErrInvalidRule, x)
		}
		return x, nil
	case string:
		if len(x) > 32 {
			return 0, fmt.Errorf("%w: FREQ string length %d exceeds max 32", ErrInvalidRule, len(x))
		}
		return ParseFrequency(x)
	case int:
		f := Frequency(x)
		if !f.Valid() {
			return 0, fmt.Errorf("%w: invalid FREQ %d", ErrInvalidRule, x)
		}
		return f, nil
	case int64:
		if x < int64(Yearly) || x > int64(Secondly) {
			return 0, fmt.Errorf("%w: invalid FREQ %d", ErrInvalidRule, x)
		}
		return Frequency(x), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Trunc(x) != x || x < float64(Yearly) || x > float64(Secondly) {
			return 0, fmt.Errorf("%w: invalid FREQ", ErrInvalidRule)
		}
		return Frequency(int(x)), nil
	default:
		return 0, fmt.Errorf("%w: unsupported FREQ type %T", ErrInvalidRule, v)
	}
}

func parseAnyInt(v any) (int, error) {
	switch x := v.(type) {
	case int:
		return x, nil
	case int64:
		if x < int64(math.MinInt) || x > int64(math.MaxInt) {
			return 0, fmt.Errorf("integer %d out of range", x)
		}
		return int(x), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || math.Trunc(x) != x || x < float64(math.MinInt32) || x > float64(math.MaxInt32) {
			return 0, fmt.Errorf("invalid integer float64")
		}
		return int(x), nil
	case string:
		return parseStrictInt(x)
	default:
		return 0, fmt.Errorf("unsupported integer type %T", v)
	}
}

func parseAnyStringList(v any, maxItems, maxBytes int) ([]string, error) {
	switch x := v.(type) {
	case string:
		if len(x) > maxBytes {
			return nil, fmt.Errorf("%w: list string length %d exceeds max %d", ErrLimitExceeded, len(x), maxBytes)
		}
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		if strings.Count(x, ",")+1 > maxItems {
			return nil, fmt.Errorf("%w: list items exceed max %d", ErrLimitExceeded, maxItems)
		}
		return strings.Split(x, ","), nil
	case []string:
		if len(x) > maxItems {
			return nil, fmt.Errorf("%w: list has %d items, max %d", ErrLimitExceeded, len(x), maxItems)
		}
		for _, s := range x {
			if len(s) > maxBytes {
				return nil, fmt.Errorf("%w: list element length %d exceeds max %d", ErrLimitExceeded, len(s), maxBytes)
			}
		}
		return x, nil
	case []any:
		if len(x) > maxItems {
			return nil, fmt.Errorf("%w: list has %d items, max %d", ErrLimitExceeded, len(x), maxItems)
		}
		out := make([]string, 0, len(x))
		for _, elem := range x {
			s, ok := elem.(string)
			if !ok {
				return nil, fmt.Errorf("%w: expected string element, got %T", ErrInvalidRule, elem)
			}
			if len(s) > maxBytes {
				return nil, fmt.Errorf("%w: list element length %d exceeds max %d", ErrLimitExceeded, len(s), maxBytes)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: unsupported list type %T", ErrInvalidRule, v)
	}
}

func parseAnyIntList(v any, minVal, maxVal int, forbidZero bool, maxItems, maxBytes int) ([]int, error) {
	switch x := v.(type) {
	case string:
		if len(x) > maxBytes {
			return nil, fmt.Errorf("%w: list string length %d exceeds max %d", ErrLimitExceeded, len(x), maxBytes)
		}
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		vals, err := parseIntList(x, minVal, maxVal, forbidZero, maxItems)
		if err != nil {
			if errors.Is(err, ErrLimitExceeded) {
				return nil, err
			}
			return nil, fmt.Errorf("%w: %v", ErrInvalidRule, err)
		}
		return vals, nil
	case int, int64, float64:
		n, err := parseAnyInt(x)
		if err != nil || (forbidZero && n == 0) || n < minVal || n > maxVal {
			return nil, fmt.Errorf("%w: integer value of type %T out of range [%d, %d]", ErrInvalidRule, x, minVal, maxVal)
		}
		return []int{n}, nil
	case []int:
		if len(x) > maxItems {
			return nil, fmt.Errorf("%w: list has %d items, max %d", ErrLimitExceeded, len(x), maxItems)
		}
		for _, n := range x {
			if (forbidZero && n == 0) || n < minVal || n > maxVal {
				return nil, fmt.Errorf("%w: value %d out of range [%d, %d]", ErrInvalidRule, n, minVal, maxVal)
			}
		}
		return x, nil
	case []any:
		if len(x) > maxItems {
			return nil, fmt.Errorf("%w: list has %d items, max %d", ErrLimitExceeded, len(x), maxItems)
		}
		if len(x) == 0 {
			return nil, nil
		}
		out := make([]int, 0, len(x))
		for _, elem := range x {
			n, err := parseAnyInt(elem)
			if err != nil || (forbidZero && n == 0) || n < minVal || n > maxVal {
				return nil, fmt.Errorf("%w: invalid element of type %T (expected integer in [%d, %d])", ErrInvalidRule, elem, minVal, maxVal)
			}
			out = append(out, n)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%w: unsupported int list type %T", ErrInvalidRule, v)
	}
}
