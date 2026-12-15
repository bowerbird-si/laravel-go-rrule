package rrule_test

import (
	"fmt"
	"log"

	"github.com/bowerbird-si/laravel-go-rrule"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	rule, err := rrule.Parse("DTSTART:20260105T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE,FR;COUNT=4")
	if err != nil {
		log.Fatal(err)
	}

	dates, err := rule.Occurrences(0)
	if err != nil {
		log.Fatal(err)
	}
	for _, d := range dates {
		fmt.Println(d.Format("2006-01-02 15:04"))
	}

	desc, err := rule.HumanReadable(rrule.WithIncludeStart(false))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(desc)
	// Output:
	// 2026-01-05 09:00
	// 2026-01-07 09:00
	// 2026-01-09 09:00
	// 2026-01-12 09:00
	// weekly on Monday, Wednesday and Friday, 4 times
}
