package rrule_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

type caseBundle struct {
	Cases []json.RawMessage `json:"cases"`
}

type fixtureBundle struct {
	Group string        `json:"group"`
	Cases []fixtureItem `json:"cases"`
}

type fixtureItem struct {
	ID  string          `json:"id"`
	Out json.RawMessage `json:"out"`
}

type commonOut struct {
	OK          bool           `json:"ok"`
	ErrorClass  string         `json:"error_class"`
	RFCString   string         `json:"rfc_string"`
	RFCNoTZ     string         `json:"rfc_string_no_tz"`
	IsFinite    *bool          `json:"is_finite"`
	IsInfinite  *bool          `json:"is_infinite"`
	Occurrences []string       `json:"occurrences"`
	Occurrence  *string        `json:"occurrence"`
	Occurs      *bool          `json:"occurs"`
	Exists      *bool          `json:"exists"`
	Count       *int           `json:"count"`
	Kind        string         `json:"kind"`
	Formatted   string         `json:"formatted"`
	Timestamp   *int64         `json:"timestamp"`
	Text        string         `json:"text"`
	RRuleCount  *int           `json:"rrule_count"`
	ExRuleCount *int           `json:"exrule_count"`
	RDateCount  *int           `json:"rdate_count"`
	ExDateCount *int           `json:"exdate_count"`
	Rule        map[string]any `json:"rule"`
}

func loadConformancePair(t *testing.T, group string) ([]map[string]any, map[string]commonOut) {
	t.Helper()
	caseBytes, err := os.ReadFile(filepath.Join("testdata", "conformance", "cases", group+".json"))
	if err != nil {
		t.Fatalf("read cases %s: %v", group, err)
	}
	fixBytes, err := os.ReadFile(filepath.Join("testdata", "conformance", "fixtures", group+".json"))
	if err != nil {
		t.Fatalf("read fixtures %s: %v", group, err)
	}

	var cb caseBundle
	if err := json.Unmarshal(caseBytes, &cb); err != nil {
		t.Fatalf("unmarshal cases %s: %v", group, err)
	}
	var fb fixtureBundle
	if err := json.Unmarshal(fixBytes, &fb); err != nil {
		t.Fatalf("unmarshal fixtures %s: %v", group, err)
	}

	cases := make([]map[string]any, 0, len(cb.Cases))
	seenCases := make(map[string]struct{}, len(cb.Cases))
	for _, raw := range cb.Cases {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("unmarshal case in %s: %v", group, err)
		}
		id, ok := m["id"].(string)
		if !ok || id == "" {
			t.Fatalf("%s: case missing non-empty id", group)
		}
		if _, dup := seenCases[id]; dup {
			t.Fatalf("%s: duplicate case id %q", group, id)
		}
		seenCases[id] = struct{}{}
		cases = append(cases, m)
	}

	outs := make(map[string]commonOut, len(fb.Cases))
	for _, item := range fb.Cases {
		if item.ID == "" {
			t.Fatalf("%s: fixture missing id", group)
		}
		if _, dup := outs[item.ID]; dup {
			t.Fatalf("%s: duplicate fixture id %q", group, item.ID)
		}
		var out commonOut
		if err := json.Unmarshal(item.Out, &out); err != nil {
			t.Fatalf("unmarshal fixture out %s#%s: %v", group, item.ID, err)
		}
		outs[item.ID] = out
	}
	for id := range seenCases {
		if _, ok := outs[id]; !ok {
			t.Fatalf("%s: missing fixture for case id %q", group, id)
		}
	}
	for id := range outs {
		if _, ok := seenCases[id]; !ok {
			t.Fatalf("%s: extra fixture without matching case id %q", group, id)
		}
	}
	return cases, outs
}

func parseFixtureDate(t *testing.T, spec any) (time.Time, error) {
	t.Helper()
	switch v := spec.(type) {
	case string:
		return rrule.ParseDate(v, time.UTC)
	case float64:
		if v != float64(int64(v)) {
			return time.Time{}, fmt.Errorf("non-int timestamp %v", v)
		}
		return time.Unix(int64(v), 0).UTC(), nil
	case map[string]any:
		dtStr, _ := v["datetime"].(string)
		loc := time.UTC
		if tzName, ok := v["tz"].(string); ok && tzName != "" {
			var err error
			loc, err = rrule.ParseTimeZone(tzName)
			if err != nil {
				return time.Time{}, err
			}
		}
		return rrule.ParseDate(dtStr, loc)
	default:
		return time.Time{}, fmt.Errorf("unsupported date spec %T", spec)
	}
}

func hydrateFixtureParts(t *testing.T, raw map[string]any) (map[string]any, error) {
	t.Helper()
	out := make(map[string]any, len(raw))
	for k, v := range raw {
		switch k {
		case "DTSTART", "dtstart", "UNTIL", "until":
			if v == nil {
				out[k] = nil
				continue
			}
			dt, err := parseFixtureDate(t, v)
			if err != nil {
				return nil, err
			}
			out[k] = dt
		default:
			out[k] = v
		}
	}
	return out, nil
}

func buildFixtureRRule(t *testing.T, c map[string]any) (*rrule.RRule, error) {
	t.Helper()
	if inp, ok := c["input"]; ok {
		s, _ := inp.(string)
		var opts []rrule.Option
		if dtRaw, hasDT := c["dtstart"]; hasDT && dtRaw != nil {
			dt, err := parseFixtureDate(t, dtRaw)
			if err != nil {
				return nil, err
			}
			if str, isStr := dtRaw.(string); isStr {
				if len(str) == 10 {
					opts = append(opts, rrule.WithDTStartDate(dt))
				} else {
					opts = append(opts, rrule.WithDTStartLocalTime(dt))
				}
			} else {
				opts = append(opts, rrule.WithDTStart(dt))
			}
		}
		return rrule.Parse(s, opts...)
	}
	partsRaw, _ := c["parts"].(map[string]any)
	hydrated, err := hydrateFixtureParts(t, partsRaw)
	if err != nil {
		return nil, err
	}
	return rrule.NewFromMap(hydrated)
}

func buildFixtureRSet(t *testing.T, c map[string]any) (*rrule.RSet, error) {
	t.Helper()
	var set *rrule.RSet
	var err error
	if inp, ok := c["input"]; ok {
		s, _ := inp.(string)
		var opts []rrule.Option
		if dtRaw, hasDT := c["dtstart"]; hasDT && dtRaw != nil {
			dt, err := parseFixtureDate(t, dtRaw)
			if err != nil {
				return nil, err
			}
			opts = append(opts, rrule.WithDTStart(dt))
		}
		set, err = rrule.ParseSet(s, opts...)
		if err != nil {
			return nil, err
		}
	} else {
		set, err = rrule.NewSet()
		if err != nil {
			return nil, err
		}
	}

	steps, _ := c["steps"].([]any)
	for _, rawStep := range steps {
		step, _ := rawStep.(map[string]any)
		action, _ := step["action"].(string)
		switch action {
		case "add_rrule":
			r, err := buildFixtureRRule(t, step)
			if err != nil {
				return nil, err
			}
			if err := set.AddRRule(r); err != nil {
				return nil, err
			}
		case "add_exrule":
			r, err := buildFixtureRRule(t, step)
			if err != nil {
				return nil, err
			}
			if err := set.AddExRule(r); err != nil {
				return nil, err
			}
		case "add_nested_rset":
			nestedSpec, _ := step["rset"].(map[string]any)
			nested, err := buildFixtureRSet(t, nestedSpec)
			if err != nil {
				return nil, err
			}
			if err := set.AddRRule(nested); err != nil {
				return nil, err
			}
		case "add_nested_exset":
			nestedSpec, _ := step["rset"].(map[string]any)
			nested, err := buildFixtureRSet(t, nestedSpec)
			if err != nil {
				return nil, err
			}
			if err := set.AddExRule(nested); err != nil {
				return nil, err
			}
		case "add_date":
			d, err := parseFixtureDate(t, step["date"])
			if err != nil {
				return nil, err
			}
			if err := set.AddDate(d); err != nil {
				return nil, err
			}
		case "remove_date":
			d, err := parseFixtureDate(t, step["date"])
			if err != nil {
				return nil, err
			}
			set.RemoveDate(d)
		case "clear_dates":
			set.ClearDates()
		case "add_exdate":
			d, err := parseFixtureDate(t, step["date"])
			if err != nil {
				return nil, err
			}
			if err := set.AddExDate(d); err != nil {
				return nil, err
			}
		case "remove_exdate":
			d, err := parseFixtureDate(t, step["date"])
			if err != nil {
				return nil, err
			}
			set.RemoveExDate(d)
		case "clear_exdates":
			set.ClearExDates()
		default:
			t.Fatalf("unknown RSet step action %q", action)
		}
	}
	return set, nil
}

func formatPHPTime(tm time.Time) string {
	return tm.Format("2006-01-02T15:04:05-07:00")
}

func assertPHPTimeSlice(t *testing.T, id string, got []time.Time, want []string) {
	t.Helper()
	if len(got) != len(want) {
		gotStrs := make([]string, len(got))
		for i, g := range got {
			gotStrs[i] = formatPHPTime(g)
		}
		t.Fatalf("%s: count mismatch: got %d %v, want %d %v", id, len(got), gotStrs, len(want), want)
	}
	for i := range got {
		g := formatPHPTime(got[i])
		if g != want[i] {
			t.Errorf("%s: occ[%d] = %q, want %q", id, i, g, want[i])
		}
	}
}

func optInt(m map[string]any, key string) int {
	if v, ok := m[key]; ok && v != nil {
		if f, ok := v.(float64); ok {
			return int(f)
		}
	}
	return 0
}

func runConformanceQuery(t *testing.T, id string, target rrule.Recurrence, q map[string]any, exp commonOut) {
	t.Helper()
	method, _ := q["method"].(string)
	switch method {
	case "get_occurrences":
		got, err := target.Occurrences(optInt(q, "limit"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error (%s), got %v", id, exp.ErrorClass, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertPHPTimeSlice(t, id, got, exp.Occurrences)

	case "get_occurrences_between":
		var bPtr, ePtr *time.Time
		if raw, ok := q["begin"]; ok && raw != nil {
			b, err := parseFixtureDate(t, raw)
			if err != nil {
				t.Fatalf("%s: parse begin: %v", id, err)
			}
			bPtr = &b
		}
		if raw, ok := q["end"]; ok && raw != nil {
			e, err := parseFixtureDate(t, raw)
			if err != nil {
				t.Fatalf("%s: parse end: %v", id, err)
			}
			ePtr = &e
		}
		got, err := target.OccurrencesBetween(bPtr, ePtr, optInt(q, "limit"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error (%s), got %v", id, exp.ErrorClass, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertPHPTimeSlice(t, id, got, exp.Occurrences)

	case "get_occurrences_after":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		inc, _ := q["inclusive"].(bool)
		got, err := target.OccurrencesAfter(d, inc, optInt(q, "limit"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v", id, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertPHPTimeSlice(t, id, got, exp.Occurrences)

	case "get_nth_occurrence_after":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		got, ok, err := target.NthOccurrenceAfter(d, optInt(q, "index"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v %v", id, got, ok)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertNullableTime(t, id, got, ok, exp.Occurrence)

	case "get_occurrences_before":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		inc, _ := q["inclusive"].(bool)
		got, err := target.OccurrencesBefore(d, inc, optInt(q, "limit"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v", id, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertPHPTimeSlice(t, id, got, exp.Occurrences)

	case "get_nth_occurrence_before":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		got, ok, err := target.NthOccurrenceBefore(d, optInt(q, "index"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v %v", id, got, ok)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertNullableTime(t, id, got, ok, exp.Occurrence)

	case "get_nth_occurrence_from":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		got, ok, err := target.NthOccurrenceFrom(d, optInt(q, "index"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v %v", id, got, ok)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", id, err)
		}
		assertNullableTime(t, id, got, ok, exp.Occurrence)

	case "occurs_at":
		d, err := parseFixtureDate(t, q["date"])
		if err != nil {
			t.Fatalf("%s: parse date: %v", id, err)
		}
		got, err := target.OccursAt(d)
		if err != nil {
			t.Fatalf("%s: OccursAt error: %v", id, err)
		}
		if exp.Occurs != nil && got != *exp.Occurs {
			t.Errorf("%s: OccursAt = %v, want %v", id, got, *exp.Occurs)
		}

	case "count":
		got, err := target.Count()
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error (%s), got %d", id, exp.ErrorClass, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: Count error: %v", id, err)
		}
		if exp.Count != nil && got != *exp.Count {
			t.Errorf("%s: Count = %d, want %d", id, got, *exp.Count)
		}

	case "offset_get":
		got, ok, err := target.At(optInt(q, "offset"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v %v", id, got, ok)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: At error: %v", id, err)
		}
		assertNullableTime(t, id, got, ok, exp.Occurrence)

	case "offset_exists":
		got, err := target.HasOffset(optInt(q, "offset"))
		if !exp.OK {
			if err == nil {
				t.Fatalf("%s: expected error, got %v", id, got)
			}
			return
		}
		if err != nil {
			t.Fatalf("%s: HasOffset error: %v", id, err)
		}
		if exp.Exists != nil && got != *exp.Exists {
			t.Errorf("%s: HasOffset = %v, want %v", id, got, *exp.Exists)
		}

	case "finiteness":
		if exp.IsFinite != nil && target.IsFinite() != *exp.IsFinite {
			t.Errorf("%s: IsFinite = %v, want %v", id, target.IsFinite(), *exp.IsFinite)
		}
		if exp.IsInfinite != nil && target.IsInfinite() != *exp.IsInfinite {
			t.Errorf("%s: IsInfinite = %v, want %v", id, target.IsInfinite(), *exp.IsInfinite)
		}

	default:
		t.Fatalf("%s: unknown query method %q", id, method)
	}
}

func assertNullableTime(t *testing.T, id string, got time.Time, ok bool, want *string) {
	t.Helper()
	if want == nil {
		if ok {
			t.Errorf("%s: got %s, want nil", id, formatPHPTime(got))
		}
		return
	}
	if !ok {
		t.Errorf("%s: got nil, want %s", id, *want)
		return
	}
	if g := formatPHPTime(got); g != *want {
		t.Errorf("%s: got %q, want %q", id, g, *want)
	}
}

func TestConformanceRRuleParse(t *testing.T) {
	cases, outs := loadConformancePair(t, "rrule_parse")
	for _, c := range cases {
		id := c["id"].(string)
		exp := outs[id]
		t.Run(id, func(t *testing.T) {
			op, _ := c["op"].(string)
			switch op {
			case "parse_rrule":
				r, err := buildFixtureRRule(t, c)
				if !exp.OK {
					if err == nil {
						t.Fatalf("%s: expected error (%s), got valid rule %q", id, exp.ErrorClass, r.RFCString(true))
					}
					return
				}
				if err != nil {
					t.Fatalf("%s: unexpected parse error: %v", id, err)
				}
				if got := r.RFCString(true); got != exp.RFCString {
					t.Errorf("%s: RFCString(true) = %q, want %q", id, got, exp.RFCString)
				}
				if got := r.RFCString(false); got != exp.RFCNoTZ {
					t.Errorf("%s: RFCString(false) = %q, want %q", id, got, exp.RFCNoTZ)
				}
				if exp.IsFinite != nil && r.IsFinite() != *exp.IsFinite {
					t.Errorf("%s: IsFinite = %v, want %v", id, r.IsFinite(), *exp.IsFinite)
				}
				if exp.IsInfinite != nil && r.IsInfinite() != *exp.IsInfinite {
					t.Errorf("%s: IsInfinite = %v, want %v", id, r.IsInfinite(), *exp.IsInfinite)
				}
				if exp.Occurrences != nil {
					got, err := r.Occurrences(optInt(c, "limit"))
					if err != nil {
						t.Fatalf("%s: Occurrences: %v", id, err)
					}
					assertPHPTimeSlice(t, id, got, exp.Occurrences)
				}
				if exp.Rule != nil {
					assertRulePartsMatchFixture(t, id, r.Rule(), exp.Rule)
				}

			case "expand":
				r, err := buildFixtureRRule(t, c)
				if !exp.OK {
					if err == nil {
						t.Fatalf("%s: expected error (%s), got valid rule", id, exp.ErrorClass)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s: buildFixtureRRule error: %v", id, err)
				}
				got, err := r.Occurrences(optInt(c, "limit"))
				if err != nil {
					t.Fatalf("%s: Occurrences error: %v", id, err)
				}
				assertPHPTimeSlice(t, id, got, exp.Occurrences)

			case "create_from_rfc_string":
				inp, _ := c["input"].(string)
				forceSet, _ := c["force_rset"].(bool)
				var rec rrule.Recurrence
				var err error
				if forceSet {
					rec, err = rrule.ParseRFCAsSet(inp)
				} else {
					rec, err = rrule.ParseRFC(inp)
				}
				if !exp.OK {
					if err == nil {
						t.Fatalf("%s: expected error, got %T", id, rec)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s: ParseRFC error: %v", id, err)
				}
				gotKind := "RRule"
				if _, isSet := rec.(*rrule.RSet); isSet {
					gotKind = "RSet"
				}
				if gotKind != exp.Kind {
					t.Errorf("%s: kind = %q, want %q", id, gotKind, exp.Kind)
				}
				got, err := rec.Occurrences(optInt(c, "limit"))
				if err != nil {
					t.Fatalf("%s: Occurrences: %v", id, err)
				}
				assertPHPTimeSlice(t, id, got, exp.Occurrences)

			case "parse_date":
				var dt time.Time
				var err error
				switch inp := c["input"].(type) {
				case float64:
					// Exercise production numeric timestamp parsing in NewFromMap.
					var r *rrule.RRule
					r, err = rrule.NewFromMap(map[string]any{
						"FREQ":    "DAILY",
						"COUNT":   1,
						"DTSTART": inp,
					})
					if err == nil {
						dt = r.DTStart()
					}
				case string:
					dt, err = rrule.ParseDate(inp, time.UTC)
				default:
					dt, err = parseFixtureDate(t, c["input"])
				}
				if !exp.OK {
					if err == nil {
						t.Fatalf("%s: expected error, got %v", id, dt)
					}
					return
				}
				if err != nil {
					t.Fatalf("%s: parse_date error: %v", id, err)
				}
				if dt.Nanosecond() != 0 {
					t.Errorf("%s: Nanosecond() = %d, want 0 (fractional seconds must be truncated)", id, dt.Nanosecond())
				}
				if got := formatPHPTime(dt); got != exp.Formatted {
					t.Errorf("%s: formatted = %q, want %q", id, got, exp.Formatted)
				}
				if exp.Timestamp != nil && dt.Unix() != *exp.Timestamp {
					t.Errorf("%s: timestamp = %d, want %d", id, dt.Unix(), *exp.Timestamp)
				}

			default:
				t.Fatalf("%s: unsupported op %q", id, op)
			}
		})
	}
}

func TestConformanceRRuleExpand(t *testing.T) {
	runExpandGroup(t, "rrule_expand")
}

func TestConformanceRFC5545(t *testing.T) {
	runExpandGroup(t, "rfc5545")
}

func runExpandGroup(t *testing.T, group string) {
	t.Helper()
	cases, outs := loadConformancePair(t, group)
	for _, c := range cases {
		id := c["id"].(string)
		exp := outs[id]
		t.Run(id, func(t *testing.T) {
			r, err := buildFixtureRRule(t, c)
			if !exp.OK {
				if err == nil {
					t.Fatalf("%s: expected error, got rule", id)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: buildFixtureRRule error: %v", id, err)
			}
			got, err := r.Occurrences(optInt(c, "limit"))
			if err != nil {
				t.Fatalf("%s: Occurrences error: %v", id, err)
			}
			assertPHPTimeSlice(t, id, got, exp.Occurrences)
		})
	}
}

func TestConformanceRRuleQuery(t *testing.T) {
	cases, outs := loadConformancePair(t, "rrule_query")
	for _, c := range cases {
		id := c["id"].(string)
		exp := outs[id]
		t.Run(id, func(t *testing.T) {
			r, err := buildFixtureRRule(t, c)
			if err != nil {
				t.Fatalf("%s: buildFixtureRRule error: %v", id, err)
			}
			q, _ := c["query"].(map[string]any)
			runConformanceQuery(t, id, r, q, exp)
		})
	}
}

func TestConformanceRSet(t *testing.T) {
	cases, outs := loadConformancePair(t, "rset")
	for _, c := range cases {
		id := c["id"].(string)
		exp := outs[id]
		t.Run(id, func(t *testing.T) {
			set, err := buildFixtureRSet(t, c)
			if err != nil {
				if !exp.OK {
					return
				}
				t.Fatalf("%s: buildFixtureRSet error: %v", id, err)
			}
			if qRaw, hasQ := c["query"]; hasQ {
				q, _ := qRaw.(map[string]any)
				runConformanceQuery(t, id, set, q, exp)
				return
			}
			if !exp.OK {
				t.Fatalf("%s: expected error (%s), got valid RSet", id, exp.ErrorClass)
			}
			if exp.IsFinite != nil && set.IsFinite() != *exp.IsFinite {
				t.Errorf("%s: IsFinite = %v, want %v", id, set.IsFinite(), *exp.IsFinite)
			}
			if exp.IsInfinite != nil && set.IsInfinite() != *exp.IsInfinite {
				t.Errorf("%s: IsInfinite = %v, want %v", id, set.IsInfinite(), *exp.IsInfinite)
			}
			if exp.RRuleCount != nil && len(set.RRules()) != *exp.RRuleCount {
				t.Errorf("%s: len(RRules) = %d, want %d", id, len(set.RRules()), *exp.RRuleCount)
			}
			if exp.ExRuleCount != nil && len(set.ExRules()) != *exp.ExRuleCount {
				t.Errorf("%s: len(ExRules) = %d, want %d", id, len(set.ExRules()), *exp.ExRuleCount)
			}
			if exp.RDateCount != nil && len(set.Dates()) != *exp.RDateCount {
				t.Errorf("%s: len(Dates) = %d, want %d", id, len(set.Dates()), *exp.RDateCount)
			}
			if exp.ExDateCount != nil && len(set.ExDates()) != *exp.ExDateCount {
				t.Errorf("%s: len(ExDates) = %d, want %d", id, len(set.ExDates()), *exp.ExDateCount)
			}
			got, err := set.Occurrences(optInt(c, "limit"))
			if err != nil {
				t.Fatalf("%s: Occurrences error: %v", id, err)
			}
			assertPHPTimeSlice(t, id, got, exp.Occurrences)
		})
	}
}

func TestConformanceHumanReadable(t *testing.T) {
	cases, outs := loadConformancePair(t, "human_readable")
	for _, c := range cases {
		id := c["id"].(string)
		exp := outs[id]
		t.Run(id, func(t *testing.T) {
			r, err := buildFixtureRRule(t, c)
			if err != nil {
				t.Fatalf("%s: buildFixtureRRule error: %v", id, err)
			}
			optMap, _ := c["options"].(map[string]any)
			var opts []rrule.HumanOption
			if loc, ok := optMap["locale"].(string); ok {
				opts = append(opts, rrule.WithLocale(loc))
			}
			if fb, exists := optMap["fallback"]; exists {
				if fb == nil {
					opts = append(opts, rrule.WithoutFallback())
				} else if s, ok := fb.(string); ok {
					opts = append(opts, rrule.WithFallbackLocale(s))
				}
			}
			if v, ok := optMap["explicit_infinite"].(bool); ok {
				opts = append(opts, rrule.WithExplicitInfinite(v))
			}
			if v, ok := optMap["include_start"].(bool); ok {
				opts = append(opts, rrule.WithIncludeStart(v))
			}
			if v, ok := optMap["start_time_only"].(bool); ok {
				opts = append(opts, rrule.WithStartTimeOnly(v))
			}
			if v, ok := optMap["include_until"].(bool); ok {
				opts = append(opts, rrule.WithIncludeUntil(v))
			}
			if cf, ok := optMap["custom_formatter"].(string); ok && cf == "iso_date" {
				opts = append(opts, rrule.WithDateFormatter(func(tm time.Time) string {
					return tm.Format("2006-01-02")
				}))
			}

			got, err := r.HumanReadable(opts...)
			if !exp.OK {
				if err == nil {
					t.Fatalf("%s: expected error (%s), got %q", id, exp.ErrorClass, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: HumanReadable error: %v", id, err)
			}
			if got != exp.Text {
				t.Errorf("%s: HumanReadable = %q, want %q", id, got, exp.Text)
			}
		})
	}
}

func assertRulePartsMatchFixture(t *testing.T, id string, rp rrule.RuleParts, want map[string]any) {
	t.Helper()

	if freqStr, ok := want["FREQ"].(string); ok {
		if !strings.EqualFold(rp.Freq.String(), freqStr) {
			t.Errorf("%s: Rule().Freq = %q, want %q", id, rp.Freq.String(), freqStr)
		}
	}
	if wkstStr, ok := want["WKST"].(string); ok {
		if !strings.EqualFold(rp.Wkst.String(), wkstStr) {
			t.Errorf("%s: Rule().Wkst = %q, want %q", id, rp.Wkst.String(), wkstStr)
		}
	}

	assertOptionalTime := func(name string, got *time.Time, raw any) {
		if raw == nil {
			if got != nil {
				t.Errorf("%s: Rule().%s = %v, want nil", id, name, *got)
			}
			return
		}
		if got == nil {
			t.Errorf("%s: Rule().%s = nil, want %v", id, name, raw)
			return
		}
		expDT, err := parseFixtureDate(t, raw)
		if err != nil {
			t.Fatalf("%s: parse expected %s (%v): %v", id, name, raw, err)
		}
		if !got.Equal(expDT) {
			t.Errorf("%s: Rule().%s = %s, want %s", id, name, formatPHPTime(*got), formatPHPTime(expDT))
		}
		if got.Nanosecond() != 0 {
			t.Errorf("%s: Rule().%s.Nanosecond() = %d, want 0", id, name, got.Nanosecond())
		}
	}
	assertOptionalTime("DTSTART", rp.DTStart, want["DTSTART"])
	assertOptionalTime("UNTIL", rp.Until, want["UNTIL"])

	parseWantInt := func(name string, raw any) int {
		if raw == nil {
			return 0
		}
		switch v := raw.(type) {
		case float64:
			return int(v)
		case string:
			n, err := strconv.Atoi(v)
			if err != nil {
				t.Fatalf("%s: parse expected %s=%q: %v", id, name, v, err)
			}
			return n
		default:
			t.Fatalf("%s: unexpected %s type %T", id, name, raw)
			return 0
		}
	}
	if wantCount := parseWantInt("COUNT", want["COUNT"]); rp.Count != wantCount {
		t.Errorf("%s: Rule().Count = %d, want %d", id, rp.Count, wantCount)
	}
	if wantInterval := parseWantInt("INTERVAL", want["INTERVAL"]); rp.Interval != wantInterval {
		t.Errorf("%s: Rule().Interval = %d, want %d", id, rp.Interval, wantInterval)
	}

	assertIntPart := func(name string, got []int, raw any) {
		if raw == nil {
			if len(got) != 0 {
				t.Errorf("%s: Rule().%s = %v, want empty", id, name, got)
			}
			return
		}
		var wantSlice []int
		switch v := raw.(type) {
		case float64:
			wantSlice = []int{int(v)}
		case string:
			for _, item := range strings.Split(v, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(item))
				if err != nil {
					t.Fatalf("%s: parse expected %s=%q: %v", id, name, v, err)
				}
				wantSlice = append(wantSlice, n)
			}
		case []any:
			for _, elem := range v {
				wantSlice = append(wantSlice, parseWantInt(name, elem))
			}
		default:
			t.Fatalf("%s: unexpected %s type %T", id, name, raw)
		}
		if len(got) != len(wantSlice) {
			t.Errorf("%s: Rule().%s = %v, want %v", id, name, got, wantSlice)
			return
		}
		for i := range got {
			if got[i] != wantSlice[i] {
				t.Errorf("%s: Rule().%s[%d] = %d, want %d", id, name, i, got[i], wantSlice[i])
			}
		}
	}

	assertIntPart("BYSECOND", rp.BySecond, want["BYSECOND"])
	assertIntPart("BYMINUTE", rp.ByMinute, want["BYMINUTE"])
	assertIntPart("BYHOUR", rp.ByHour, want["BYHOUR"])
	assertIntPart("BYMONTHDAY", rp.ByMonthDay, want["BYMONTHDAY"])
	assertIntPart("BYYEARDAY", rp.ByYearDay, want["BYYEARDAY"])
	assertIntPart("BYWEEKNO", rp.ByWeekNo, want["BYWEEKNO"])
	assertIntPart("BYMONTH", rp.ByMonth, want["BYMONTH"])
	assertIntPart("BYSETPOS", rp.BySetPos, want["BYSETPOS"])

	if rawByDay := want["BYDAY"]; rawByDay == nil {
		if len(rp.ByDay) != 0 {
			t.Errorf("%s: Rule().ByDay = %v, want empty", id, rp.ByDay)
		}
	} else {
		var wantTokens []string
		switch v := rawByDay.(type) {
		case string:
			for _, tok := range strings.Split(v, ",") {
				wantTokens = append(wantTokens, strings.ToUpper(strings.TrimSpace(tok)))
			}
		case []any:
			for _, elem := range v {
				wantTokens = append(wantTokens, strings.ToUpper(strings.TrimSpace(fmt.Sprint(elem))))
			}
		default:
			t.Fatalf("%s: unexpected BYDAY type %T", id, rawByDay)
		}
		if len(rp.ByDay) != len(wantTokens) {
			t.Errorf("%s: Rule().ByDay = %v, want %v", id, rp.ByDay, wantTokens)
		} else {
			for i := range rp.ByDay {
				if rp.ByDay[i].String() != wantTokens[i] {
					t.Errorf("%s: Rule().ByDay[%d] = %q, want %q", id, i, rp.ByDay[i].String(), wantTokens[i])
				}
			}
		}
	}
}
