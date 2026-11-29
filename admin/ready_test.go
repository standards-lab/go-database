package admin_test

import (
	"context"
	"database/sql/driver"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/go-database/internal/admintest"
	"github.com/standards-lab/sqlate/migrate"
	"github.com/standards-lab/sqlate/sqltest"
)

func behindService(t *testing.T) *admin.Service {
	t.Helper()
	s, _ := admintest.NewService(t, slices.Concat(
		admintest.Clean(), []sqltest.Response{admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false})},
	)...)
	if err := s.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if st, err := s.Status(context.Background()); err != nil || st.Ready {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	return s
}

func TestReady_ConcurrentProbesVerifyOnce(t *testing.T) {
	s := behindService(t)
	var probes atomic.Int32
	admin.SetProbe(s, func(context.Context) error {
		probes.Add(1)
		return migrate.ErrPending
	})
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for range 16 {
		wg.Go(func() {
			<-gate
			_ = s.Ready()
		})
	}
	close(gate)
	wg.Wait()
	if n := probes.Load(); n != 1 {
		t.Errorf("probes = %d, want 1", n)
	}
}

func TestReady_ProbesNeverOverlap(t *testing.T) {
	s := behindService(t)
	var probes atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	admin.SetProbe(s, func(context.Context) error {
		if probes.Add(1) == 1 {
			entered <- struct{}{}
			<-release
		}
		return nil
	})
	done := make(chan bool)
	go func() { done <- s.Ready() }()
	<-entered
	admin.ExpireThrottle(s)
	if s.Ready() || probes.Load() != 1 {
		t.Errorf("a Ready during a probe verified again: probes = %d", probes.Load())
	}
	close(release)
	if !<-done {
		t.Error("the probe's clean verify did not set Ready")
	}
}

func TestReady_ProbeYieldsToAConcurrentFinding(t *testing.T) {
	s, _ := admintest.NewService(t, slices.Concat(
		admintest.Clean(),
		[]sqltest.Response{admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false})},
		[]sqltest.Response{admintest.Exists(true), admintest.History([]driver.Value{int64(1), "a", false})},
	)...)
	ctx := context.Background()
	if err := s.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := s.Status(ctx); err != nil {
		t.Fatalf("Status: %v", err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	admin.SetProbe(s, func(context.Context) error {
		entered <- struct{}{}
		<-release
		return nil
	})
	done := make(chan bool)
	go func() { done <- s.Ready() }()
	<-entered
	if st, err := s.Status(ctx); err != nil || st.Ready {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	close(release)
	if <-done || s.Ready() {
		t.Error("the probe's stale finding overwrote the status found behind")
	}
}
