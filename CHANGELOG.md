# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-rrule v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-rrule@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-rrule v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-rrule v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-rrule@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-rrule v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-15

### Changed

- Declared the combined `MIT AND BSD-3-Clause AND Unicode-DFS-2016` licence in `kit.toml` and `README.md`, and shipped `LICENSES/BSD-3-Clause.txt` and `LICENSES/Unicode-DFS-2016.txt` alongside `NOTICE` for the `python-dateutil` algorithmic basis and embedded Unicode CLDR `windowsZones` data.
- Reworded the `rrule.human_readable_custom_path` parity reason in `parity.toml` and `docs/human-readable.md` to use neutral language describing Go behaviour.

## [0.1.0] - 2026-12-15

First release of `laravel-go-rrule`, a Go port of `rlanvin/php-rrule` v3.0.0 with full PHP parity across 215 fixtures (27 covered abilities, 3 documented divergences). Requires `go.laravel.com` v0.3.0 for the `laravelrrule` adapter; the root `rrule` package uses only the Go standard library.

### Added

- **Core `rrule` package (stdlib-only):**
  - `RRule` construction from RFC 5545 strings (`Parse`, `ParseRFC`), typed structs (`New`), and untyped maps (`NewFromMap`), with `Rule()`, `RFCString(includeTz)`, `String()`, `IsFinite()`, `IsInfinite()`, lazy `All() iter.Seq2[time.Time, error]`, `Occurrences`, `OccurrencesBetween`, `OccurrencesAfter`, `OccurrencesBefore`, `NthOccurrenceAfter`, `NthOccurrenceBefore`, `NthOccurrenceFrom`, `At`, `HasOffset`, `Count`, and `OccursAt`.
  - `RSet` combining multiple `RRULE`, `RDATE`, `EXRULE`, `EXDATE`, and immutable nested `*RSet` snapshots (`NewSet`, `ParseSet`, `ParseRFCAsSet`, plus mutators and getters).
  - `HumanReadable` across all 18 upstream locales (`bn`, `cz`, `da`, `de`, `el`, `en`, `es`, `fa`, `fi`, `fr`, `he`, `it`, `ja`, `nl`, `pl`, `pt`, `ru`, `sv`), plus `WithLocale`, `WithFallbackLocale`, `WithoutFallback`, `WithDateFormatter`, `WithCustomLocale`, and formatting toggles.
  - `ParseTimeZone` supporting IANA zones, fixed offsets, and all 137 CLDR Windows timezone mappings (`territory="001"`), plus `ParseDate` and `NormalizeTime`.
  - Configurable `Limits` bounding raw input bytes/lines, part/rule/date counts, nesting depth, materialization counts, aggregate operation steps (`MaxIterations`), intervals, and year range (`[MinYear, MaxYear]`), plus seven native Go fuzz targets with committed corpora.
- **Laravel for Go adapter (`laravelrrule`):**
  - `laravelrrule.Package`, `Config`, `Service`, and context helpers (`From`, `Parse`, `ParseSet`, `ParseRFC`, `HumanReadable`, `IsValid`, `IsValidSet`) wired to Laravel's testable clock (`date.Now`).
  - Form validation rules (`Rule()`, `SetRule()`, `RFCRule()`) with `.FiniteOnly()`, `.Message()`, `.WithLimits()`, and `Implicit()` pre-trim byte/line bounds.
- **Documentation & parity:**
  - Full guide under `docs/` (`getting-started`, `rrule-and-rset`, `human-readable`, `laravel`, `cookbook`, `migrating-from-php`, `security`, `troubleshooting`) and threat model (`design/threat-model.md`).
  - Migration differences from PHP documented in `README.md` and `docs/migrating-from-php.md` (no `ext-intl` dependency, in-memory `WithCustomLocale` instead of filesystem paths, stateless lazy iteration without `clearCache()`, fixed-layout date parsing, fixed `"en"` default locale, strictly chronological deduplicated DST gap emission, immutable nested `RSet` snapshots, and explicit resource bounds).
