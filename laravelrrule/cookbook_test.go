package laravelrrule_test

import (
	"net/http"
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

type createSeriesForm struct {
	RRule string `json:"rrule"`
}

func (f *createSeriesForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.RRule, rule.Required, laravelrrule.Rule().FiniteOnly()),
	)
}

func TestCookbookCreateSeriesEndpoint(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laravelrrule.New()},
		Routes: laravel.Routes{
			API: func(r *routing.Router, _ *config.Config) {
				r.Post("/series", func(r *web.Request) *web.Response {
					var form createSeriesForm
					if err := r.ValidateInto(&form); err != nil {
						return web.Fail(err)
					}
					parsed, err := laravelrrule.Parse(r, form.RRule, rrule.WithMaxIterations(50_000))
					if err != nil {
						return web.Abort(http.StatusUnprocessableEntity)
					}
					preview, err := parsed.Occurrences(5)
					if err != nil {
						return web.Abort(http.StatusUnprocessableEntity)
					}
					summary, err := laravelrrule.HumanReadable(r, parsed, rrule.WithIncludeStart(false))
					if err != nil {
						return web.Abort(http.StatusInternalServerError)
					}
					out := make([]string, len(preview))
					for i, tm := range preview {
						out[i] = tm.Format(time.RFC3339)
					}
					return web.JSON(map[string]any{
						"summary": summary,
						"preview": out,
					})
				})
			},
		},
	})

	res := client.PostJSON("/api/series", map[string]any{
		"rrule": "DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,FR;COUNT=3",
	})
	res.AssertStatus(http.StatusOK)
	res.AssertJSONPath("summary", "weekly on Monday and Friday, 3 times")
	res.AssertJSONPath("preview.0", "2026-01-05T09:00:00Z")

	// Infinite rule rejected at validation time
	resInf := client.PostJSON("/api/series", map[string]any{
		"rrule": "FREQ=DAILY",
	})
	resInf.AssertStatus(http.StatusUnprocessableEntity)
}
