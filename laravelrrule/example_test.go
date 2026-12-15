package laravelrrule_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rrule/laravelrrule"
	laravel "go.laravel.com"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

type EventForm struct {
	Recurrence string `json:"recurrence"`
}

func (f *EventForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Recurrence, rule.Required, laravelrrule.Rule().FiniteOnly()),
	)
}

func ExampleNew() {
	pkg := laravelrrule.New(func(cfg *laravelrrule.Config) {
		cfg.Timezone = "UTC"
		cfg.Locale = "en"
	})

	opts := laravel.Options{
		Packages: []laravel.Package{pkg},
	}
	if err := laravelrrule.DefaultConfig().Validate(); err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(opts.Packages))
	// Output: 1
}
