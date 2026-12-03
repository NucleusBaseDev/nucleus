package http

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestLimiterEvictsIdleKeysPastTheCap(t *testing.T) {
	l := newLimiter()
	l.maxKeys = 50
	now := time.Now()
	// A locked key and a recently failing key.
	for range limitFailures {
		l.reserve(now, "u:locked")
		l.fail(now, "u:locked")
	}
	// Many old one-failure keys, then a recent one.
	for i := range 200 {
		k := fmt.Sprintf("ip:%d", i)
		l.reserve(now.Add(-10*time.Minute), k)
		l.fail(now.Add(-10*time.Minute), k)
	}
	l.reserve(now, "u:recent")
	l.fail(now, "u:recent")
	// The next reservation evicts down to the cap.
	l.reserve(now, "ip:new")
	if len(l.keys) > l.maxKeys {
		t.Fatalf("keys = %d, cap %d", len(l.keys), l.maxKeys)
	}
	if _, ok := l.reserve(now, "u:locked"); ok {
		t.Fatal("locked key was evicted")
	}
	if e := l.keys["u:recent"]; e == nil || len(e.failures) != 1 {
		t.Fatal("recent key was evicted")
	}
	if e := l.keys["ip:new"]; e == nil || e.inFlight != 1 {
		t.Fatal("in-flight key was evicted")
	}
}

func TestLimiterCountsInFlight(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for i := range limitFailures {
		if _, ok := l.reserve(now, "u:a"); !ok {
			t.Fatalf("reserve %d refused", i)
		}
	}
	wait, ok := l.reserve(now, "u:a")
	if ok || wait != inFlightRetry {
		t.Fatalf("sixth in flight: %v %v", wait, ok)
	}
	l.release(now, "u:a")
	if _, ok := l.reserve(now, "u:a"); !ok {
		t.Fatal("released slot not reusable")
	}
}

func TestUnlockUsernamePreservesIsolationAndReservations(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range limitFailures {
		l.reserve(now, "u:alice", "ip:one")
		l.fail(now, "u:alice", "ip:one")
	}
	for range limitFailures {
		l.reserve(now, "u:bob")
		l.fail(now, "u:bob")
	}
	l.UnlockUsername("  ALICE  ")
	if _, ok := l.reserve(now, "u:alice"); !ok {
		t.Fatal("username still locked")
	}
	l.release(now, "u:alice")
	if _, ok := l.reserve(now, "u:bob"); ok {
		t.Fatal("other username unlocked")
	}
	if _, ok := l.reserve(now, "ip:one"); ok {
		t.Fatal("IP unlocked")
	}
	for range limitFailures {
		if _, ok := l.reserve(now, "u:alice"); !ok {
			t.Fatal("reservation refused")
		}
	}
	l.UnlockUsername("alice")
	if _, ok := l.reserve(now, "u:alice"); ok {
		t.Fatal("unlock lost in-flight reservations")
	}
	for range limitFailures {
		l.fail(now, "u:alice")
	}
	if _, ok := l.reserve(now, "u:alice"); ok {
		t.Fatal("later failures did not lock")
	}
}

func TestConcurrentUnlockAndReservations(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 100 {
				if _, ok := l.reserve(now, "u:alice", "ip:one"); ok {
					l.fail(now, "u:alice", "ip:one")
				}
				l.UnlockUsername(" ALICE ")
			}
		})
	}
	wg.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.keys {
		if e.inFlight != 0 {
			t.Fatalf("leaked reservations: %d", e.inFlight)
		}
	}
}

func TestUnlockClearsPriorFailuresWithReservationInFlight(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range 3 {
		if _, ok := l.reserve(now, "u:alice"); !ok {
			t.Fatal("prior reservation refused")
		}
		l.fail(now, "u:alice")
	}
	if _, ok := l.reserve(now, "u:alice"); !ok {
		t.Fatal("in-flight reservation refused")
	}
	l.UnlockUsername(" ALICE ")
	e := l.keys["u:alice"]
	if e == nil || len(e.failures) != 0 || e.inFlight != 1 {
		t.Fatalf("state after unlock: %+v", e)
	}
	l.fail(now, "u:alice")
	if e.inFlight != 0 || len(e.failures) != 1 {
		t.Fatalf("later failure not counted: %+v", e)
	}
	for range 4 {
		if _, ok := l.reserve(now, "u:alice"); !ok {
			t.Fatal("early lock")
		}
		l.fail(now, "u:alice")
	}
	if _, ok := l.reserve(now, "u:alice"); ok {
		t.Fatal("later failures did not lock")
	}
}

func TestUnlockRespectsDeadlineWhileWaitingForLimiter(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range limitFailures {
		l.reserve(now, "u:alice")
		l.fail(now, "u:alice")
	}
	l.mu.Lock()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan bool, 1)
	go func() { done <- l.UnlockUsernameBefore(ctx, "alice") }()
	cancel()
	l.mu.Unlock()
	if <-done {
		t.Fatal("expired request cleared the lock")
	}
	if _, ok := l.reserve(now, "u:alice"); ok {
		t.Fatal("lock did not survive")
	}
}
