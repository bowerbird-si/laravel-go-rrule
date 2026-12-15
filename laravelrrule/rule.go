package laravelrrule

import (
	"context"
	"reflect"
	"strings"

	"github.com/bowerbird-si/laravel-go-rrule"
	"go.laravel.com/validation"
)

type ruleMode int

const (
	modeRRule ruleMode = iota
	modeRSet
	modeRFC
)

// ValidationRule validates that a string (or defined string type) field
// contains a valid RFC 5545 recurrence rule or recurrence set.
//
// Attach it to form fields in your form's Rules method:
//
//	type EventForm struct {
//		Recurrence string `json:"recurrence"`
//	}
//
//	func (f *EventForm) Rules() validation.Rules {
//		return validation.For(f,
//			rule.Field(&f.Recurrence, rule.Required, laravelrrule.Rule()),
//		)
//	}
type ValidationRule struct {
	mode       ruleMode
	finiteOnly bool
	message    string
	limits     *rrule.Limits
}

// Rule returns a [ValidationRule] that validates a single RFC 5545 RRULE
// string (optionally preceded by DTSTART).
func Rule() ValidationRule {
	return ValidationRule{mode: modeRRule}
}

// SetRule returns a [ValidationRule] that validates a multi-line RFC 5545
// recurrence set block (DTSTART, RRULE, EXRULE, RDATE, EXDATE).
func SetRule() ValidationRule {
	return ValidationRule{mode: modeRSet}
}

// RFCRule returns a [ValidationRule] that accepts either a single RRULE or a
// multi-line recurrence set block.
func RFCRule() ValidationRule {
	return ValidationRule{mode: modeRFC}
}

// FiniteOnly requires the parsed recurrence rule or set to have a finite end
// condition (COUNT or UNTIL on every RRULE).
func (r ValidationRule) FiniteOnly() ValidationRule {
	r.finiteOnly = true
	return r
}

// Message overrides the validation failure message template for this field.
// Supports :attribute (for example ":attribute is not a valid recurrence.").
func (r ValidationRule) Message(message string) ValidationRule {
	r.message = message
	return r
}

// WithLimits validates expressions directly with limits instead of resolving
// the application's [*Service] from ctx.
func (r ValidationRule) WithLimits(limits rrule.Limits) ValidationRule {
	c := limits
	r.limits = &c
	return r
}

// Implicit reports true so [Validate] can reject oversized blank strings that
// exceed [rrule.Limits.MaxInputLength] while still skipping missing, nil, and
// short blank values when not paired with rule.Required.
func (r ValidationRule) Implicit() bool {
	return true
}

// Validate checks that field carries a valid RFC 5545 recurrence string (or
// defined string type). Missing, nil, or blank string values are skipped unless
// paired with rule.Required; non-string values fail validation.
func (r ValidationRule) Validate(ctx context.Context, field validation.Field) error {
	if !field.Present || field.Value == nil {
		return nil
	}

	msg := r.message
	maxBytes := rrule.DefaultMaxInputLength
	maxLines := rrule.DefaultMaxLines
	var svc *Service
	if r.limits != nil {
		if msg == "" {
			msg = DefaultValidationMessage
		}
		if r.limits.MaxInputLength > 0 {
			maxBytes = r.limits.MaxInputLength
		}
		if r.limits.MaxLines > 0 {
			maxLines = r.limits.MaxLines
		}
	} else {
		svc = From(ctx)
		if msg == "" {
			msg = svc.message
		}
		if svc.limits.MaxInputLength > 0 {
			maxBytes = svc.limits.MaxInputLength
		}
		if svc.limits.MaxLines > 0 {
			maxLines = svc.limits.MaxLines
		}
	}

	text, isNil, ok := extractStringValue(field.Value)
	if isNil {
		return nil
	}
	if !ok {
		return field.Fail(msg)
	}
	if len(text) > maxBytes {
		return field.Fail(msg)
	}
	rawLines := strings.Count(text, "\n")
	if len(text) > 0 && text[len(text)-1] != '\n' {
		rawLines++
	}
	if rawLines > maxLines {
		return field.Fail(msg)
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}

	var rec rrule.Recurrence
	var err error
	if svc != nil {
		switch r.mode {
		case modeRRule:
			rec, err = svc.Parse(ctx, text)
		case modeRSet:
			rec, err = svc.ParseSet(ctx, text)
		case modeRFC:
			rec, err = svc.ParseRFC(ctx, text)
		}
	} else {
		opt := rrule.WithLimits(*r.limits)
		switch r.mode {
		case modeRRule:
			rec, err = rrule.Parse(text, opt)
		case modeRSet:
			rec, err = rrule.ParseSet(text, opt)
		case modeRFC:
			rec, err = rrule.ParseRFC(text, opt)
		}
	}
	if err != nil {
		return field.Fail(msg)
	}
	if r.finiteOnly && !rec.IsFinite() {
		return field.Fail(msg)
	}
	return nil
}

func extractStringValue(v any) (text string, isNil bool, ok bool) {
	if v == nil {
		return "", true, false
	}
	if s, isStr := v.(string); isStr {
		return s, false, true
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "", true, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.String {
		return rv.String(), false, true
	}
	return "", false, false
}
