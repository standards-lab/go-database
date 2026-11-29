package sweep_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/standards-lab/go-core/reactor"
	"github.com/standards-lab/go-database/internal/sweeptest"
	"github.com/standards-lab/go-database/sweep"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"
)

func TestNew_RefusesBeforeAnyIO(t *testing.T) {
	r := &sweeptest.Reclaimer{}
	cases := []struct {
		name     string
		dialect  sqlate.Dialect
		regs     []sweep.Registration
		shutdown time.Duration
		opts     sweep.Options
		want     string
		is       error
	}{
		{name: "no reclaimers", want: "no reclaimers"},
		{name: "empty name", regs: []sweep.Registration{sweeptest.Reg("", r, time.Minute, 1)}, want: "no name"},
		{name: "duplicate name", regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, 1), sweeptest.Reg("a", r, time.Minute, 1)}, want: `"a" is registered twice`},
		{name: "nil reclaimer", regs: []sweep.Registration{sweeptest.Reg("a", nil, time.Minute, 1)}, want: `"a" is nil`},
		{name: "zero interval", regs: []sweep.Registration{sweeptest.Reg("a", r, 0, 1)}, want: "interval must be positive"},
		{name: "negative interval", regs: []sweep.Registration{sweeptest.Reg("a", r, -time.Second, 1)}, want: "interval must be positive"},
		{name: "zero budget", regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, 0)}, want: "budget must be positive"},
		{name: "negative budget", regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, -1)}, want: "budget must be positive"},
		{name: "zero shutdown", regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, 1)}, shutdown: -1, want: "shutdown must be positive"},
		{name: "no try-lock", dialect: sqltest.Dialect{}, regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, 1)}, is: sweep.ErrNoTryLocker},
		{name: "no try-lock, gated", dialect: sqltest.Dialect{}, regs: []sweep.Registration{sweeptest.Reg("a", r, time.Minute, 1)}, opts: sweep.Options{Gate: &reactor.Gate{}}, is: sweep.ErrNoTryLocker},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool, rec := sqltest.Open(t)
			dialect := tc.dialect
			if dialect == nil {
				dialect = sqltest.LockingDialect{}
			}
			shutdown := tc.shutdown
			if shutdown == 0 {
				shutdown = time.Second
			} else if shutdown < 0 {
				shutdown = 0
			}
			s, err := sweep.New(sqlate.Wrap(pool, dialect), tc.regs, shutdown, slog.New(slog.DiscardHandler), tc.opts)
			if s != nil || err == nil {
				t.Fatalf("New = %v, %v; want a refusal", s, err)
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Errorf("err = %v, want %v", err, tc.is)
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
			if calls := rec.Calls(); len(calls) != 0 {
				t.Errorf("calls = %+v, want none", calls)
			}
		})
	}
}

func TestNew_UnlockedAcceptsADialectWithoutTryLock(t *testing.T) {
	f := sweeptest.NewFixture(t, sqltest.Dialect{}, []sweep.Registration{sweeptest.Reg("a", &sweeptest.Reclaimer{}, time.Minute, 1)}, time.Second, sweep.Options{Unlocked: true})
	if f.S == nil {
		t.Fatal("New returned no sweeper")
	}
}

func TestNew_WiringDefectsPanic(t *testing.T) {
	pool, _ := sqltest.Open(t)
	db := sqlate.Wrap(pool, sqltest.LockingDialect{})
	regs := []sweep.Registration{sweeptest.Reg("a", &sweeptest.Reclaimer{}, time.Minute, 1)}
	for name, call := range map[string]func(){
		"nil db":     func() { _, _ = sweep.New(nil, regs, time.Second, slog.New(slog.DiscardHandler), sweep.Options{}) },
		"nil logger": func() { _, _ = sweep.New(db, regs, time.Second, nil, sweep.Options{}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			call()
		})
	}
}

func TestNudge_AnUnregisteredNamePanics(t *testing.T) {
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("a", &sweeptest.Reclaimer{}, time.Minute, 1)}, time.Second, sweep.Options{})
	defer func() {
		if recover() == nil {
			t.Error("Nudge of an unregistered name did not panic")
		}
	}()
	f.S.Nudge("b")
}

func TestSweeper_EveryReclaimerIsDueAtStart(t *testing.T) {
	ran := make(chan string, 2)
	mark := func(name string) *sweeptest.Reclaimer {
		return &sweeptest.Reclaimer{Block: func(context.Context) error { ran <- name; return nil }}
	}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("a", mark("a"), time.Hour, 1),
		sweeptest.Reg("b", mark("b"), time.Hour, 1),
	}, time.Second, sweep.Options{Unlocked: true})
	if f.S.Ready() {
		t.Error("Ready before Start")
	}
	if err := f.S.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := []string{sweeptest.Await(t, ran, "a pass"), sweeptest.Await(t, ran, "a pass")}
	if err := sweeptest.Shutdown(f.S); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("ran = %q, want both at start, in order", got)
	}
	if f.S.Ready() {
		t.Error("Ready after Shutdown")
	}
}

func TestSweeper_TheDrainStartsNoFurtherPassAndLetsTheOneInFlightFinish(t *testing.T) {
	entered := make(chan struct{})
	var readyInPass bool
	var s *sweep.Sweeper
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true}, {More: true}}, Block: func(ctx context.Context) error {
		readyInPass = s.Ready()
		close(entered)
		<-reactor.Draining(ctx)
		return ctx.Err()
	}}
	next := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("files", r, time.Hour, 1),
		sweeptest.Reg("next", next, time.Hour, 1),
	}, time.Hour, sweep.Options{})
	s = f.S
	f.Rec.Queue(sweeptest.Claimed()...)
	if err := f.S.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	sweeptest.Await(t, entered, "the pass")
	if err := sweeptest.Shutdown(f.S); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	if !readyInPass {
		t.Error("not Ready while a pass ran")
	}
	if r.Passes() != 1 || next.Passes() != 0 {
		t.Errorf("passes = %d and %d, want 1 and none after the drain", r.Passes(), next.Passes())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestSweeper_TheDrainsCancellationIsTheReactorsError(t *testing.T) {
	var p sweeptest.Reports
	entered := make(chan struct{})
	r := &sweeptest.Reclaimer{Block: func(ctx context.Context) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Hour, 1)}, 20*time.Millisecond,
		sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)
	if err := f.S.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	sweeptest.Await(t, entered, "the pass")
	err := sweeptest.Shutdown(f.S)
	if err == nil || !strings.Contains(err.Error(), "handlers cancelled") {
		t.Errorf("Shutdown = %v, want the handlers' cancellation", err)
	}
	if got := p.All(); len(got) != 0 {
		t.Errorf("reports = %+v, want none for the cancelled pass", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestSweeper_TheDrainEndsAGateWaitWithNoPass(t *testing.T) {
	var p sweeptest.Reports
	g := &reactor.Gate{}
	hold, err := g.Exclusive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	w := sweeptest.Waiting{Gate: g, Began: make(chan struct{}, 1)}
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Hour, 1)}, time.Hour,
		sweep.Options{Gate: w, OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)
	if err := f.S.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	sweeptest.Await(t, w.Began, "the gate wait")
	if err := sweeptest.Shutdown(f.S); err != nil {
		t.Errorf("Shutdown = %v, want nil: the drain, not a cancellation, ended the wait", err)
	}
	if r.Passes() != 0 || len(p.All()) != 0 {
		t.Errorf("passes = %d, reports = %+v; want none", r.Passes(), p.All())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}
