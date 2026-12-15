// Ported from rlanvin/php-rrule v3.0.0 (93a083db12dcb6f58e4840392a22e158ce96f1ff)
// Source: https://github.com/rlanvin/php-rrule
// Licence: MIT (see NOTICE).

package rrule

import (
	"fmt"
	"strings"
	"time"
)

// NormalizeTime truncates sub-second precision from t without altering its
// instant or timezone offset (preserving distinct fall-back DST instants),
// matching RFC 5545 second granularity and PHP's RRule::parseDate().
func NormalizeTime(t time.Time) time.Time {
	if t.Location() == nil {
		t = t.In(time.UTC)
	}
	t = t.Round(0)
	if ns := t.Nanosecond(); ns != 0 {
		t = t.Add(-time.Duration(ns))
	}
	return t
}

// localWallTime builds a wall-clock time in loc. When the requested wall-clock
// time falls inside a spring-forward DST gap or dateline jump, it advances
// forward across the gap consistently across both negative and positive UTC
// offsets, matching PHP's DateTime::setTime and RFC 5545 / rlanvin/php-rrule.
//
// The second return value reports the forward shift applied (a DST
// spring-forward gap or 1s for leap second 60), or 0 if unshifted.
func localWallTime(year int, month time.Month, day, hour, minute, second int, loc *time.Location) (time.Time, time.Duration) {
	if loc == nil {
		loc = time.UTC
	}
	var shift time.Duration
	if second >= 60 {
		shift = time.Duration(second-59) * time.Second
	}
	t := time.Date(year, month, day, hour, minute, second, 0, loc)
	if loc == time.UTC {
		return t, shift
	}
	wantWall := time.Date(year, month, day, hour, minute, second, 0, time.UTC)
	gotWall := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	if !gotWall.Equal(wantWall) {
		if gap := wantWall.Sub(gotWall); gap > 0 {
			return t.Add(gap), shift + gap
		}
		if gap := gotWall.Sub(wantWall); gap > 0 {
			return t, shift + gap
		}
	}
	return t, shift
}

// ParseTimeZone resolves an IANA timezone name, a Windows timezone name (via
// the CLDR mapping shipped by rlanvin/php-rrule), "UTC"/"GMT"/"Z", or a fixed
// UTC offset (such as "+02:00" or "-0500") into a [*time.Location].
//
// Input length and characters are validated before calling [time.LoadLocation]
// to prevent path traversal and oversized lookups.
//
// PHP equivalent: RfcParser::parseTimeZone($tzid).
func ParseTimeZone(tzid string) (*time.Location, error) {
	if len(tzid) > MaxTimezoneLength {
		return nil, fmt.Errorf("%w: timezone length %d exceeds %d", ErrInvalidTimezone, len(tzid), MaxTimezoneLength)
	}
	tzid = strings.TrimSpace(tzid)
	if tzid == "" {
		return nil, fmt.Errorf("%w: empty timezone", ErrInvalidTimezone)
	}
	if strings.ContainsRune(tzid, 0) || strings.Contains(tzid, "..") || strings.ContainsRune(tzid, '\\') || strings.HasPrefix(tzid, "/") {
		return nil, fmt.Errorf("%w: illegal timezone %q", ErrInvalidTimezone, tzid)
	}
	for i := 0; i < len(tzid); i++ {
		b := tzid[i]
		if b < 0x20 || b == 0x7f {
			return nil, fmt.Errorf("%w: control character in timezone %q", ErrInvalidTimezone, tzid)
		}
	}

	if mapped, ok := windowsTimeZones[tzid]; ok {
		tzid = mapped
	}

	switch tzid {
	case "Z", "UTC", "GMT", "Etc/UTC", "Etc/GMT":
		return time.UTC, nil
	}

	if loc, ok := parseFixedOffsetZone(tzid); ok {
		return loc, nil
	}

	loc, err := time.LoadLocation(tzid)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %v", ErrInvalidTimezone, tzid, err)
	}
	return loc, nil
}

func parseFixedOffsetZone(s string) (*time.Location, bool) {
	if len(s) != 5 && len(s) != 6 {
		return nil, false
	}
	if s[0] != '+' && s[0] != '-' {
		return nil, false
	}
	var hhStr, mmStr string
	if len(s) == 6 {
		if s[3] != ':' {
			return nil, false
		}
		hhStr, mmStr = s[1:3], s[4:6]
	} else {
		hhStr, mmStr = s[1:3], s[3:5]
	}
	hh, ok1 := parseTwoDigits(hhStr)
	mm, ok2 := parseTwoDigits(mmStr)
	if !ok1 || !ok2 || hh > 23 || mm > 59 {
		return nil, false
	}
	sign := 1
	if s[0] == '-' {
		sign = -1
	}
	offset := sign * (hh*3600 + mm*60)
	name := fmt.Sprintf("%c%02d:%02d", s[0], hh, mm)
	return time.FixedZone(name, offset), true
}

func parseTwoDigits(s string) (int, bool) {
	if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
		return 0, false
	}
	return int(s[0]-'0')*10 + int(s[1]-'0'), true
}

// parseRFCDateValue parses an RFC 5545 DATE or DATE-TIME value:
//   - YYYYMMDD
//   - YYYYMMDDTHHMMSS
//   - YYYYMMDDTHHMMSSZ
//
// It returns the parsed time, whether it had a time component, whether it was
// UTC (trailing Z), and any error.
func parseRFCDateValue(val string, loc *time.Location) (time.Time, bool, bool, error) {
	if loc == nil {
		loc = time.UTC
	}
	switch len(val) {
	case 8:
		y, m, d, ok := parseYYYYMMDD(val)
		if !ok {
			return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC date %q", ErrInvalidDate, val)
		}
		t, _ := localWallTime(y, time.Month(m), d, 0, 0, 0, loc)
		return t, false, false, nil
	case 15:
		if val[8] != 'T' && val[8] != 't' {
			return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC date-time %q", ErrInvalidDate, val)
		}
		y, m, d, ok1 := parseYYYYMMDD(val[:8])
		hh, mm, ss, ok2 := parseHHMMSS(val[9:15])
		if !ok1 || !ok2 {
			return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC date-time %q", ErrInvalidDate, val)
		}
		t, _ := localWallTime(y, time.Month(m), d, hh, mm, ss, loc)
		return t, true, false, nil
	case 16:
		if (val[8] != 'T' && val[8] != 't') || (val[15] != 'Z' && val[15] != 'z') {
			return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC UTC date-time %q", ErrInvalidDate, val)
		}
		y, m, d, ok1 := parseYYYYMMDD(val[:8])
		hh, mm, ss, ok2 := parseHHMMSS(val[9:15])
		if !ok1 || !ok2 {
			return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC UTC date-time %q", ErrInvalidDate, val)
		}
		return time.Date(y, time.Month(m), d, hh, mm, ss, 0, time.UTC), true, true, nil
	default:
		return time.Time{}, false, false, fmt.Errorf("%w: invalid RFC date or date-time %q", ErrInvalidDate, val)
	}
}

func parseYYYYMMDD(s string) (int, int, int, bool) {
	if len(s) != 8 {
		return 0, 0, 0, false
	}
	for i := 0; i < 8; i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, 0, 0, false
		}
	}
	y := int(s[0]-'0')*1000 + int(s[1]-'0')*100 + int(s[2]-'0')*10 + int(s[3]-'0')
	m := int(s[4]-'0')*10 + int(s[5]-'0')
	d := int(s[6]-'0')*10 + int(s[7]-'0')
	if y < 1 || m < 1 || m > 12 || d < 1 || d > daysInMonth(y, m) {
		return 0, 0, 0, false
	}
	return y, m, d, true
}

func parseHHMMSS(s string) (int, int, int, bool) {
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, 0, 0, false
		}
	}
	hh := int(s[0]-'0')*10 + int(s[1]-'0')
	mm := int(s[2]-'0')*10 + int(s[3]-'0')
	ss := int(s[4]-'0')*10 + int(s[5]-'0')
	if hh > 23 || mm > 59 || ss > 60 {
		return 0, 0, 0, false
	}
	return hh, mm, ss, true
}

// ParseDate parses common date/time string formats (RFC 5545 basic formats,
// RFC 3339, ISO 8601, RFC 1123Z, and "YYYY-MM-DD[ HH:MM:SS]") into a
// second-precision [time.Time]. When the string has no timezone, defaultLoc is
// used (or [time.UTC] if nil).
//
// PHP equivalent: RRule::parseDate($date).
func ParseDate(input string, defaultLoc *time.Location) (time.Time, error) {
	if len(input) > 128 {
		return time.Time{}, fmt.Errorf("%w: date input length %d exceeds max 128", ErrInvalidDate, len(input))
	}
	s := strings.TrimSpace(input)
	if s == "" {
		return time.Time{}, fmt.Errorf("%w: empty date", ErrInvalidDate)
	}
	if defaultLoc == nil {
		defaultLoc = time.UTC
	}

	if t, _, _, err := parseRFCDateValue(s, defaultLoc); err == nil {
		return NormalizeTime(t), nil
	}

	// Layouts that include an explicit timezone/offset.
	tzLayouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05.999999999-0700",
		"2006-01-02T15:04:05-0700",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 MST",
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
	}
	for _, layout := range tzLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return NormalizeTime(t), nil
		}
	}

	// Floating layouts without timezone.
	localLayouts := []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range localLayouts {
		if u, err := time.Parse(layout, s); err == nil {
			t, _ := localWallTime(u.Year(), u.Month(), u.Day(), u.Hour(), u.Minute(), u.Second(), defaultLoc)
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("%w: failed to parse %q", ErrInvalidDate, input)
}

func isLeapYear(year int) bool {
	if year%4 != 0 {
		return false
	}
	if year%100 != 0 {
		return true
	}
	return year%400 == 0
}

func daysInMonth(year, month int) int {
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		return 31
	case 4, 6, 9, 11:
		return 30
	case 2:
		if isLeapYear(year) {
			return 29
		}
		return 28
	default:
		return 0
	}
}

func pymod(a, b int) int {
	x := a % b
	if x*b < 0 {
		return x + b
	}
	return x
}

func timezoneName(loc *time.Location) string {
	if loc == nil {
		return "UTC"
	}
	return loc.String()
}
