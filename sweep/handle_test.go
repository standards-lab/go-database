package sweep_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/standards-lab/go-core/reactor"
	"github.com/standards-lab/go-database/internal/sweeptest"
	"github.com/standards-lab/go-database/sweep"
	"github.com/standards-lab/sqlate/sqltest"
)

var t0 = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

func TestHandle_TicksAtTheSmallestInterval(t *testing.T) {
	var order []string
	slow := &sweeptest.Reclaimer{Name: "slow", Log: &order}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("slow", slow, 5*time.Minute, 1),
		sweeptest.Reg("fast", &sweeptest.Reclaimer{}, time.Minute, 1),
		sweeptest.Reg("rare", &sweeptest.Reclaimer{}, time.Hour, 1),
	}, time.Second, sweep.Options{Unlocked: true})
	handle := sweep.Handle(f.S)

	for _, at := range []time.Duration{0, 4*time.Minute + 29*time.Second, 4*time.Minute + 31*time.Second} {
		if err := handle(context.Background(), t0.Add(at)); err != nil {
			t.Fatalf("handle at %v: %v", at, err)
		}
	}
	if want := []string{"pass slow", "pass slow"}; !slices.Equal(order, want) {
		t.Errorf("slow's passes = %q, want %q: due at start and from 4m30s", order, want)
	}
}

func TestHandle_ClaimsTheLockAndPassesAtTheBudget(t *testing.T) {
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 7)}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if !slices.Equal(r.Budgets(), []int{7}) {
		t.Errorf("budgets = %v, want [7]", r.Budgets())
	}
	got := p.All()
	if len(got) != 1 || got[0].Name != "files" || got[0].More || got[0].Err != nil || got[0].Duration < 0 {
		t.Errorf("reports = %+v, want one finished pass of files", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
	if st := f.Pool.Stats(); st.OpenConnections != 1 || st.Idle != 1 {
		t.Errorf("pool = %d open, %d idle; want the released connection pooled", st.OpenConnections, st.Idle)
	}
}

func TestHandle_ALockHeldElsewhereRunsNoPassAndReportsNothing(t *testing.T) {
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Flag(false))

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 0 || len(p.All()) != 0 {
		t.Errorf("passes = %d, reports = %+v; want none", r.Passes(), p.All())
	}
	if f.Logs.String() != "" {
		t.Errorf("logged %q, want nothing", f.Logs.String())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files")
}

func TestHandle_PassesWhileMoreUnderOneClaim(t *testing.T) {
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true}, {More: true}, {More: false}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 3)}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 3 {
		t.Errorf("passes = %d, want 3", r.Passes())
	}
	var more []bool
	for _, got := range p.All() {
		more = append(more, got.More)
	}
	if !slices.Equal(more, []bool{true, true, false}) {
		t.Errorf("reported more = %v, want [true true false]", more)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func endless(name string, log *[]string, c *clock, step time.Duration) *sweeptest.Reclaimer {
	results := make([]sweeptest.Result, 100)
	for i := range results {
		results[i].More = true
	}
	return &sweeptest.Reclaimer{Name: name, Log: log, Results: results, Block: func(context.Context) error {
		c.advance(step)
		return nil
	}}
}

func TestHandle_ACycleYieldsAtItsIntervalAndStaysDue(t *testing.T) {
	c := &clock{t: t0}
	r := endless("files", nil, c, 20*time.Second)
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{})
	sweep.SetClock(f.S, c.now)
	handle := sweep.Handle(f.S)

	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 3 {
		t.Fatalf("passes = %d, want the cycle to end at its interval, after 3", r.Passes())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")

	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0.Add(time.Second)); err != nil {
		t.Fatalf("second handle: %v", err)
	}
	if r.Passes() != 6 {
		t.Errorf("passes = %d, want the yielded reclaimer due again for 3 more", r.Passes())
	}
	sweeptest.WantLocks(t, f.Rec,
		sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files", sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestHandle_AYieldingCycleLetsTheReclaimersAfterItRun(t *testing.T) {
	var order []string
	c := &clock{t: t0}
	a := endless("a", &order, c, 30*time.Second)
	b := &sweeptest.Reclaimer{Name: "b", Log: &order}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("a", a, time.Minute, 1),
		sweeptest.Reg("b", b, time.Minute, 1),
	}, time.Second, sweep.Options{})
	sweep.SetClock(f.S, c.now)
	f.Rec.Queue(append(sweeptest.Claimed(), sweeptest.Claimed()...)...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if want := []string{"pass a", "pass a", "pass b"}; !slices.Equal(order, want) {
		t.Errorf("passes = %q, want %q: a yields at its interval and b runs after it", order, want)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.a", sweeptest.Unlock+"sweep.a", sweeptest.Try+"sweep.b", sweeptest.Unlock+"sweep.b")
}

func TestHandle_ACycleWhoseLastPassReportsNoMoreIsNotLeftDue(t *testing.T) {
	c := &clock{t: t0}
	r := &sweeptest.Reclaimer{Block: func(context.Context) error {
		c.advance(2 * time.Minute)
		return nil
	}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{})
	sweep.SetClock(f.S, c.now)
	handle := sweep.Handle(f.S)

	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if err := handle(context.Background(), t0.Add(time.Second)); err != nil {
		t.Fatalf("second handle: %v", err)
	}
	if r.Passes() != 1 {
		t.Errorf("passes = %d, want 1: a cycle that ran out of work is not left due", r.Passes())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestHandle_AFailedPassThatReportsMoreIsFollowedByAnother(t *testing.T) {
	boom := errors.New("boom")
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true, Err: boom}, {More: false}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle returned the pass's error: %v", err)
	}
	if r.Passes() != 2 {
		t.Fatalf("passes = %d, want the failed pass's more to run a second", r.Passes())
	}
	got := p.All()
	if len(got) != 2 || !errors.Is(got[0].Err, boom) || !got[0].More || got[1].Err != nil || got[1].More {
		t.Errorf("reports = %+v, want the failed pass with its more, then the finished one", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestHandle_AFailedPassWithoutMoreEndsTheCycleAndTheNextIntervalRetries(t *testing.T) {
	boom := errors.New("boom")
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: false, Err: boom}, {More: true}, {More: false}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)
	handle := sweep.Handle(f.S)

	if err := handle(context.Background(), t0); err != nil {
		t.Fatalf("handle returned the pass's error: %v", err)
	}
	if r.Passes() != 1 {
		t.Fatalf("passes = %d, want the cycle to end after a pass without more", r.Passes())
	}
	if got := p.All(); len(got) != 1 || !errors.Is(got[0].Err, boom) || got[0].More {
		t.Errorf("reports = %+v, want the failed pass", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")

	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0.Add(time.Minute)); err != nil {
		t.Fatalf("second handle: %v", err)
	}
	if r.Passes() != 3 {
		t.Errorf("passes = %d, want the next interval to run a cycle of two", r.Passes())
	}
}

func TestHandle_TheDefaultHookLogsOnlyAFailedPass(t *testing.T) {
	boom := errors.New("boom")
	ok := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: false}}}
	bad := &sweeptest.Reclaimer{Results: []sweeptest.Result{{Err: boom}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("ok", ok, time.Minute, 1),
		sweeptest.Reg("bad", bad, time.Minute, 1),
	}, time.Second, sweep.Options{})
	f.Rec.Queue(append(sweeptest.Claimed(), sweeptest.Claimed()...)...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	out := f.Logs.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=WARN") ||
		!strings.Contains(out, `msg="sweep pass failed"`) || !strings.Contains(out, "reclaimer=bad") ||
		!strings.Contains(out, "error=boom") {
		t.Errorf("log = %q, want one warn line for bad's pass", out)
	}
}

func TestHandle_NudgeRunsOnlyTheNamedReclaimer(t *testing.T) {
	var order []string
	a := &sweeptest.Reclaimer{Name: "a", Log: &order}
	b := &sweeptest.Reclaimer{Name: "b", Log: &order}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("a", a, time.Minute, 1),
		sweeptest.Reg("b", b, time.Minute, 1),
	}, time.Second, sweep.Options{})
	handle := sweep.Handle(f.S)
	f.Rec.Queue(append(sweeptest.Claimed(), sweeptest.Claimed()...)...)
	if err := handle(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}

	f.S.Nudge("b")
	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0.Add(time.Second)); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if want := []string{"pass a", "pass b", "pass b"}; !slices.Equal(order, want) {
		t.Errorf("passes = %q, want %q", order, want)
	}

	if err := handle(context.Background(), t0.Add(2*time.Second)); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if len(order) != 3 {
		t.Errorf("passes = %q, want no further pass", order)
	}
	sweeptest.WantLocks(t, f.Rec,
		sweeptest.Try+"sweep.a", sweeptest.Unlock+"sweep.a", sweeptest.Try+"sweep.b", sweeptest.Unlock+"sweep.b",
		sweeptest.Try+"sweep.b", sweeptest.Unlock+"sweep.b")
}

func TestHandle_EachReclaimerRunsOnItsOwnInterval(t *testing.T) {
	var order []string
	fast := &sweeptest.Reclaimer{Name: "fast", Log: &order}
	slow := &sweeptest.Reclaimer{Name: "slow", Log: &order}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("fast", fast, time.Minute, 1),
		sweeptest.Reg("slow", slow, 3*time.Minute, 1),
	}, time.Second, sweep.Options{Unlocked: true})
	handle := sweep.Handle(f.S)

	steps := []struct {
		at   time.Duration
		want []string
	}{
		{0, []string{"fast", "slow"}},
		{29 * time.Second, nil},
		{time.Minute - time.Second, []string{"fast"}},
		{2 * time.Minute, []string{"fast"}},
		{3*time.Minute - time.Second, []string{"fast", "slow"}},
		{3 * time.Minute, nil},
	}
	for _, step := range steps {
		order = order[:0]
		if err := handle(context.Background(), t0.Add(step.at)); err != nil {
			t.Fatalf("handle at %v: %v", step.at, err)
		}
		var want []string
		for _, n := range step.want {
			want = append(want, "pass "+n)
		}
		if !slices.Equal(order, want) {
			t.Errorf("at +%v passes = %q, want %q", step.at, order, want)
		}
	}
}

func TestHandle_UnlockedTakesNoLock(t *testing.T) {
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true}, {More: false}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{Unlocked: true})

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 2 {
		t.Errorf("passes = %d, want 2", r.Passes())
	}
	if calls := f.Rec.Calls(); len(calls) != 0 {
		t.Errorf("calls = %+v, want none", calls)
	}
}

func TestHandle_AFailedClaimIsLoggedAndRetriedNextInterval(t *testing.T) {
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second, sweep.Options{})
	f.Rec.Queue(sqltest.Response{Err: errors.New("lock table full")})
	handle := sweep.Handle(f.S)

	if err := handle(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 0 {
		t.Errorf("passes = %d, want none without the claim", r.Passes())
	}
	if out := f.Logs.String(); !strings.Contains(out, `msg="sweep claim failed"`) || !strings.Contains(out, "lock table full") {
		t.Errorf("log = %q, want the claim failure", out)
	}

	f.Rec.Queue(sweeptest.Claimed()...)
	if err := handle(context.Background(), t0.Add(time.Minute)); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 1 {
		t.Errorf("passes = %d, want the next interval to claim and pass", r.Passes())
	}
}

func TestHandle_AFailedReleaseIsLogged(t *testing.T) {
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", &sweeptest.Reclaimer{}, time.Minute, 1)}, time.Second, sweep.Options{})
	f.Rec.Queue(sweeptest.Flag(true), sweeptest.Flag(false))

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if out := f.Logs.String(); !strings.Contains(out, `msg="sweep release failed"`) || !strings.Contains(out, "lock not held") {
		t.Errorf("log = %q, want the release failure", out)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
	if st := f.Pool.Stats(); st.OpenConnections != 0 {
		t.Errorf("pool = %d open; want the connection whose unlock failed discarded", st.OpenConnections)
	}
}

func TestHandle_AnEndedContextReturnsItsErrorAndReleasesTheClaim(t *testing.T) {
	var p sweeptest.Reports
	ctx, cancel := context.WithCancel(context.Background())
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true}}, Block: func(context.Context) error {
		cancel()
		return nil
	}}
	next := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{
		sweeptest.Reg("files", r, time.Minute, 1),
		sweeptest.Reg("next", next, time.Minute, 1),
	}, time.Second, sweep.Options{OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(ctx, t0); !errors.Is(err, context.Canceled) {
		t.Fatalf("handle = %v, want the context's error", err)
	}
	if r.Passes() != 1 || next.Passes() != 0 {
		t.Errorf("passes = %d and %d, want 1 and none", r.Passes(), next.Passes())
	}
	if got := p.All(); len(got) != 0 {
		t.Errorf("reports = %+v, want none for a cancelled pass", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

type gateLog struct {
	log *[]string
	err error
}

func (g gateLog) Shared(context.Context) (func(), error) {
	if g.err != nil {
		return nil, g.err
	}
	*g.log = append(*g.log, "hold")
	return func() { *g.log = append(*g.log, "release") }, nil
}

func TestHandle_EachPassHoldsTheGateShared(t *testing.T) {
	var order []string
	r := &sweeptest.Reclaimer{Name: "files", Log: &order, Results: []sweeptest.Result{{More: true}, {More: false}}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second,
		sweep.Options{Gate: gateLog{log: &order}})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if want := []string{"hold", "pass files", "release", "hold", "pass files", "release"}; !slices.Equal(order, want) {
		t.Errorf("order = %q, want %q", order, want)
	}
}

func TestHandle_AGateFailureIsReportedAndRunsNoPass(t *testing.T) {
	refused := errors.New("gate broken")
	var p sweeptest.Reports
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second,
		sweep.Options{Gate: gateLog{err: refused}, OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	if err := sweep.Handle(f.S)(context.Background(), t0); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if r.Passes() != 0 {
		t.Errorf("passes = %d, want none", r.Passes())
	}
	if got := p.All(); len(got) != 1 || !errors.Is(got[0].Err, refused) {
		t.Errorf("reports = %+v, want the gate's failure", got)
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestHandle_AGateWaitItsContextEndsRunsNoPass(t *testing.T) {
	var p sweeptest.Reports
	g := &reactor.Gate{}
	hold, err := g.Exclusive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	w := sweeptest.Waiting{Gate: g, Began: make(chan struct{}, 1)}
	r := &sweeptest.Reclaimer{}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Minute, 1)}, time.Second,
		sweep.Options{Gate: w, OnPass: p.Hook})
	f.Rec.Queue(sweeptest.Claimed()...)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- sweep.Handle(f.S)(ctx, t0) }()
	sweeptest.Await(t, w.Began, "the gate wait")
	cancel()
	if err := sweeptest.Await(t, done, "the handler"); !errors.Is(err, context.Canceled) {
		t.Errorf("handle = %v, want the context's error", err)
	}
	if r.Passes() != 0 || len(p.All()) != 0 {
		t.Errorf("passes = %d, reports = %+v; want none", r.Passes(), p.All())
	}
	sweeptest.WantLocks(t, f.Rec, sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}

func TestSweeper_AYieldingCycleNudgesTheReactor(t *testing.T) {
	c := &clock{t: t0}
	ran := make(chan struct{}, 2)
	r := &sweeptest.Reclaimer{Results: []sweeptest.Result{{More: true}}, Block: func(context.Context) error {
		c.advance(time.Hour)
		ran <- struct{}{}
		return nil
	}}
	f := sweeptest.NewFixture(t, sqltest.LockingDialect{}, []sweep.Registration{sweeptest.Reg("files", r, time.Hour, 1)}, time.Second, sweep.Options{})
	sweep.SetClock(f.S, c.now)
	f.Rec.Queue(append(sweeptest.Claimed(), sweeptest.Claimed()...)...)
	if err := f.S.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	sweeptest.Await(t, ran, "the first pass")
	sweeptest.Await(t, ran, "the pass the yield's delivery runs")
	if err := sweeptest.Shutdown(f.S); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	sweeptest.WantLocks(t, f.Rec,
		sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files", sweeptest.Try+"sweep.files", sweeptest.Unlock+"sweep.files")
}
