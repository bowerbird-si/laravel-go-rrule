// Package rrule parses, validates, expands, and describes RFC 5545 recurrence
// rules (RRULE) and recurrence sets (RSet).
//
// This package is a framework-free Go port of rlanvin/php-rrule v3.0.0. For
// Laravel for Go integration (service registration, testable clock, and form
// validation rules), see the [github.com/bowerbird-si/laravel-go-rrule/laravelrrule]
// package.
//
// All recurrence parsers and expansion loops enforce configurable resource
// limits ([Limits]) so untrusted RFC 5545 strings cannot trigger unbounded CPU
// or memory usage.
//
// Community package, not affiliated with Laravel.
package rrule
