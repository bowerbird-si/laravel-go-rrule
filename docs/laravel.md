# Laravel integration

Install `laravelrrule.Package` in a Laravel for Go application to share default timezone, locale, and resource limits, use `date.Now` as the default `DTSTART` clock, and validate recurrence fields in HTTP forms.

## Registration and configuration

Pass `laravelrrule.New(...)` to `laravel.Options.Packages`:

```go
pkg := laravelrrule.New(func(cfg *laravelrrule.Config) {
	cfg.Timezone = "Europe/Amsterdam"
	cfg.Locale = "nl"
	cfg.FallbackLocale = "en"
	cfg.Limits.MaxOccurrences = 10_000
	cfg.Limits.MaxIterations = 100_000
	cfg.Message = ":attribute is not a valid recurrence schedule."
})

app, err := laravel.New(laravel.Options{
	Packages: []laravel.Package{pkg},
})
```

`Register` validates the timezone, locale, fallback locale, and `Limits` at boot so misconfiguration fails fast before serving traffic. One `*laravelrrule.Package` value can be reused across parallel tests because `Register` constructs fresh immutable state per application.

## Context helpers and testable clock

Every context helper (`laravelrrule.Parse`, `ParseSet`, `ParseRFC`, `NewRule`, `HumanReadable`, `IsValid`, `IsValidSet`) resolves `*laravelrrule.Service` from `ctx` and injects `date.Now(ctx)` (converted to `cfg.Timezone`) as the `DTSTART` clock when an `RRULE` omits `DTSTART`.

In tests using `laraveltest.New(t, ...).TravelTo(frozen)`, rules parsed without an explicit `DTSTART` deterministically anchor to `frozen`.

## Form validation rules

Attach `laravelrrule.Rule()`, `laravelrrule.SetRule()`, or `laravelrrule.RFCRule()` to any string (or defined string) field in a form's `Rules()` method:

```go
type EventForm struct {
	Recurrence string `json:"recurrence"`
	Exceptions string `json:"exceptions"`
}

func (f *EventForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Recurrence, rule.Required, laravelrrule.Rule().FiniteOnly()),
		rule.Field(&f.Exceptions, laravelrrule.SetRule()),
	)
}
```

- `Rule()` accepts a single `RRULE` (optionally with `DTSTART`).
- `SetRule()` accepts a multi-line recurrence set (`DTSTART`, `RRULE`, `EXRULE`, `RDATE`, `EXDATE`).
- `RFCRule()` accepts either a single `RRULE` or an `RSet`.
- `.FiniteOnly()` rejects infinite rules (rules without `COUNT` or `UNTIL`).
- `.Message(tpl)` overrides the failure template (supports `:attribute`).
- `.WithLimits(limits)` validates outside a registered `Package` without needing `Service` in `ctx`.

Missing, `nil`, or blank string fields are skipped unless paired with `rule.Required`. Non-string values (numbers, slices, maps, booleans) fail validation.
