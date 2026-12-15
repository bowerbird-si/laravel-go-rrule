package laravelrrule

import (
	"fmt"
	"maps"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
)

// DefaultValidationMessage is the default error message template used by [Rule],
// [SetRule], and [RFCRule].
const DefaultValidationMessage = ":attribute must be a valid recurrence rule."

// Config configures the [Package] service registered into a Laravel for Go
// application.
type Config struct {
	// Timezone is an optional default IANA or Windows timezone name (for example
	// "UTC" or "Europe/Amsterdam") used for floating RFC 5545 dates without a
	// TZID or Z suffix. When empty, defaults to UTC.
	Timezone string

	// Locale is the default locale passed to [rrule.RRule.HumanReadable].
	// Defaults to "en".
	Locale string

	// FallbackLocale is the fallback locale used by [Service.HumanReadable] when
	// Locale has no translation catalog. Defaults to "en". Set to "" to disable
	// fallback.
	FallbackLocale string

	// Limits bounds parsing, memory allocation, and iteration work for untrusted
	// recurrence inputs. Zero fields fall back to [rrule.DefaultLimits].
	Limits rrule.Limits

	// CustomLocales registers optional in-memory [rrule.LocaleTable] overrides
	// merged into [Service.HumanReadable] lookups (for example "fr_BE").
	CustomLocales map[string]rrule.LocaleTable

	// Message overrides the default validation failure message template used by
	// [Rule], [SetRule], and [RFCRule]. Supports :attribute substitution.
	Message string
}

// DefaultConfig returns a [Config] populated with safe defaults.
func DefaultConfig() Config {
	return Config{
		Locale:         "en",
		FallbackLocale: "en",
		Limits:         rrule.DefaultLimits(),
		Message:        DefaultValidationMessage,
	}
}

// Clone returns a copy of c with a freshly cloned [Config.CustomLocales] map.
func (c Config) Clone() Config {
	if c.CustomLocales != nil {
		c.CustomLocales = maps.Clone(c.CustomLocales)
	}
	return c
}

// Validate checks every field of c and returns an error if the timezone,
// locale, or resource limits are invalid.
func (c Config) Validate() error {
	if _, _, err := c.build(); err != nil {
		return err
	}
	return nil
}

func (c Config) build() (*time.Location, rrule.Limits, error) {
	limits, err := c.Limits.Validate()
	if err != nil {
		return nil, rrule.Limits{}, err
	}

	loc := time.UTC
	if c.Timezone != "" {
		parsed, err := rrule.ParseTimeZone(c.Timezone)
		if err != nil {
			return nil, rrule.Limits{}, fmt.Errorf("invalid timezone %q: %w", c.Timezone, err)
		}
		loc = parsed
	}

	// Validate configured locale and fallback locale against a probe rule.
	probe, err := rrule.New(rrule.RuleParts{Freq: rrule.Daily, Count: 1}, rrule.WithLimits(limits))
	if err != nil {
		return nil, rrule.Limits{}, err
	}
	hOpts := []rrule.HumanOption{
		rrule.WithLocale(c.Locale),
		rrule.WithFallbackLocale(c.FallbackLocale),
	}
	for k, tbl := range c.CustomLocales {
		hOpts = append(hOpts, rrule.WithCustomLocale(k, tbl))
	}
	if _, err := probe.HumanReadable(hOpts...); err != nil {
		return nil, rrule.Limits{}, fmt.Errorf("invalid locale configuration: %w", err)
	}

	return loc, limits, nil
}
