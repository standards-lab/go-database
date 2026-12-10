# Changelog

All notable changes to `github.com/standards-lab/go-database` are documented here. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html). This changelog covers the base module
only; the `postgres` and `postgres/pgvector` sub-modules each keep their own.

## [Unreleased]

## [v0.14.0] - 2026-12-10

### Changed

- **Breaking:** The `go-core` requirement is v0.15.0. Its v0.13.0 changes `EventKind.Raise` to take
  an `event.RaiseOptions`, so an importer that calls it changes with this upgrade; its v0.15.0
  adds `event.EncodeJSON` and `event.DecodeJSON`. The module's own API is unchanged.
- **Breaking:** The `sqlate` requirement is v0.9.0. Its counted page counts with a one-row
  aggregate beside the page instead of a window, reserves `sqlate_row` beside `sqlate_total`, and
  makes `sqltest.WithTotal` append both columns, so an importer that reads or scripts a counted
  page changes with this upgrade. The module's own API is unchanged.
- Each package's unit tests sit in its `test/` directory as an external test package
  (`<pkg>/test/*_test.go`); the root package's are in `test/`. The tests of `admin` and `sweep` that
  use an `export_test.go` hook stay beside it, and the fixtures both of a package's test packages
  share sit in the internal packages `internal/admintest` and `internal/sweeptest`. No exported API
  changes.
- The repository's check runs as step scripts in `scripts/check/` (`go.sh`, `lints.sh`), which
  `mise run check` runs in turn.
- Agent tasks live in `.agent/mise-tasks/`, loaded only by the `agent` profile (`mise.agent.toml`,
  under `MISE_ENV=agent`): one task per check step, and `test`, `vet`, and `lint`. The inline
  `build`, `test`, `vet`, and `lint` tasks are removed; a person's other tasks are unchanged.
- `mise run currency` and `mise run upgrade` run the shared `scripts/currency.sh`, the script
  sqlate's, go-core's, and go-storage's run. It reports each module's go directive, its toolchain
  line, and its direct and Go tool requirements, not every indirect requirement.
- CI's `integration` job runs `mise run acceptance`, the `postgres/pgvector` integration tier
  against the compose PostgreSQL, on every push to `main` and on manual dispatch, not on pull
  requests. `mise run integration` runs the tier with `GOWORK=off`, against the required tags.

## [v0.13.0] - 2026-11-24

### Added

- `admin.Status.Extensions` (`extensions` in JSON), one `admin.ExtensionStatus` per extension
  declaration the migrator manages, in declared order: its name, whether it is removed, the
  installed version and the database's default version (each empty when absent), and whether it
  is pending. The list is empty, never nil, when no extension is declared.
- `Service.Start` logs each pending extension as `extension pending; applying`, with its name and
  its installed and default versions, beside the pending sets before it applies them.

### Changed

- `Status.Ready`, and the service's readiness with it, is false while any extension declaration
  does not match the database: one pending, one the database does not offer, or one with no
  update path from its installed version to the default.
- `migrate.ErrExtensionUnavailable` and `migrate.ErrNoUpdatePath`, from `Service.Start`,
  `Service.Verify`, and the schema verbs, wrap in `admin.ErrConflict` with the migrate sentinel
  still in the chain, and mark the service not ready.
- The `sqlate` requirement is v0.8.0, which adds database extension declarations to `migrate`:
  `migrate.Options.Extensions`, `Migrator.Extensions`, the `migrate.ExtensionCatalog` dialect
  capability, and the `ErrExtensionUnavailable` and `ErrNoUpdatePath` sentinels.

## [v0.12.0] - 2026-11-11

The sweeper's configuration is a trailing Options struct, not variadic option functions:
`sweep.New` takes a `sweep.Options`, whose zero value keeps the defaults. The requirements move
to go-core v0.12.0 and sqlate v0.7.0, which make the same change to their own constructors and
transactions.

### Added

- `sweep.Options`, which configures a Sweeper. `Options.Unlocked` runs without claiming the
  reclaimers' locks, `Options.Gate` is the gate each pass holds shared, and `Options.OnPass` is
  the hook each `sweep.Pass` is reported to; a nil `Gate` or `OnPass` keeps its default, no gate
  and a failed pass logged at warn.

### Changed

- **Breaking:** `sweep.New(db, regs, shutdown, logger, opts)` takes a trailing `sweep.Options` in
  place of variadic `sweep.Option` values. A call with no option passes `sweep.Options{}`.
- **Breaking:** The `go-core` requirement is v0.12.0, which pulls its options break into an
  importer's build: `reactor.New` takes a trailing `reactor.Options` and `event.NewRecorder` an
  `event.Options` in place of variadic option values, `reactor.CancelWithin` returns a
  `time.Duration` for `reactor.Options.CancelAfter`, and `reactor.Option`, `reactor.CancelAfter`,
  `event.Option`, `event.Clock`, and `event.IDs` are removed.
- **Breaking:** The `sqlate` requirement is v0.7.0, which pulls its transaction-options break
  into an importer's build: `DB.Begin`, `DB.Transact`, and `Transact` take a trailing
  `*sql.TxOptions` in place of variadic `TxOption` values, nil for a default transaction;
  `Beginner.Begin` has `DB.Begin`'s new signature; and `TxOption`, `Isolation`, and `ReadOnly`
  are removed.

### Removed

- **Breaking:** `sweep.Option` and the `sweep.Unlocked`, `sweep.Gated`, and `sweep.OnPass`
  option functions, with no aliases. Set `sweep.Options.Unlocked`, `sweep.Options.Gate`, and
  `sweep.Options.OnPass`.

### Migrating from v0.11.0

- **A sweeper's options become one `sweep.Options` value.** Leave `Gate` or `OnPass` nil for
  its default.

  ```go
  // v0.11.0
  s, err := sweep.New(db, regs, shutdown, logger)
  s, err := sweep.New(db, regs, shutdown, logger, sweep.Unlocked())
  s, err := sweep.New(db, regs, shutdown, logger, sweep.Gated(gate), sweep.OnPass(hook))

  // v0.12.0
  s, err := sweep.New(db, regs, shutdown, logger, sweep.Options{})
  s, err := sweep.New(db, regs, shutdown, logger, sweep.Options{Unlocked: true})
  s, err := sweep.New(db, regs, shutdown, logger, sweep.Options{Gate: gate, OnPass: hook})
  ```

- **go-core and sqlate calls follow their own changelogs.** go-core v0.12.0's and sqlate
  v0.7.0's "Migrating" sections show the `reactor.New`, `event.NewRecorder`, `Begin`, and
  `Transact` forms.

## [v0.11.0] - 2026-11-11

### Changed

- **Breaking:** The `go-core` requirement is v0.11.0, which pulls its graph and lifecycle break
  into an importer's build. `graph.Scope.After` is removed: a node's order-only edges are
  declared at `Define` with `graph.After`. `graph.Graph.Observe` takes `func(graph.Ref)` in
  place of `func(string)`. `Define`, `Value`, `Fresh`, and `Group` panic on a node name
  containing a comma or a newline. `graph.Dependency` gains a `Ref` field, so an unkeyed
  `Dependency` literal no longer compiles. A `Monitored` value's runtime failure ends the run as
  `run: <node>: <error>`, naming its node.
- The `sqlate` requirement is v0.6.1, whose `migrate` no longer deadlocks a starter waiting for
  the migration lock while the holder runs a non-transactional `CREATE INDEX CONCURRENTLY`.
- The `admin` package comment orders a node after the schema service with `graph.After` on its
  `Define` line, in place of `Scope.After`.

## [v0.10.0] - 2026-10-15

### Added

- The `sweep` package: `sweep.Sweeper` runs a service's reclaimers as one go-core reactor.
  `sweep.Reclaimer` is `Pass(ctx, budget) (more bool, err error)`, which go-messaging's
  retention satisfies structurally, as does an adapter over blobfs's sweep.
  `sweep.New(db, regs, shutdown, logger, opts...)` takes the explicit list of `sweep.Registration`s, each a name, a reclaimer, and a
  `sweep.Policy` (interval, budget), and refuses an empty list, an empty or repeated name, a nil
  reclaimer, a non-positive interval, budget, or shutdown, and a dialect without
  `sqlate.TryLocker` (`sweep.ErrNoTryLocker`) unless `sweep.Unlocked()`, before any I/O. The
  reactor ticks at the smallest interval; each delivery runs every reclaimer due by its interval
  or nudged by name with `Sweeper.Nudge`, and every reclaimer at start. A cycle claims the
  advisory lock `sweep.<name>` without waiting, runs no pass when another process holds it, and
  otherwise passes at the budget while a pass reports more, whether or not it failed; a pass's
  error is reported and ends neither the cycle nor the reactor. A cycle runs for at most its
  reclaimer's interval, then yields to the other due reclaimers and stays due, so a backlog
  drains interleaved with them. `sweep.Gated` holds a gate shared for each pass, `sweep.OnPass`
  sets the hook each `sweep.Pass` is reported to (by default a failed pass is logged at warn),
  and the drain starts no further pass. `Sweeper` is a lifecycle Starter, Stopper,
  ReadinessChecker, and Monitored through its reactor.

### Changed

- The `sqlate` requirement is v0.6.0, which adds the `sqlate.TryLocker` dialect capability and
  `sqltest.LockingDialect`, its scriptable stub.

## [v0.9.0] - 2026-10-14

### Added

- `admin.Options.OnReset`, a `func(ctx context.Context, state string) error` hook that
  `Service.Reset` calls once, after every set is applied and before the state's seed set, with
  the state it resolved. A hook error stops the reset before the seed, as `reset hook: <err>`,
  leaving the schema applied and unseeded. Start, Seed, and the schema verbs never call it, and
  a nil hook leaves Reset as it was. `Service.Reset` states that its revert drops everything the
  consumer's sets hold, an outbox's unpublished rows included.

### Changed

- **Breaking:** The `go-core` requirement is v0.10.0. An importer whose graph holds a value with
  `Ready() bool` and no `Start` loses that value's readiness check, since the requirement pulls
  go-core v0.8.0's narrower `Coordinator.Checks` into its build. `*database.DB` and
  `*admin.Service` have `Start`, so their checks remain.

## [v0.8.0] - 2026-10-09

### Changed

- **Breaking:** The `go-core` requirement is v0.7.0 and the `sqlate` requirement v0.5.0, whose
  `query.Scanner` and `query.Scalar` return every `time.Time` in `time.UTC`, whatever
  `time.Local` is. An importer still on go-core's `lifecycle.Service`, `Add`, or stages breaks,
  since the requirements pull go-core v0.6.0's lifecycle into its build.
- `*database.DB` joins a graph-backed `lifecycle.Coordinator` as a node's value: the Coordinator
  infers from its methods that it is a `Starter`, a `Stopper`, and a `ReadinessChecker`, so it
  needs no adapter. Under the Coordinator, `Shutdown` also follows a failed `Start`, which `DB`
  already handles safely.
- `*admin.Service` joins the same way as a `Starter` and a `ReadinessChecker`; its node uses the
  pool's node, which orders it above the pool. The package comments show graph registration in
  place of `lc.Add(lifecycle.Service{...})`.

## [v0.7.0] - 2026-09-30

### Removed

- **Breaking:** `admin.Register` and `admin.Stage`. The consumer declares the service on its
  coordinator at the stage its own stage table names:
  `lc.Add(lifecycle.Service{Name: "schema", Stage: <stage>, Start: svc.Start, Check: svc})`.

### Changed

- The `go-core` requirement is v0.5.0; the integer overrides use its `config.SetFromEnv`.
- **Breaking:** `database.ErrConnectionFailed` is `sqlate.ErrConnectionFailed`, one sentinel for
  a failure to reach the database, whether the pool or a session raised it.
- **Breaking:** `Service.Force` refuses a version that is not one of the named set's migrations
  with `admin.ErrValidation`, before any I/O. It returned the migrator's
  `migrate.ErrVersionNotFound` before.
- **Breaking:** `Service.Ready` reports the schema alone: every set's history clean and current.
  A seeder whose statements do not prepare fails `Verify` and `Start` but no longer clears it,
  and `Start` sets it once, when every step has passed.
- `Service.Reset` with an empty state resets to the configured `Options.Seed` set, as
  `Service.Seed` does. It refused with `admin.ErrSeedDisabled` before.
- `Service.States` returns a copy of the seeder's list.
- The `admin.Seeder` contract states that `Seed` stays idempotent when replicas seed at once.
- Each package comment lists the package's API, and each contract is stated once, on its symbol.

### Added

- `admin.ErrConflict` wraps every refusal the schema's state causes (dirty, pending, a history
  its set does not carry, a migration with no down, a set order the migrator forbids), with the
  `migrate` sentinel kept in the chain.
- `database.Config.Finalized` reports whether `Finalize` has filled every field `New` reads; the
  providers check it.
- `database.DB.ConnTimeout` returns the configured `conn_timeout`.
- Once `Start` has succeeded, a not-ready `Service.Ready` verifies the schema itself, one probe
  at a time, at most once per five seconds, and bounded by the pool's `conn_timeout`, so a
  replica whose schema is corrected out of band returns to rotation. A probe's clean finding
  yields to any operation that determined the schema while it read.

### Fixed

- An admin operation that failed without determining the schema's state, such as a cancelled
  `GET` of the schema's status or a lost connection, cleared `Service.Ready`, taking the replica
  out of rotation until another operation found the schema current. Ready now changes only on a
  determined state.
- A misspelled `Options.Seed` failed `Start` only after it had applied pending migrations; it
  now fails before `Start` reads the schema.

## [v0.6.2] - 2026-09-29

### Changed

- `admin.Stage`'s documentation states what it asks of a consumer, the pool registered at stage 0,
  and no longer names a stage for the consumer's domains to verify their statements at; the
  consumer chooses it.

## [v0.6.1] - 2026-09-24

### Changed

- The `sqlate` requirement is v0.4.1, whose `Force` writes a set's whole history prefix through
  the version. On v0.4.0, `Service.Force` forcing a set with more than one migration from 0 back
  to its head left a history every later `Status`, `Verify`, `Up`, `Down`, and `Reset` refused
  with `migrate.ErrUnknownVersion`. The service's own code is unchanged.

## [v0.6.0] - 2026-09-24

The admin service administers a migrator running several migration sets, such as a library's
shipped set beneath the consumer's own. The first such set is `blobfs`'s.

### Changed

- The `sqlate` requirement is v0.4.0, whose migrator runs one or more `migrate.Set`s, each over
  its own history table.
- **Breaking:** `admin.Status` is `{Ready, Sets}`: one `admin.SetStatus` per set, in declared
  order, with its name, history table, head, latest version, dirty mark, pending versions, and
  migrations. Ready is true when every set is clean and complete. A dirty set's pending
  versions are the ones above its dirty head; the single-set status reported none.
- `Service.Status` returns the migrator's error, naming the set, when a history carries a row
  its set does not, and clears Ready. It reported that history as not ready before.
- **Breaking:** `Service.Down`, `Service.Steps`, and `Service.Force` take the name of the set
  they act on. `Force(ctx, set, version)` is the repair for a dirty set.
- `Service.Reset` reverts every set, the last declared first, dropping each history table, then
  applies every set and seeds the named state. It reverted only the one set before.
- `Service.Start` logs the pending migrations set by set before it applies them, and each set's
  head once current.

### Added

- `admin.ErrUnknownSet`, returned before any I/O when a verb names no set or a set the migrator
  does not run.
- `admin.SetStatus`.

## [v0.5.0] - 2026-09-07

### Changed

- **Breaking:** `admin.Seeder` is a mechanism over named sets: `States() []string` lists the
  names it declares and `Seed(ctx, state)` applies one. A set is the data a deployment or a
  scenario starts from, declared by the consumer, applied idempotently.
- **Breaking:** `admin.Options.Seed` is a state name, the set that applies at every startup once
  the schema is current; empty applies none. A name without a `Seeder` panics; a name the seeder
  does not declare fails startup with `ErrUnknownState`.
- **Breaking:** `admin.Service.Seed` takes a state name; empty applies the configured set.
  `ErrSeedDisabled` now means no seeder, or no set named or configured.

### Added

- `admin.Service.Reset`: the transition to a named state. It reverts every applied migration,
  applies the whole set, and seeds the state's set, each through the function the verbs run,
  and returns a `Transition` with the state, the refreshed `Status`, and the rows seeded. It
  is destructive, in the class of `Down` and `Force`.
- `admin.Service.States` lists the seeder's declared names; `admin.ErrUnknownState` classifies
  an undeclared name, refused before any I/O.

## [v0.4.0] - 2026-09-04

The module is reduced to the SQL infrastructure service over the `sqlate` library
(`github.com/standards-lab/sqlate`), which owns everything from the `.sql` file to the scanned
row. A composition root wraps the pool this module constructs with `sqlate.Wrap` and the engine's
dialect from `sqlate/postgres`, compiles its statements through `sqlate/query`, and migrates
through `sqlate/migrate`.

### Changed

- **Breaking:** the `ast`, `operation`, `exec`, and `seed` packages are removed. Authored SQL
  files over `sqlate/query` replace the statement vocabulary and the runners; `sqlate/migrate`
  and a consumer's own seed statements replace `seed`.
- **Breaking:** the `Session`, `Tx`, and `Dialect` types, `ExecTx`, and the `Provider` constant
  are removed, with the `DB.Dialect`, `DB.Begin`, `DB.QueryContext`, `DB.QueryRowContext`, and
  `DB.ExecContext` methods. The `sqlate` package owns the session and the dialect.
- **Breaking:** the four constraint-class sentinels, `ConstraintError`, and `ErrVersionMismatch`
  are removed. The `sqlate` package owns the constraint classes and `sqlate/query` the version
  mismatch; the `sqlate/postgres` dialect classifies driver errors inside the session.
- **Breaking:** `New` is `New(conn *sql.DB, cfg Config) *DB`. It panics on an unfinalized
  config or a nil pool, the wiring rule the package comment now states.
- The `build` task and the CI build step run each module with `GOWORK=off`, so a pin that no
  longer builds fails rather than being masked by the committed `go.work`.

### Added

- `admin`: the database admin service. `New` takes the pool's lifecycle object, the `sqlate`
  session, a prebuilt `migrate.Migrator`, and the pattern catalog; `Options` carries a
  `Seeder`, a `Registry` of compiled statements, a logger, and the seed switch. `Register`
  declares the service at lifecycle `Stage` 1; `Start` verifies the history, applies a pending
  set, verifies the seeder, and seeds when enabled. `Verify`, `Status`, `Up`, `Down`, `Steps`,
  `Force`, and `Seed` are triggers over the library's functions; `Catalog` and `Statements`
  read build-time state; `Diagnose` pings, reads the server's version through the dialect's
  optional `Versioner` capability, and reports the pool's counters.
- The base module requires `github.com/standards-lab/sqlate` v0.1.0, a standard-library-only
  module.

## [v0.3.0] - 2026-08-28

### Changed

- **Breaking:** the `query` package is reorganized into the library's layer ontology. The
  statement layer is now `ast` — the standard-SQL AST and its renderer — and the contract
  layer moves to the new `operation` package: `Projection` (with `Field` and the builders),
  `Directives`, and the typed field-contract errors. Statements render with
  `Render(d) (ast.SQL, error)` in place of `SQL(d) (string, []any, error)`; `ast.SQL` is the
  rendered unit (`Text`, `Args`). The list operation is `Projection.List`, returning the
  `List` envelope (`Count`, `Page`) in place of `Statements`.
- **Breaking:** the `Query` interface narrows to the query expressions — `Select` and
  `Compound`, the statements valid inside a CTE, a derived table, a subquery, and
  `INSERT ... SELECT` — enforced at compile time; the write statements never implement it.
- Rendering validates before it emits, at every scope: each statement, clause, and loop
  iteration checks the invariants decidable at its entry before its first write, so the
  outermost defect wins under the first-failure rule.

### Added

- `ast` — the write statements `Insert`, `Update` (with `Assignment`), and `Delete`: plain
  table names, operand-lifting values, the same predicate trees for WHERE, rendering only at
  the outermost position. The `Returning` clause is the first declared-native feature:
  rendered only through the `ReturningRenderer` capability, failing with the typed
  `UnsupportedFeatureError` on a dialect without it — the capability pattern's second
  direction beside `PagingRenderer`'s standard-emission override. `Writer` gains `Column`;
  `Expression` gains `Empty`.
- `operation` — the query side's single-row read `Projection.One`, resolving the field and
  its typed unknown-field error at the library; the promoted structural builders `Columns`
  and `Fields`; the promoted `RecursivePath` computed-field pattern; and the command side:
  `Insertion` (the identity-returning insert), `GuardedUpdate` and `GuardedDelete` on the
  optimistic-concurrency contract, with `Guard` naming the consumer's version column and
  expected version, and the `Guarded` command-and-check envelope in pure standard SQL.
- `exec` — the execution layer, the only layer touching database/sql at runtime: `Scan`, the
  query runners `List`, `One`, and `Query` over the new `Session` seam, and the command
  runners `Insert` (returning `Identity`), `Update` (returning the deterministic new
  version), and `Delete`, mapping guard outcomes to `sql.ErrNoRows` and
  `ErrVersionMismatch` and routing every driver error through the dialect's `MapError`.
- `database` — the `Session` interface implemented by `DB` and the new `Tx`; `Begin`,
  `ExecTx` as the unit-of-work helper, and `Tx.Commit` mapping commit errors through the
  dialect, so violations deferred to COMMIT are classified. The error taxonomy grows the
  four constraint-class sentinels (`ErrUniqueViolation`, `ErrForeignKeyViolation`,
  `ErrCheckViolation`, `ErrNotNullViolation`), `ErrVersionMismatch`, and `ConstraintError`
  carrying the constraint name while unwrapping to both the class and the driver error.

## [v0.2.0] - 2026-08-25

### Added

- `query` — the persistence query vocabulary: standard SQL composed as Go values, rendered
  through the provider's `Dialect`, in two levels. The composition core is a sealed
  standard-SQL AST — expressions (`Col` preserving identifier parts, `Raw` as the deliberate
  escape hatch, `Val`, `Fn`), predicates with the full comparison suite (`Eq` through `Le`,
  `Like`, `In` with values or a subquery, null tests, `And`/`Or`/`Not`), joins, recursive
  CTEs, and set operations — with `Select` and `Compound` as struct values rendered by one
  walker: placeholders through `Dialect.Placeholder`, bound arguments in encounter order, and
  a structural defect wrapping the `ErrInvalidStatement` sentinel. Portability is structural:
  table aliases render without `AS`, compound branches without parentheses, `WITH` belongs to
  the outermost statement, and paging is the bound SQL:2008 `OFFSET/FETCH` form under a
  required ORDER BY. Where an engine lacks a standard form, an optional dialect extension
  renders it — `PagingRenderer`, with `Writer` as its surface, is the first — and the
  `Dialect` interface itself is unchanged. The read vocabulary sits on top: `Projection`
  (name-to-expression fields, one key field, hoisted CTEs) and `Directives` (1-based page,
  sorts, operator-keyed filters, plus a composed `Predicate` door) lower onto the core through
  `Projection.Statements`, which returns the count and page statements over one WHERE clause.
  An unknown field or operator is a typed error the consumer maps — `UnknownFieldError`,
  `UnknownOperatorError` — and the key field joins every ORDER BY as the tie-breaker, so
  offset paging is stable.

## [v0.1.1] - 2026-08-24

### Changed

- The go-core pin moves to v0.3.0, which adds the `process` package and builds on Go 1.27.
  Nothing in the module uses the new package; the pin is the committed steady state for
  consumers building on this release.
- The module builds on Go 1.27 (from 1.26), aligning it with the rest of the standard's
  modules.

## [v0.1.0] - 2026-08-19

The first release of the database capability: the `database` and `seed` packages. The module
depends on the standard library and `github.com/standards-lab/go-core v0.1.0`.

### Added

- `database` — the SQL data layer's dialect-neutral core. `database.New` wraps a
  provider-constructed `*sql.DB` with the provider's `Dialect` and a finalized `Config`, applying
  the pool settings; `Start` and `Shutdown` carry the `go-core` lifecycle hook signature and
  register as bare method values; `Ready` satisfies `lifecycle.ReadinessChecker` structurally
  with a live ping bounded by `conn_timeout`, so a readiness probe reflects the database now
  rather than its state at boot. Two sentinels, `ErrNotReady` and `ErrConnectionFailed`, wrap in
  the dual form `fmt.Errorf("%w: %w", sentinel, err)`; `sql.ErrNoRows` is never mapped. The
  `Dialect` interface (name, placeholder renderer, error mapper) is everything a provider
  implements for the base; `MapError` returns the error unchanged. `Config` keeps discrete
  fields so the password alone rides the secrets layer; `Port` has no base default, because the
  default port is a provider fact.
- `seed` — a seed runner over what only the consumer knows: the seed file system, a typed load
  function per table, and the step order. `Table` binds a seed file to a load function as an
  opaque `Step`; `Run` executes the steps in order, each in its own transaction, selecting the
  decode `Format` by file extension and logging each step applied. Formats register at
  construction, with no registry and no `init`; the strict `JSON` format ships with the package,
  so an unknown field or trailing content in a curated seed file fails the decode. Idempotency
  stays in the load function's SQL, where the conflict target is known.

[Unreleased]: https://github.com/standards-lab/go-database/compare/v0.14.0...HEAD
[v0.14.0]: https://github.com/standards-lab/go-database/compare/v0.13.0...v0.14.0
[v0.13.0]: https://github.com/standards-lab/go-database/compare/v0.12.0...v0.13.0
[v0.12.0]: https://github.com/standards-lab/go-database/compare/v0.11.0...v0.12.0
[v0.11.0]: https://github.com/standards-lab/go-database/compare/v0.10.0...v0.11.0
[v0.10.0]: https://github.com/standards-lab/go-database/compare/v0.9.0...v0.10.0
[v0.9.0]: https://github.com/standards-lab/go-database/compare/v0.8.0...v0.9.0
[v0.8.0]: https://github.com/standards-lab/go-database/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/standards-lab/go-database/compare/v0.6.2...v0.7.0
[v0.6.2]: https://github.com/standards-lab/go-database/compare/v0.6.1...v0.6.2
[v0.6.1]: https://github.com/standards-lab/go-database/compare/v0.6.0...v0.6.1
[v0.6.0]: https://github.com/standards-lab/go-database/compare/v0.5.0...v0.6.0
[v0.5.0]: https://github.com/standards-lab/go-database/compare/v0.4.0...v0.5.0
[v0.4.0]: https://github.com/standards-lab/go-database/compare/v0.3.0...v0.4.0
[v0.3.0]: https://github.com/standards-lab/go-database/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/standards-lab/go-database/compare/v0.1.1...v0.2.0
[v0.1.1]: https://github.com/standards-lab/go-database/compare/v0.1.0...v0.1.1
[v0.1.0]: https://github.com/standards-lab/go-database/releases/tag/v0.1.0
