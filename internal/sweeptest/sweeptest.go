package sweeptest

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/standards-lab/go-core/reactor"
	"github.com/standards-lab/go-database/sweep"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"
)

// Try and Unlock are the SQL of the sqltest locking dialect's try-lock and
// unlock, each followed by a space and the lock's name in a recorded call.
const (
	Try    = "SELECT try_lock($1) "
	Unlock = "SELECT unlock($1) "
)

// Flag is the response to a try-lock or an unlock, granting or confirming
// it when b.
func Flag(b bool) sqltest.Response {
	return sqltest.Response{Columns: []string{"ok"}, Rows: [][]driver.Value{{b}}}
}

// Claimed is the script of a lock claimed and released.
func Claimed() []sqltest.Response { return []sqltest.Response{Flag(true), Flag(true)} }

// Result is the outcome a [Reclaimer]'s pass returns.
type Result struct {
	More bool
	Err  error
}

// Reclaimer is a sweep.Reclaimer whose passes return Results in order,
// then a finished pass. Each pass appends "pass " and Name to Log when Log
// is set, and runs Block when it is set, failing with Block's error.
type Reclaimer struct {
	Results []Result
	Block   func(ctx context.Context) error
	Log     *[]string
	Name    string

	mu      sync.Mutex
	budgets []int
}

// Pass records its budget and runs the next scripted result.
func (r *Reclaimer) Pass(ctx context.Context, budget int) (bool, error) {
	r.mu.Lock()
	r.budgets = append(r.budgets, budget)
	if r.Log != nil {
		*r.Log = append(*r.Log, "pass "+r.Name)
	}
	var res Result
	if len(r.Results) > 0 {
		res, r.Results = r.Results[0], r.Results[1:]
	}
	block := r.Block
	r.mu.Unlock()
	if block != nil {
		if err := block(ctx); err != nil {
			return false, err
		}
	}
	return res.More, res.Err
}

// Passes returns the number of passes run.
func (r *Reclaimer) Passes() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.budgets)
}

// Budgets returns the budget of each pass run, in order.
func (r *Reclaimer) Budgets() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.budgets)
}

// Reports records the passes a sweeper reports through [Reports.Hook].
type Reports struct {
	mu  sync.Mutex
	got []sweep.Pass
}

// Hook is a sweep.Options OnPass that records pass.
func (p *Reports) Hook(_ context.Context, pass sweep.Pass) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, pass)
}

// All returns the passes recorded, in order.
func (p *Reports) All() []sweep.Pass {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.got)
}

// Logs captures the text a logger writes.
type Logs struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends p to the captured text.
func (l *Logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// String returns the captured text.
func (l *Logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// Logger returns a text logger that writes to l.
func (l *Logs) Logger() *slog.Logger { return slog.New(slog.NewTextHandler(l, nil)) }

// Waiting is a sweep gate over Gate that sends on Began as each pass begins
// to wait for its shared hold.
type Waiting struct {
	Gate  *reactor.Gate
	Began chan struct{}
}

// Shared signals Began, then waits for a shared hold on Gate.
func (w Waiting) Shared(ctx context.Context) (func(), error) {
	w.Began <- struct{}{}
	return w.Gate.Shared(ctx)
}

// Fixture is a sweeper with its scripted pool, the pool's recorder, and its
// captured logs.
type Fixture struct {
	S    *sweep.Sweeper
	Pool *sql.DB
	Rec  *sqltest.Recorder
	Logs *Logs
}

// Reg registers r under name with interval and budget.
func Reg(name string, r sweep.Reclaimer, interval time.Duration, budget int) sweep.Registration {
	return sweep.Registration{Name: name, Reclaimer: r, Policy: sweep.Policy{Interval: interval, Budget: budget}}
}

// NewFixture builds a sweeper over regs with dialect on a scripted pool,
// logging to the fixture's [Logs].
func NewFixture(t *testing.T, dialect sqlate.Dialect, regs []sweep.Registration, shutdown time.Duration, opts sweep.Options) Fixture {
	t.Helper()
	pool, rec := sqltest.Open(t)
	l := &Logs{}
	s, err := sweep.New(sqlate.Wrap(pool, dialect), regs, shutdown, l.Logger(), opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return Fixture{S: s, Pool: pool, Rec: rec, Logs: l}
}

func locks(rec *sqltest.Recorder) []string {
	var out []string
	for _, c := range rec.Calls() {
		if len(c.Args) == 1 {
			out = append(out, c.SQL+" "+c.Args[0].(string))
		}
	}
	return out
}

// WantLocks checks that the lock calls rec recorded are want, each a [Try]
// or an [Unlock] and a lock's name, and that the script was consumed with
// no rows left open.
func WantLocks(t *testing.T, rec *sqltest.Recorder, want ...string) {
	t.Helper()
	if got := locks(rec); !slices.Equal(got, want) {
		t.Errorf("lock calls = %q, want %q", got, want)
	}
	if rec.Pending() != 0 || rec.RowsLeaked() != 0 {
		t.Errorf("pending = %d, leaked = %d; want 0, 0", rec.Pending(), rec.RowsLeaked())
	}
}

// Await returns the next value from ch, failing the test after five
// seconds without one; what names the value in the failure.
func Await[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// Shutdown shuts s down within five seconds.
func Shutdown(s *sweep.Sweeper) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return s.Shutdown(ctx)
}
