package laravelrrule_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-rrule"
	"github.com/bowerbird-si/laravel-go-rrule/laravelrrule"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

func TestPackageRegistersServiceAndClock(t *testing.T) {
	t.Parallel()

	custom := rrule.LocaleTable{
		Yearly: rrule.PluralForms{Exact: map[string]string{"1": "chaque année"}, Else: "tous les %{interval} ans"},
	}
	pkg := laravelrrule.New(func(cfg *laravelrrule.Config) {
		cfg.Timezone = "Europe/Paris"
		cfg.Locale = "fr_BE"
		cfg.CustomLocales = map[string]rrule.LocaleTable{
			"fr_BE": custom,
		}
	})

	frozen := time.Date(2026, 6, 15, 8, 0, 0, 0, time.UTC) // 10:00 CEST in Europe/Paris
	app1 := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
	}).TravelTo(frozen)
	app2 := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{&laravelrrule.Package{}},
	}).TravelTo(frozen)

	ctx1 := app1.Context()
	cfg := laravelrrule.ConfigFrom(ctx1)
	if cfg.Timezone != "Europe/Paris" || cfg.Locale != "fr_BE" {
		t.Fatalf("unexpected ConfigFrom: %+v", cfg)
	}
	// Mutating returned config map must not leak into Service
	cfg.CustomLocales["xx"] = rrule.LocaleTable{}

	// Parsing without DTSTART uses Laravel's frozen clock in configured timezone!
	rule1, err := laravelrrule.Parse(ctx1, "FREQ=YEARLY;COUNT=2")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := rule1.DTStart().Format(time.RFC3339); got != "2026-06-15T10:00:00+02:00" {
		t.Errorf("DTStart = %s, want 2026-06-15T10:00:00+02:00", got)
	}

	desc, err := laravelrrule.HumanReadable(ctx1, rule1, rrule.WithIncludeStart(false))
	if err != nil {
		t.Fatalf("HumanReadable: %v", err)
	}
	if desc != "chaque année, 2 fois" {
		t.Errorf("HumanReadable = %q, want %q", desc, "chaque année, 2 fois")
	}

	if !laravelrrule.IsValid(ctx1, "FREQ=DAILY;COUNT=3") {
		t.Error("expected valid RRULE")
	}
	if !laravelrrule.IsValidSet(ctx1, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260102T090000Z") {
		t.Error("expected valid RSet")
	}

	set, err := laravelrrule.ParseSet(ctx1, "RRULE:FREQ=DAILY;COUNT=2")
	if err != nil {
		t.Fatalf("ParseSet: %v", err)
	}
	occs, err := set.Occurrences(0)
	if err != nil || len(occs) != 2 {
		t.Fatalf("ParseSet Occurrences = %v, %v", occs, err)
	}

	rec, err := laravelrrule.ParseRFC(ctx1, "FREQ=DAILY;COUNT=2")
	if err != nil || !rec.IsFinite() {
		t.Fatalf("ParseRFC = %v, %v", rec, err)
	}

	built, err := laravelrrule.NewRule(ctx1, rrule.RuleParts{Freq: rrule.Daily, Count: 2})
	if err != nil || built.DTStart().Hour() != 10 {
		t.Fatalf("NewRule = %v, %v", built, err)
	}

	// Zero-value Package uses UTC and English
	ctx2 := app2.Context()
	rule2, err := laravelrrule.Parse(ctx2, "FREQ=YEARLY;COUNT=2")
	if err != nil {
		t.Fatalf("app2 Parse: %v", err)
	}
	if got := rule2.DTStart().Format(time.RFC3339); got != "2026-06-15T08:00:00Z" {
		t.Errorf("app2 DTStart = %s, want 2026-06-15T08:00:00Z", got)
	}
	desc2, err := laravelrrule.HumanReadable(ctx2, rule2, rrule.WithIncludeStart(false))
	if err != nil || desc2 != "yearly, 2 times" {
		t.Errorf("app2 HumanReadable = %q, %v", desc2, err)
	}
}

func TestPackageRejectsInvalidConfig(t *testing.T) {
	t.Parallel()

	if err := (&laravelrrule.Package{}).Register(nil); err == nil {
		t.Error("Register(nil) returned nil, want error")
	}

	badConfigs := []struct {
		name string
		fn   func(*laravelrrule.Config)
	}{
		{"invalid timezone", func(c *laravelrrule.Config) { c.Timezone = "No/Such_Zone" }},
		{"traversal timezone", func(c *laravelrrule.Config) { c.Timezone = "../../../etc/passwd" }},
		{"invalid locale", func(c *laravelrrule.Config) { c.Locale = "not_a_valid_locale" }},
		{"unknown locale without fallback", func(c *laravelrrule.Config) { c.Locale = "xx"; c.FallbackLocale = "" }},
		{"huge limits", func(c *laravelrrule.Config) { c.Limits.MaxIterations = rrule.MaxAllowedIterations + 1 }},
	}

	for _, tc := range badConfigs {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app, err := laravel.New(laravel.Options{
				Config: laraveltest.Config(),
				Packages: []laravel.Package{
					laravelrrule.New(tc.fn),
				},
			})
			if err == nil {
				_ = app.Close()
				t.Fatalf("laravel.New with %s succeeded, want error", tc.name)
			}
		})
	}
}

func TestFromPanicsWithoutRegisteredPackage(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected From(context.Background()) to panic")
		}
	}()
	_ = laravelrrule.From(context.Background())
}

type recurrenceForm struct {
	Rule   string `json:"rule"`
	Set    string `json:"set"`
	Finite string `json:"finite"`
	AnyRFC string `json:"any_rfc"`
}

func (f *recurrenceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Rule, rule.Required, laravelrrule.Rule()),
		rule.Field(&f.Set, laravelrrule.SetRule()),
		rule.Field(&f.Finite, laravelrrule.Rule().FiniteOnly().Message(":attribute must be a finite recurrence rule.")),
		rule.Field(&f.AnyRFC, laravelrrule.RFCRule()),
	)
}

func TestValidationRuleEndToEndHTTP(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelrrule.New()},
		Routes: laravel.Routes{
			API: func(r *routing.Router, _ *config.Config) {
				r.Post("/recurrences", func(r *web.Request) *web.Response {
					var form recurrenceForm
					if err := r.ValidateInto(&form); err != nil {
						return web.Fail(err)
					}
					parsed, err := laravelrrule.Parse(r, form.Rule)
					if err != nil {
						return web.Abort(http.StatusInternalServerError)
					}
					return web.JSON(map[string]string{
						"rfc": parsed.RFCString(true),
					})
				})
			},
		},
	})

	// Valid request
	res := client.PostJSON("/api/recurrences", map[string]any{
		"rule":    "FREQ=DAILY;COUNT=5",
		"set":     "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260102T090000Z",
		"finite":  "FREQ=WEEKLY;COUNT=4",
		"any_rfc": "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2\nRDATE:20260105T090000Z",
	})
	res.AssertStatus(http.StatusOK)
	res.AssertJSONPath("rfc", "FREQ=DAILY;COUNT=5")

	// Invalid RRULE
	resBad := client.PostJSON("/api/recurrences", map[string]any{
		"rule": "FREQ=INVALID",
	})
	resBad.AssertStatus(http.StatusUnprocessableEntity)
	resBad.AssertJSONPath("errors.rule.0", "rule must be a valid recurrence rule.")

	// Infinite RRULE fails FiniteOnly
	resInf := client.PostJSON("/api/recurrences", map[string]any{
		"rule":   "FREQ=DAILY",
		"finite": "FREQ=DAILY",
	})
	resInf.AssertStatus(http.StatusUnprocessableEntity)
	resInf.AssertJSONPath("errors.finite.0", "finite must be a finite recurrence rule.")

	// Non-string fails cleanly
	resType := client.PostJSON("/api/recurrences", map[string]any{
		"rule": 12345,
	})
	resType.AssertStatus(http.StatusUnprocessableEntity)

	// Standalone WithLimits works without Package
	var standalone struct {
		Spec string `json:"spec"`
	}
	standalone.Spec = "FREQ=DAILY;COUNT=3"
	if errs, err := validation.Validate(context.Background(), &standalone,
		rule.Field(&standalone.Spec, laravelrrule.Rule().WithLimits(rrule.DefaultLimits())),
	); err != nil || len(errs) != 0 {
		t.Errorf("standalone rule failed: errs=%v err=%v", errs, err)
	}
	standalone.Spec = "BAD"
	if errs, err := validation.Validate(context.Background(), &standalone,
		rule.Field(&standalone.Spec, laravelrrule.Rule().WithLimits(rrule.DefaultLimits())),
	); err != nil || len(errs) == 0 {
		t.Errorf("standalone invalid = (%v, %v), want failure", errs, err)
	}
}

func TestGateAdapterSecurityAndDeepClone(t *testing.T) {
	// Oversized whitespace-only string fails validation; short blank still passes optional check.
	var f struct {
		Spec string `json:"spec"`
	}
	f.Spec = strings.Repeat(" ", rrule.DefaultMaxInputLength+10)
	if errs, err := validation.Validate(context.Background(), &f,
		rule.Field(&f.Spec, laravelrrule.Rule().WithLimits(rrule.DefaultLimits())),
	); err != nil || len(errs) == 0 {
		t.Errorf("oversized whitespace validation = (%v, %v), want validation failure", errs, err)
	}
	f.Spec = strings.Repeat("\n", rrule.DefaultMaxLines+10)
	if errs, err := validation.Validate(context.Background(), &f,
		rule.Field(&f.Spec, laravelrrule.Rule().WithLimits(rrule.DefaultLimits())),
	); err != nil || len(errs) == 0 {
		t.Errorf("excessive blank lines validation = (%v, %v), want validation failure", errs, err)
	}
	f.Spec = "   "
	if errs, err := validation.Validate(context.Background(), &f,
		rule.Field(&f.Spec, laravelrrule.Rule().WithLimits(rrule.DefaultLimits())),
	); err != nil || len(errs) != 0 {
		t.Errorf("short blank optional validation = (%v, %v), want pass", errs, err)
	}

	// Config.Validate works with historical year ranges independent of today's date,
	// and rejects an invalid unused fallback locale.
	histCfg := laravelrrule.DefaultConfig()
	histCfg.Limits.MinYear = 1990
	histCfg.Limits.MaxYear = 2000
	if err := histCfg.Validate(); err != nil {
		t.Errorf("historical year range Config.Validate() failed: %v", err)
	}
	badFB := laravelrrule.DefaultConfig()
	badFB.Locale = "en"
	badFB.FallbackLocale = "xx"
	if err := badFB.Validate(); err == nil {
		t.Errorf("invalid unused FallbackLocale Config.Validate() = nil, want error")
	}

	// Mutating nested PluralForms.Exact maps on original or exported Config does not affect Service.
	customExact := map[string]string{"1": "every single day"}
	app, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{
			laravelrrule.New(func(cfg *laravelrrule.Config) {
				cfg.Locale = "en_US"
				cfg.CustomLocales = map[string]rrule.LocaleTable{
					"en_US": {Daily: rrule.PluralForms{Exact: customExact, Else: "every %{interval} days"}},
				}
			}),
		},
	})
	if err != nil {
		t.Fatalf("laravel.New: %v", err)
	}
	ctx := app.Context(context.Background())
	svc := laravelrrule.From(ctx)

	// Mutate caller's map AND exported Config's map.
	customExact["1"] = "MUTATED_ORIGINAL"
	exported := svc.Config()
	exported.CustomLocales["en_US"].Daily.Exact["1"] = "MUTATED_EXPORTED"

	parsed, err := svc.Parse(ctx, "DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2")
	if err != nil {
		t.Fatalf("svc.Parse: %v", err)
	}
	got, err := svc.HumanReadable(parsed, rrule.WithIncludeStart(false))
	if err != nil {
		t.Fatalf("svc.HumanReadable: %v", err)
	}
	if got != "every single day, 2 times" {
		t.Errorf("HumanReadable after mutating caller/exported maps = %q, want %q", got, "every single day, 2 times")
	}
}
