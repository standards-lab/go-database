package admintest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/standards-lab/go-database"
	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"
)

// Migrations is the migration set the fixtures run as set "app": version 1
// is transactional, version 2 is not.
var Migrations = []migrate.Migration{
	{Version: 1, Name: "a", Up: "CREATE TABLE a (x int)", Down: "DROP TABLE a", Transactional: true},
	{Version: 2, Name: "b", Up: "CREATE INDEX CONCURRENTLY ix ON a (x)", Down: "DROP INDEX CONCURRENTLY ix"},
}

// Exists is the response to the check for the history table, reporting it
// present when yes.
func Exists(yes bool) sqltest.Response {
	n := int64(0)
	if yes {
		n = 1
	}
	return sqltest.Response{Columns: []string{"count"}, Rows: [][]driver.Value{{n}}}
}

// History is the response to a read of the history table holding rows, each
// a version, a name, and a dirty flag.
func History(rows ...[]driver.Value) sqltest.Response {
	return sqltest.Response{Columns: []string{"version", "name", "dirty"}, Rows: rows}
}

// Applied is the response to a read of the history table with every one of
// [Migrations] applied cleanly.
func Applied() sqltest.Response {
	var rows [][]driver.Value
	for _, m := range Migrations {
		rows = append(rows, []driver.Value{int64(m.Version), m.Name, false})
	}
	return History(rows...)
}

// Clean is the script of a status read over a current schema.
func Clean() []sqltest.Response {
	return []sqltest.Response{Exists(true), Applied()}
}

// Dialect is a sqltest dialect whose lock blocks, whose unlock reports
// whether the lock was held, and which reads the server version.
type Dialect struct{ sqltest.Dialect }

// Lock takes the named lock.
func (Dialect) Lock(ctx context.Context, conn *sql.Conn, name string) error {
	_, err := conn.ExecContext(ctx, "SELECT lock($1)", name)
	return err
}

// Unlock releases the named lock, failing when it was not held.
func (Dialect) Unlock(ctx context.Context, conn *sql.Conn, name string) error {
	var held bool
	if err := conn.QueryRowContext(ctx, "SELECT unlock($1)", name).Scan(&held); err != nil {
		return err
	}
	if !held {
		return errors.New("lock not held")
	}
	return nil
}

// ServerVersion is the query that reads the server's version.
func (Dialect) ServerVersion() string { return "SELECT version()" }

// Registry is a statement registry over fixed entries.
type Registry []admin.Entry

// Registry returns the entries.
func (r Registry) Registry() []admin.Entry { return r }

// Started returns a database over pool, started, and shut down when the
// test ends.
func Started(t *testing.T, pool *sql.DB) *database.DB {
	t.Helper()
	cfg := database.Config{Name: "test"}
	if err := cfg.Finalize(""); err != nil {
		t.Fatal(err)
	}
	base := database.New(pool, cfg)
	if err := base.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Shutdown(context.Background()) })
	return base
}

// New builds an admin service over sets on a pool scripted with responses,
// with a registry holding one compiled statement, and returns it with the
// pool's recorder.
func New(t *testing.T, sets []migrate.Set, d sqlate.Dialect, mopts migrate.Options, opts admin.Options, responses ...sqltest.Response) (*admin.Service, *sqltest.Recorder) {
	t.Helper()
	pool, rec := sqltest.Open(t, responses...)
	db := sqlate.Wrap(pool, d)
	m, err := migrate.New(db, sets, mopts)
	if err != nil {
		t.Fatalf("migrate.New: %v", err)
	}
	catalog := query.MustCatalog(query.Patterns())
	files := fstest.MapFS{"sql/ping.sql": {Data: []byte("--| tier: standard\nSELECT {{n:integer}}")}}
	stmts := catalog.MustCompile(files, "sql", d)
	opts.Registry = Registry{{Name: "ping", Statements: stmts}}
	return admin.New(Started(t, pool), db, m, catalog, opts), rec
}

// NewService builds an admin service over [Migrations] as set "app" with
// [Dialect] and no options, on a pool scripted with responses.
func NewService(t *testing.T, responses ...sqltest.Response) (*admin.Service, *sqltest.Recorder) {
	t.Helper()
	return New(t, []migrate.Set{{Name: "app", Migrations: Migrations}}, Dialect{}, migrate.Options{}, admin.Options{}, responses...)
}
