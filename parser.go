package rrule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type rfcProperty struct {
	name   string
	params map[string]string
	value  string
}

func validateRawInput(input string, limits Limits) error {
	if len(input) > limits.MaxInputLength {
		return fmt.Errorf("%w: input length %d exceeds max %d", ErrLimitExceeded, len(input), limits.MaxInputLength)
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
			if err := parseRRuleValue(prop.value, &parts, dtKind, cfg); err != nil {
				return RuleParts{}, dtstartNone, err
			}

		default:
			return RuleParts{}, dtstartNone, fmt.Errorf("%w: %q", ErrUnsupportedProperty, prop.name)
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
	pairs := strings.Split(raw, ";")
	if len(pairs) > cfg.limits.MaxPartValues {
		return fmt.Errorf("%w: RRULE has %d parts, max %d", ErrLimitExceeded, len(pairs), cfg.limits.MaxPartValues)
	}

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
				return fmt.Errorf("%w: BYSECOND: %v", ErrInvalidRule, err)
			}
			parts.BySecond = vals

		case "BYMINUTE":
			vals, err := parseIntList(val, 0, 59, false, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYMINUTE: %v", ErrInvalidRule, err)
			}
			parts.ByMinute = vals

		case "BYHOUR":
			vals, err := parseIntList(val, 0, 23, false, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYHOUR: %v", ErrInvalidRule, err)
			}
			parts.ByHour = vals

		case "BYDAY":
			items := strings.Split(val, ",")
			if len(items) > cfg.limits.MaxPartValues {
				return fmt.Errorf("%w: BYDAY has %d entries, max %d", ErrLimitExceeded, len(items), cfg.limits.MaxPartValues)
			}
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
				return fmt.Errorf("%w: BYMONTHDAY: %v", ErrInvalidRule, err)
			}
			parts.ByMonthDay = vals

		case "BYYEARDAY":
			vals, err := parseIntList(val, -366, 366, true, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYYEARDAY: %v", ErrInvalidRule, err)
			}
			parts.ByYearDay = vals

		case "BYWEEKNO":
			vals, err := parseIntList(val, -53, 53, true, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYWEEKNO: %v", ErrInvalidRule, err)
			}
			parts.ByWeekNo = vals

		case "BYMONTH":
			vals, err := parseIntList(val, 1, 12, false, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYMONTH: %v", ErrInvalidRule, err)
			}
			parts.ByMonth = vals

		case "BYSETPOS":
			vals, err := parseIntList(val, -366, 366, true, cfg.limits.MaxPartValues)
			if err != nil {
				return fmt.Errorf("%w: BYSETPOS: %v", ErrInvalidRule, err)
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

func parseStrictInt(s string) (int, error) {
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
	items := strings.Split(raw, ",")
	if len(items) > maxItems {
		return nil, fmt.Errorf("%w: list has %d values, max %d", ErrLimitExceeded, len(items), maxItems)
	}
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

	rawDates := strings.Split(prop.value, ",")
	if len(rawDates) > maxDates {
		return nil, fmt.Errorf("%w: RDATE count %d exceeds max %d", ErrLimitExceeded, len(rawDates), maxDates)
	}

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

	rawDates := strings.Split(prop.value, ",")
	if len(rawDates) > maxDates {
		return nil, fmt.Errorf("%w: EXDATE count %d exceeds max %d", ErrLimitExceeded, len(rawDates), maxDates)
	}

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
