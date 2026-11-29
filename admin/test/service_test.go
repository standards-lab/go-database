package admin_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/lifecycle"
	"github.com/standards-lab/go-database"
	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/go-database/internal/admintest"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"
)

var (
	locked   = sqltest.Response{}
	created  = sqltest.Response{}
	unlocked = sqltest.Response{Columns: []string{"unlock"}, Rows: [][]driver.Value{{true}}}
)

func applying() []sqltest.Response {
	rs := []sqltest.Response{locked, created, admintest.History()}
	for _, m := range admintest.Migrations {
		if m.Transactional {
			rs = append(rs, sqltest.Response{}, sqltest.Response{})
		} else {
			rs = append(rs, sqltest.Response{}, sqltest.Response{}, sqltest.Response{})
		}
	}
	return append(rs, unlocked)
}

func resetting() []sqltest.Response {
	rs := []sqltest.Response{locked, created, admintest.Applied()}
	for _, s := range slices.Backward(admintest.Migrations) {
		if s.Transactional {
			rs = append(rs, sqltest.Response{}, sqltest.Response{})
		} else {
			rs = append(rs, sqltest.Response{}, sqltest.Response{}, sqltest.Response{})
		}
	}
	return append(rs, sqltest.Response{}, unlocked)
}

func current() []sqltest.Response {
	return []sqltest.Response{admintest.Exists(true), admintest.Applied()}
}

type fakeSeeder struct {
	verifyErr error
	seedErr   error
	states    []string
	verified  int
	seeded    []string
}

func (f *fakeSeeder) Verify(context.Context) error { f.verified++; return f.verifyErr }

func (f *fakeSeeder) States() []string {
	if f.states == nil {
		return []string{"default"}
	}
	return f.states
}

func (f *fakeSeeder) Seed(_ context.Context, state string) (admin.Seeded, error) {
	f.seeded = append(f.seeded, state)
	if f.seedErr != nil {
		return nil, f.seedErr
	}
	return admin.Seeded{"things": 2}, nil
}

var (
	_ lifecycle.Starter          = (*admin.Service)(nil)
	_ lifecycle.ReadinessChecker = (*admin.Service)(nil)
)

type fixture struct {
	service *admin.Service
	rec     *sqltest.Recorder
	seeder  *fakeSeeder
}

func newFixture(t *testing.T, d sqlate.Dialect, opts admin.Options, responses ...sqltest.Response) fixture {
	t.Helper()
	return newSetsFixture(t, []migrate.Set{{Name: "app", Migrations: admintest.Migrations}}, d, opts, responses...)
}

func newSetsFixture(t *testing.T, sets []migrate.Set, d sqlate.Dialect, opts admin.Options, responses ...sqltest.Response) fixture {
	t.Helper()
	return newMigratorFixture(t, sets, d, migrate.Options{}, opts, responses...)
}

func newMigratorFixture(t *testing.T, sets []migrate.Set, d sqlate.Dialect, mopts migrate.Options, opts admin.Options, responses ...sqltest.Response) fixture {
	t.Helper()
	var f fixture
	if opts.Seeder != nil {
		f.seeder = opts.Seeder.(*fakeSeeder)
	}
	f.service, f.rec = admintest.New(t, sets, d, mopts, opts, responses...)
	return f
}

func wantPanic(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, want) {
			t.Errorf("panic = %v, want it to contain %q", r, want)
		}
	}()
	fn()
}

func TestNew_PanicsOnWiringDefects(t *testing.T) {
	pool, _ := sqltest.Open(t)
	db := sqlate.Wrap(pool, admintest.Dialect{})
	m, err := migrate.New(db, []migrate.Set{{Name: "app", Migrations: admintest.Migrations}}, migrate.Options{})
	if err != nil {
		t.Fatal(err)
	}
	catalog := query.MustCatalog(query.Patterns())
	base := admintest.Started(t, pool)

	wantPanic(t, "nil pool", func() { admin.New(nil, db, m, catalog, admin.Options{}) })
	wantPanic(t, "nil db", func() { admin.New(base, nil, m, catalog, admin.Options{}) })
	wantPanic(t, "nil migrator", func() { admin.New(base, db, nil, catalog, admin.Options{}) })
	wantPanic(t, "nil catalog", func() { admin.New(base, db, m, nil, admin.Options{}) })
	wantPanic(t, "without a Seeder", func() { admin.New(base, db, m, catalog, admin.Options{Seed: "default"}) })
}

func TestStart_CleanHistoryIsReady(t *testing.T) {
	f := newFixture(t, admintest.Dialect{}, admin.Options{Seeder: &fakeSeeder{}}, admintest.Clean()...)
	if f.service.Ready() {
		t.Fatal("ready before Start")
	}
	if err := f.service.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !f.service.Ready() {
		t.Error("not ready after a clean Start")
	}
	if execs := f.rec.SQL(sqltest.OpExec); len(execs) != 0 {
		t.Errorf("Start wrote: %v", execs)
	}
	if f.seeder.verified != 1 || len(f.seeder.seeded) != 0 {
		t.Errorf("seeder verified %d, seeded %v; want 1, none", f.seeder.verified, f.seeder.seeded)
	}
}

func TestStart_PendingHistoryIsApplied(t *testing.T) {
	responses := slices.Concat([]sqltest.Response{admintest.Exists(false), admintest.Exists(false)}, applying(), admintest.Clean())
	s, rec := admintest.NewService(t, responses...)
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !s.Ready() || rec.Pending() != 0 {
		t.Errorf("ready = %v, pending responses = %d", s.Ready(), rec.Pending())
	}
	if execs := rec.SQL(sqltest.OpExec); !strings.HasPrefix(execs[0], "SELECT lock") {
		t.Errorf("first exec = %q, want the lock", execs[0])
	}
}

func TestStart_DirtyHistoryFailsStartup(t *testing.T) {
	s, rec := admintest.NewService(t, admintest.Exists(true),
		admintest.History([]driver.Value{int64(1), "a", false}, []driver.Value{int64(2), "b", true}))
	err := s.Start(context.Background())
	if !errors.Is(err, migrate.ErrDirty) {
		t.Fatalf("Start = %v, want ErrDirty", err)
	}
	if s.Ready() || len(rec.SQL(sqltest.OpExec)) != 0 {
		t.Error("a dirty schema reported ready or was written to")
	}
}

func TestStart_SeederVerifyFailureClearsReady(t *testing.T) {
	f := newFixture(t, admintest.Dialect{}, admin.Options{Seeder: &fakeSeeder{}}, admintest.Clean()...)
	f.seeder.verifyErr = errors.New("seed statement does not prepare")
	err := f.service.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "does not prepare") {
		t.Fatalf("Start = %v, want the seeder's error", err)
	}
	if f.service.Ready() {
		t.Error("ready after the seeder failed to verify")
	}
}

func TestStatus_ReportsHeadAndPending(t *testing.T) {
	s, rec := admintest.NewService(t, admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false}))
	st, err := s.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Ready || len(st.Sets) != 1 {
		t.Fatalf("status = %+v", st)
	}
	app := st.Sets[0]
	if app.Name != "app" || app.Table != migrate.DefaultTable || app.Version != 1 || app.Latest != 2 || app.Dirty || !slices.Equal(app.Pending, []int{2}) {
		t.Errorf("set = %+v", app)
	}
	if len(app.Migrations) != 2 || !app.Migrations[0].Applied || app.Migrations[1].Applied || app.Migrations[1].Transactional {
		t.Errorf("migrations = %+v", app.Migrations)
	}
	if s.Ready() || rec.Pending() != 0 {
		t.Errorf("ready = %v, pending = %d", s.Ready(), rec.Pending())
	}
}

func TestVerify_RefreshesReady(t *testing.T) {
	s, _ := admintest.NewService(t,
		admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false}),
		admintest.Exists(true), admintest.Applied(),
	)
	err := s.Verify(context.Background())
	if pending, ok := errors.AsType[*migrate.PendingError](err); !ok || !slices.Equal(pending.Versions, []int{2}) {
		t.Fatalf("Verify = %v, want pending [2]", err)
	}
	if s.Ready() {
		t.Error("ready after a pending Verify")
	}
	if err := s.Verify(context.Background()); err != nil || !s.Ready() {
		t.Errorf("second Verify = %v, ready = %v", err, s.Ready())
	}
}

func TestVerbs_ValidateBeforeIO(t *testing.T) {
	s, rec := admintest.NewService(t)
	ctx := context.Background()
	cases := map[string]func() (admin.Status, error){
		"down 0":   func() (admin.Status, error) { return s.Down(ctx, "app", 0) },
		"down -1":  func() (admin.Status, error) { return s.Down(ctx, "app", -1) },
		"steps 0":  func() (admin.Status, error) { return s.Steps(ctx, "app", 0) },
		"force -1": func() (admin.Status, error) { return s.Force(ctx, "app", -1) },
	}
	for name, verb := range cases {
		if _, err := verb(); !errors.Is(err, admin.ErrValidation) {
			t.Errorf("%s = %v, want ErrValidation", name, err)
		}
	}
	if len(rec.Calls()) != 0 {
		t.Errorf("rejected verbs reached the database: %v", rec.Ops())
	}
}

func TestUp_ReturnsRefreshedStatus(t *testing.T) {
	responses := append(applying(), current()...)
	s, rec := admintest.NewService(t, responses...)
	st, err := s.Up(context.Background())
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	if !st.Ready || st.Sets[0].Version != 2 || len(st.Sets[0].Pending) != 0 || !s.Ready() || rec.Pending() != 0 {
		t.Errorf("status = %+v, ready = %v, pending responses = %d", st, s.Ready(), rec.Pending())
	}
}

func TestForce_OutsideTheSetIsRefusedBeforeIO(t *testing.T) {
	s, rec := admintest.NewService(t, admintest.Clean()...)
	ctx := context.Background()
	if err := s.Verify(ctx); err != nil || !s.Ready() {
		t.Fatalf("Verify = %v, ready %v", err, s.Ready())
	}
	calls := len(rec.Calls())
	_, err := s.Force(ctx, "app", 9)
	if !errors.Is(err, admin.ErrValidation) || !strings.Contains(err.Error(), "9") {
		t.Errorf("Force 9 = %v, want ErrValidation naming the version", err)
	}
	if len(rec.Calls()) != calls || !s.Ready() {
		t.Errorf("calls %d -> %d, ready %v", calls, len(rec.Calls()), s.Ready())
	}
}

func TestSteps_AppliesAndReverts(t *testing.T) {
	one := admintest.History([]driver.Value{int64(1), "a", false})
	s, rec := admintest.NewService(t,
		locked, created, admintest.History(), sqltest.Response{}, sqltest.Response{}, unlocked,
		admintest.Exists(true), one,
		locked, created, admintest.Applied(), sqltest.Response{}, sqltest.Response{}, sqltest.Response{}, unlocked,
		admintest.Exists(true), one,
	)
	ctx := context.Background()
	st, err := s.Steps(ctx, "app", 1)
	if err != nil || st.Sets[0].Version != 1 || !slices.Equal(st.Sets[0].Pending, []int{2}) {
		t.Fatalf("Steps +1 = %+v, %v", st, err)
	}
	st, err = s.Steps(ctx, "app", -1)
	if err != nil || st.Sets[0].Version != 1 || st.Ready || s.Ready() {
		t.Fatalf("Steps -1 = %+v, %v; ready %v", st, err, s.Ready())
	}
	if execs := rec.SQL(sqltest.OpExec); !slices.Contains(execs, "CREATE TABLE a (x int)") || !slices.Contains(execs, "DROP INDEX CONCURRENTLY ix") {
		t.Errorf("execs = %q", execs)
	}
	if rec.Pending() != 0 {
		t.Errorf("pending responses = %d", rec.Pending())
	}
}

func TestDown_RevertsAndReportsStatus(t *testing.T) {
	s, rec := admintest.NewService(t,
		locked, created, admintest.Applied(), sqltest.Response{}, sqltest.Response{}, sqltest.Response{}, unlocked,
		admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false}),
	)
	st, err := s.Down(context.Background(), "app", 1)
	if err != nil || st.Sets[0].Version != 1 || !slices.Equal(st.Sets[0].Pending, []int{2}) || st.Ready {
		t.Fatalf("Down 1 = %+v, %v", st, err)
	}
	if execs := rec.SQL(sqltest.OpExec); !slices.Contains(execs, "DROP INDEX CONCURRENTLY ix") || slices.Contains(execs, "DROP TABLE a") {
		t.Errorf("execs = %q", execs)
	}
	if rec.Pending() != 0 {
		t.Errorf("pending responses = %d", rec.Pending())
	}
}

func TestReady_SurvivesAnAbortedOperation(t *testing.T) {
	s, _ := admintest.NewService(t, admintest.Clean()...)
	if err := s.Start(context.Background()); err != nil || !s.Ready() {
		t.Fatalf("Start = %v, ready %v", err, s.Ready())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Status(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Status = %v, want context.Canceled", err)
	}
	if err := s.Verify(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Verify = %v, want context.Canceled", err)
	}
	if _, err := s.Up(ctx); err == nil {
		t.Error("Up under a cancelled context succeeded")
	}
	if !s.Ready() {
		t.Error("an aborted operation cleared Ready over a current schema")
	}
}

func TestReady_ReverifiesACorrectedSchema(t *testing.T) {
	s, rec := admintest.NewService(t, slices.Concat(
		admintest.Clean(),
		[]sqltest.Response{admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false})},
		current(),
	)...)
	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if st, err := s.Status(ctx); err != nil || st.Ready {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	if !s.Ready() || rec.Pending() != 0 {
		t.Errorf("ready %v, pending responses %d", s.Ready(), rec.Pending())
	}
	if !s.Ready() {
		t.Error("a verified schema lost Ready")
	}
}

func TestReady_ReverifyIsThrottled(t *testing.T) {
	behind := []sqltest.Response{admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false})}
	s, rec := admintest.NewService(t, slices.Concat(admintest.Clean(), behind, behind)...)
	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := s.Status(ctx); err != nil {
		t.Fatalf("Status: %v", err)
	}
	if s.Ready() || rec.Pending() != 0 {
		t.Fatalf("ready %v, pending responses %d: the probe did not read the schema", s.Ready(), rec.Pending())
	}
	calls := len(rec.Calls())
	if s.Ready() || len(rec.Calls()) != calls {
		t.Errorf("ready %v, calls %d -> %d", s.Ready(), calls, len(rec.Calls()))
	}
}

func TestReady_NoVerifyBeforeStart(t *testing.T) {
	s, rec := admintest.NewService(t)
	if s.Ready() || len(rec.Calls()) != 0 {
		t.Errorf("ready %v, calls %v", s.Ready(), rec.Ops())
	}
}

func TestVerify_SeederFailureLeavesTheSchemaReady(t *testing.T) {
	f := newFixture(t, admintest.Dialect{}, admin.Options{Seeder: &fakeSeeder{}}, admintest.Clean()...)
	f.seeder.verifyErr = errors.New("seed statement does not prepare")
	if err := f.service.Verify(context.Background()); !errors.Is(err, f.seeder.verifyErr) {
		t.Fatalf("Verify = %v, want the seeder's error", err)
	}
	if !f.service.Ready() {
		t.Error("the seeder's failure cleared the schema's Ready")
	}
}

func TestUp_DirtySetIsAConflict(t *testing.T) {
	dirty := admintest.History([]driver.Value{int64(1), "a", false}, []driver.Value{int64(2), "b", true})
	s, _ := admintest.NewService(t, locked, created, dirty, unlocked, admintest.Exists(true), dirty)
	_, err := s.Up(context.Background())
	if !errors.Is(err, admin.ErrConflict) || !errors.Is(err, migrate.ErrDirty) {
		t.Errorf("Up = %v, want ErrConflict and ErrDirty", err)
	}
	if s.Ready() {
		t.Error("ready over a dirty set")
	}
}

func TestDiagnose_FailingPing(t *testing.T) {
	s, rec := admintest.NewService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d, err := s.Diagnose(ctx)
	if !errors.Is(err, database.ErrConnectionFailed) || !strings.HasPrefix(err.Error(), "ping: ") {
		t.Fatalf("Diagnose = %v, want the ping's ErrConnectionFailed", err)
	}
	if d.Dialect != "test" || d.ServerVersion != "" || len(rec.Calls()) != 0 {
		t.Errorf("diagnostics = %+v, calls = %v", d, rec.Ops())
	}
}

func TestDiagnose_ReadsTheVersionThroughTheCapability(t *testing.T) {
	s, rec := admintest.NewService(t, sqltest.Response{Columns: []string{"version"}, Rows: [][]driver.Value{{"TestDB 1.0"}}})
	d, err := s.Diagnose(context.Background())
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if d.Dialect != "test" || d.ServerVersion != "TestDB 1.0" || d.Pool.MaxOpen != 25 || !slices.Equal(d.Namespaces, []string{"sql"}) {
		t.Errorf("diagnostics = %+v", d)
	}
	if queries := rec.SQL(sqltest.OpQuery); !slices.Equal(queries, []string{"SELECT version()"}) {
		t.Errorf("queries = %v", queries)
	}
}

func TestDiagnose_OmitsTheVersionWithoutTheCapability(t *testing.T) {
	f := newFixture(t, sqltest.Dialect{}, admin.Options{})
	d, err := f.service.Diagnose(context.Background())
	if err != nil {
		t.Fatalf("Diagnose: %v", err)
	}
	if d.ServerVersion != "" || len(f.rec.Calls()) != 0 {
		t.Errorf("diagnostics = %+v, calls = %v", d, f.rec.Calls())
	}
}

func TestCatalog_ReadsThePatternsWithoutIO(t *testing.T) {
	s, rec := admintest.NewService(t)
	c := s.Catalog()
	if !slices.Equal(c.Namespaces, []string{"sql"}) || len(c.Patterns) == 0 {
		t.Fatalf("catalog = %v, %d patterns", c.Namespaces, len(c.Patterns))
	}
	for _, p := range c.Patterns {
		if p.Namespace != "sql" || p.Name == "" || p.Tier == "" || p.Slots == nil || p.Text == "" {
			t.Errorf("entry = %+v", p)
		}
	}
	if len(rec.Calls()) != 0 {
		t.Errorf("the catalog read touched the database: %v", rec.Calls())
	}
}

func TestStatements_ReadTheRegistryWithoutIO(t *testing.T) {
	s, rec := admintest.NewService(t)
	inv := s.Statements()
	if len(inv.Domains) != 1 || inv.Domains[0].Name != "ping" || len(inv.Domains[0].Statements) != 1 {
		t.Fatalf("inventory = %+v", inv)
	}
	st := inv.Domains[0].Statements[0]
	if st.Name != "ping" || st.Tier != "standard" || !slices.Equal(st.Params, []string{"n"}) || st.Text == "" {
		t.Errorf("ping = %+v", st)
	}
	if len(rec.Calls()) != 0 {
		t.Errorf("the registry read touched the database: %v", rec.Calls())
	}
}

func TestStatements_NoRegistryReportsNoDomains(t *testing.T) {
	pool, _ := sqltest.Open(t)
	db := sqlate.Wrap(pool, admintest.Dialect{})
	m, err := migrate.New(db, []migrate.Set{{Name: "app", Migrations: admintest.Migrations}}, migrate.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := admin.New(admintest.Started(t, pool), db, m, query.MustCatalog(query.Patterns()), admin.Options{})
	if inv := s.Statements(); inv.Domains == nil || len(inv.Domains) != 0 {
		t.Errorf("inventory = %+v", inv)
	}
}
