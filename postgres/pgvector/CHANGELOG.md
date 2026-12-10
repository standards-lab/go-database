# Changelog

All notable changes to the pgvector module (`github.com/standards-lab/go-database/postgres/pgvector`)
are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the module adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). This
changelog covers this sub-module only; the base module and the `postgres` provider keep their own.

## [Unreleased]

## [v0.2.0] - 2026-12-10

### Changed

- **Breaking:** The `go-database` requirement is v0.14.0, which requires `go-core` v0.15.0.
  go-core's v0.13.0 changes `EventKind.Raise` to take an `event.RaiseOptions`, so an importer that
  calls it changes with this upgrade. The module's own API is unchanged.
- **Breaking:** The `sqlate` requirement is v0.9.0 and the `sqlate/postgres` requirement v0.10.0.
  A counted page counts with a one-row aggregate beside the page instead of a window, reserves
  `sqlate_row` beside `sqlate_total`, and `sqltest.WithTotal` appends both columns, so an importer
  that reads or scripts a counted page changes with this upgrade. The module's own API is
  unchanged.
- The module's unit and integration tests sit in `postgres/pgvector/test/` as an external test
  package, the integration ones still behind the `integration` build tag; `mise run acceptance`
  runs them there. No exported API changes.

## [v0.1.0] - 2026-11-24

### Added

- `ParseMetric` resolves a distance metric name, matched exactly, to its entry in the metric
  table of sqlate's `postgres/pgvector` v0.1.0, without I/O. `Metric` is an alias of sqlate's
  type. A name outside the table returns an error that wraps `ErrUnknownMetric` and quotes the
  name.

[Unreleased]: https://github.com/standards-lab/go-database/compare/postgres/pgvector/v0.2.0...HEAD
[v0.2.0]: https://github.com/standards-lab/go-database/compare/postgres/pgvector/v0.1.0...postgres/pgvector/v0.2.0
[v0.1.0]: https://github.com/standards-lab/go-database/releases/tag/postgres/pgvector/v0.1.0
