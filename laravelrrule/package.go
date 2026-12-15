package laravelrrule

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
	laravel "go.laravel.com"
	"go.laravel.com/date"
)

// Package installs the recurrence rule [*Service] into a Laravel for Go
// application. Its zero value installs [DefaultConfig]. Register builds fresh
// immutable state per application, so one Package value can be reused across
// parallel tests.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package] with optional configuration callbacks applied in
// order on top of [DefaultConfig]:
//
//	laravel.Options{
//		Packages: []laravel.Package{
//			laravelrrule.New(func(cfg *laravelrrule.Config) {
//				cfg.Timezone = "Europe/Amsterdam"
//				cfg.Locale = "nl"
//			}),
//		},
//	}
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates configuration and installs [*Service] into app. Returning
// an error prevents the Laravel application from starting with an invalid
// timezone, locale, or resource limit.
func (p *Package) Register(app *laravel.Registrar) error {
	if app == nil {
		return errors.New("laravelrrule: registrar is nil")
	}

	cfg := DefaultConfig()
	if p != nil {
		for _, change := range p.configure {
			if change != nil {
				change(&cfg)
			}
		}
	}
	if cfg.Locale == "" {
		cfg.Locale = "en"
	}
	if cfg.Message == "" {
		cfg.Message = DefaultValidationMessage
	}

	defaultLoc, limits, err := cfg.build()
	if err != nil {
		return fmt.Errorf("laravelrrule: %w", err)
	}
	cfg.Limits = limits

	svc := &Service{
		defaultLoc:     defaultLoc,
		limits:         limits,
		locale:         cfg.Locale,
		fallbackLocale: cfg.FallbackLocale,
		customLocales:  maps.Clone(cfg.CustomLocales),
		message:        cfg.Message,
		config:         cfg.Clone(),
	}
	app.Services(svc)
	return nil
}

// Service parses, validates, expands, and describes RFC 5545 recurrence rules
// and sets using the application's configured default timezone, locale,
// resource limits, and Laravel's testable application clock ([date.Now]).
type Service struct {
	defaultLoc     *time.Location
	limits         rrule.Limits
	locale         string
	fallbackLocale string
	customLocales  map[string]rrule.LocaleTable
	message        string
	config         Config
}

// Config returns a copy of the validated [Config] installed for this application.
func (s *Service) Config() Config {
	return s.config.Clone()
}

func (s *Service) baseOptions(ctx context.Context, opts []rrule.Option) []rrule.Option {
	all := make([]rrule.Option, 0, len(opts)+3)
	all = append(all,
		rrule.WithLimits(s.limits),
		rrule.WithDefaultLocation(s.defaultLoc),
		rrule.WithNow(func() time.Time {
			return date.Now(ctx).In(s.defaultLoc)
		}),
	)
	all = append(all, opts...)
	return all
}

// New constructs an [*rrule.RRule] from structured parts using the application's
// limits, default location, and testable clock ([date.Now]).
//
// PHP equivalent: new RRule\RRule($parts).
func (s *Service) New(ctx context.Context, parts rrule.RuleParts, opts ...rrule.Option) (*rrule.RRule, error) {
	return rrule.New(parts, s.baseOptions(ctx, opts)...)
}

// Parse parses an RFC 5545 RRULE string using the application's limits, default
// location, and testable clock ([date.Now]).
//
// PHP equivalent: new RRule\RRule($string).
func (s *Service) Parse(ctx context.Context, input string, opts ...rrule.Option) (*rrule.RRule, error) {
	return rrule.Parse(input, s.baseOptions(ctx, opts)...)
}

// ParseSet parses an RFC 5545 recurrence set block using the application's
// limits, default location, and testable clock ([date.Now]).
//
// PHP equivalent: new RRule\RSet($string).
func (s *Service) ParseSet(ctx context.Context, input string, opts ...rrule.Option) (*rrule.RSet, error) {
	return rrule.ParseSet(input, s.baseOptions(ctx, opts)...)
}

// ParseRFC parses an RFC 5545 string into either an [*rrule.RRule] or an
// [*rrule.RSet] depending on the properties present.
//
// PHP equivalent: RRule\RRule::createFromRfcString($string).
func (s *Service) ParseRFC(ctx context.Context, input string, opts ...rrule.Option) (rrule.Recurrence, error) {
	return rrule.ParseRFC(input, s.baseOptions(ctx, opts)...)
}

// HumanReadable describes rule using the application's configured default
// locale, fallback locale, and custom locale overrides. Caller-provided options
// override the defaults.
//
// PHP equivalent: $rrule->humanReadable($opt).
func (s *Service) HumanReadable(rule *rrule.RRule, opts ...rrule.HumanOption) (string, error) {
	if rule == nil {
		return "", errors.New("laravelrrule: rule is nil")
	}
	all := make([]rrule.HumanOption, 0, len(opts)+len(s.customLocales)+2)
	all = append(all,
		rrule.WithLocale(s.locale),
		rrule.WithFallbackLocale(s.fallbackLocale),
	)
	for code, tbl := range s.customLocales {
		all = append(all, rrule.WithCustomLocale(code, tbl))
	}
	all = append(all, opts...)
	return rule.HumanReadable(all...)
}

// IsValid reports whether input is a valid RFC 5545 RRULE within the
// application's limits.
func (s *Service) IsValid(ctx context.Context, input string) bool {
	_, err := s.Parse(ctx, input)
	return err == nil
}

// IsValidSet reports whether input is a valid RFC 5545 recurrence set within
// the application's limits.
func (s *Service) IsValidSet(ctx context.Context, input string) bool {
	_, err := s.ParseSet(ctx, input)
	return err == nil
}

// From returns the application's registered [*Service]. Like [laravel.ServicesOf],
// it panics when ctx does not carry an application that registered [Package].
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// ConfigFrom returns a copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return From(ctx).Config()
}

// NewRule constructs an [*rrule.RRule] from parts using the application's [*Service].
func NewRule(ctx context.Context, parts rrule.RuleParts, opts ...rrule.Option) (*rrule.RRule, error) {
	return From(ctx).New(ctx, parts, opts...)
}

// Parse parses an RFC 5545 RRULE string using the application's [*Service].
func Parse(ctx context.Context, input string, opts ...rrule.Option) (*rrule.RRule, error) {
	return From(ctx).Parse(ctx, input, opts...)
}

// ParseSet parses an RFC 5545 recurrence set string using the application's [*Service].
func ParseSet(ctx context.Context, input string, opts ...rrule.Option) (*rrule.RSet, error) {
	return From(ctx).ParseSet(ctx, input, opts...)
}

// ParseRFC parses an RFC 5545 RRULE or RSet string using the application's [*Service].
func ParseRFC(ctx context.Context, input string, opts ...rrule.Option) (rrule.Recurrence, error) {
	return From(ctx).ParseRFC(ctx, input, opts...)
}

// HumanReadable describes rule using the application's [*Service].
func HumanReadable(ctx context.Context, rule *rrule.RRule, opts ...rrule.HumanOption) (string, error) {
	return From(ctx).HumanReadable(rule, opts...)
}

// IsValid reports whether input is a valid RFC 5545 RRULE using the application's [*Service].
func IsValid(ctx context.Context, input string) bool {
	return From(ctx).IsValid(ctx, input)
}

// IsValidSet reports whether input is a valid RFC 5545 RSet using the application's [*Service].
func IsValidSet(ctx context.Context, input string) bool {
	return From(ctx).IsValidSet(ctx, input)
}
