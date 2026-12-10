# Changelog

All notable changes to the PostgreSQL provider (`github.com/standards-lab/go-database/postgres`)
are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the module adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). This
changelog covers this sub-module only; the base module keeps its own.

## [Unreleased]

## [v0.8.0] - 2026-12-10

### Changed

- **Breaking:** The `go-database` requirement is v0.14.0, which requires `go-core` v0.15.0 and
  `sqlate` v0.9.0. go-core's v0.13.0 changes `EventKind.Raise` to take an `event.RaiseOptions`,
  so an importer that calls it changes with this upgrade. The provider's own API is unchanged.
- **Breaking:** Through `go-database` v0.14.0, the `sqlate` requirement is v0.9.0. Its counted page
  counts with a one-row aggregate beside the page instead of a window, reserves `sqlate_row`
  beside `sqlate_total`, and makes `sqltest.WithTotal` append both columns, so an importer that
  reads or scripts a counted page changes with this upgrade. The provider's own API is unchanged.
- go-database's v0.13.0, which this release is the first to require, adds
  `admin.Status.Extensions`, readiness that follows each declared extension, and the
  `ErrConflict` mapping of the extension errors.
- The provider's tests sit in `postgres/test/` as an external test package. No exported API
  changes.

## [v0.7.0] - 2026-11-11

### Changed

- **Breaking:** The `go-database` requirement is v0.12.0, which requires `go-core` v0.12.0 and
  `sqlate` v0.7.0 and pulls their options break into an importer's build: `sweep.New`,
  `reactor.New`, and `event.NewRecorder` take a trailing Options struct, and sqlate's `Begin`
  and `Transact` a trailing `*sql.TxOptions`, in place of variadic option functions, which are
  removed.
- The `pgx` requirement is v5.13.0, which fixes a panic in `Rows.Values` on a server response
  with fewer row values than declared fields
  ([GHSA-w9rp-vfrh-q8vv](https://github.com/jackc/pgx/security/advisories/GHSA-w9rp-vfrh-q8vv)),
  and no longer marks a connection closed while receiving a response as safe to retry, so
  `database/sql` does not repeat a statement that may already have executed.

## [v0.6.0] - 2026-11-11

### Changed

- **Breaking:** The `go-database` requirement is v0.11.0, which requires `go-core` v0.11.0 and
  pulls every go-core break after v0.7.0, the version postgres/v0.5.0 pulled, into an
  importer's build: `lifecycle.Coordinator.Checks` lists a value with `Ready() bool` only when
  it also has `Start` (v0.8.0); `graph.Scope.After` is removed in favor of `graph.After` at
  `Define`; `Observe` takes a `graph.Ref`; a node name may not contain a comma or a newline;
  `graph.Dependency` gains a `Ref` field, so an unkeyed literal no longer compiles; and a
  `Monitored` value's runtime failure ends the run as `run: <node>: <error>` (v0.11.0).
- The `pgx` requirement is v5.12.0, which fixes two high-severity vulnerabilities: SQL injection
  through `SendBatch` in the non-default simple protocol, when a queued query ends in a `--`
  comment without a newline and the next has an attacker-controlled string argument on its
  first line
  ([GHSA-j38q-h3ph-jjpq](https://github.com/jackc/pgx/security/advisories/GHSA-j38q-h3ph-jjpq));
  and a bypass of `require_auth` and `channel_binding=require` without `sslmode=verify-full`,
  which let an impersonating server skip authentication
  ([GHSA-95fj-3fxw-g62g](https://github.com/jackc/pgx/security/advisories/GHSA-95fj-3fxw-g62g)).

## [v0.5.0] - 2026-10-09

### Changed

- **Breaking:** a `timestamptz` read through a pool `New` builds is in `time.UTC`, whatever
  `time.Local` or the session's `TimeZone` is; pgx returned it in `time.Local` before. The
  instant is unchanged. Each connection registers pgx's `TimestamptzCodec` with
  `ScanLocation: time.UTC` as it opens. `timestamp` reads were already in `time.UTC`.
- **Breaking:** The `go-database` requirement is v0.8.0, which requires `go-core` v0.7.0 and
  `sqlate` v0.5.0. An importer still on go-core's `lifecycle.Service`, `Add`, or stages breaks,
  since the requirement pulls go-core v0.6.0's lifecycle into its build.

## [v0.4.0] - 2026-09-30

### Changed

- **Breaking:** requires `github.com/standards-lab/go-database` v0.7.0, whose
  `ErrConnectionFailed` is `sqlate`'s sentinel.
- `New` checks the config with `database.Config.Finalized`, so a config missing any field the
  base reads panics as the base's `New` does; it checked only `ConnTimeout` before.

### Fixed

- A `Host` that is a Unix-socket directory (starting with `/`) failed to parse, because `New`
  joined it into the URL's authority. `New` now passes it, with the port, in the URL's query.

## [v0.3.0] - 2026-09-04

### Changed

- **Breaking:** the provider supplies no dialect. The `dialect` type, its `MapError`
  classification into the base module's constraint classes, and its `ast.ReturningRenderer`
  capability are removed; the `sqlate/postgres` package owns the PostgreSQL dialect, and a
  composition root wraps the pool it constructs with `sqlate.Wrap`. `New` keeps its signature
  and calls the base module's `New(conn, cfg)`.
- **Breaking:** the `Provider` constant is removed with the base module's `Provider` type.
- Requires `github.com/standards-lab/go-database` v0.4.0.

## [v0.2.0] - 2026-08-28

### Added

- `MapError` classifies SQLSTATE class-23 constraint violations into the base package's
  sentinels — unique (23505), foreign-key (23503), check (23514), not-null (23502) — through
  a `ConstraintError` carrying the constraint name pgx exposes structurally; every other
  error, `sql.ErrNoRows` included, passes through unchanged.
- The dialect implements `ast.ReturningRenderer`, the declared-native returning capability,
  emitting the postgres `RETURNING` form for the write statements.

### Changed

- The go-database pin moves to v0.3.0, the release carrying the `ast`/`operation`/`exec`
  layer ontology this provider's capabilities plug into.

## [v0.1.1] - 2026-08-24

### Changed

- The go-database pin moves to v0.1.1, carrying go-core v0.3.0, and the module builds on
  Go 1.27 (from 1.26), aligning it with the rest of the standard's modules. No provider
  changes.

## [v0.1.0] - 2026-08-19

The first release of the PostgreSQL provider, against `github.com/standards-lab/go-database v0.1.0`.

### Added

- **Open and ping**: `postgres.New` constructs the connection pool from a finalized
  `database.Config` over pgx's `database/sql` adapter. `pgx.ParseConfig` runs eagerly, so a
  malformed config is a construction error; the URL is composed with `net/url` and the password
  set post-parse as a field, never entering the string; `Options` keys that name connection
  fields are rejected; the connect timeout is bound to the config's `conn_timeout`. The postgres
  dialect names itself, renders `$n` placeholders, and returns driver errors unchanged;
  classifying constraint violations arrives with the write path. `postgres.Provider` types the
  selection constant.

[Unreleased]: https://github.com/standards-lab/go-database/compare/postgres/v0.8.0...HEAD
[v0.8.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.7.0...postgres/v0.8.0
[v0.7.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.6.0...postgres/v0.7.0
[v0.6.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.5.0...postgres/v0.6.0
[v0.5.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.4.0...postgres/v0.5.0
[v0.4.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.3.0...postgres/v0.4.0
[v0.3.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.2.0...postgres/v0.3.0
[v0.2.0]: https://github.com/standards-lab/go-database/compare/postgres/v0.1.1...postgres/v0.2.0
[v0.1.1]: https://github.com/standards-lab/go-database/compare/postgres/v0.1.0...postgres/v0.1.1
[v0.1.0]: https://github.com/standards-lab/go-database/releases/tag/postgres/v0.1.0
