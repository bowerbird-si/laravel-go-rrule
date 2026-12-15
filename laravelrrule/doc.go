// Package laravelrrule integrates [github.com/bowerbird-si/laravel-go-rrule]
// with Laravel for Go applications.
//
// Install [Package] in [laravel.Options.Packages] to register a per-application
// recurrence [*Service] with a default timezone, locale, custom locale tables,
// and resource limits. Context helpers such as [Parse], [ParseSet], and
// [ParseRFC] inject Laravel's testable application clock via [date.Now], and
// [Rule], [SetRule], and [RFCRule] validate RFC 5545 recurrence strings in form
// requests.
package laravelrrule
