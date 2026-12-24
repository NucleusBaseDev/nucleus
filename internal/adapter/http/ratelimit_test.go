package http

import (
	"context"
	"strconv"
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
		l.reserve(now, userKey("locked"))
		l.fail(now, userKey("locked"))
	}
	// Many old one-failure keys, then a recent one.
	for i := range 200 {
		k := clientKey(strconv.Itoa(i))
		l.reserve(now.Add(-10*time.Minute), k)
		l.fail(now.Add(-10*time.Minute), k)
	}
	l.reserve(now, userKey("recent"))
	l.fail(now, userKey("recent"))
	// The next reservation evicts down to the cap.
	l.reserve(now, clientKey("new"))
	if len(l.keys) > l.maxKeys {
		t.Fatalf("keys = %d, cap %d", len(l.keys), l.maxKeys)
	}
	if _, ok := l.reserve(now, userKey("locked")); ok {
		t.Fatal("locked key was evicted")
	}
	if e := l.keys[userKey("recent")]; e == nil || len(e.failures) != 1 {
		t.Fatal("recent key was evicted")
	}
	if e := l.keys[clientKey("new")]; e == nil || e.inFlight != 1 {
		t.Fatal("in-flight key was evicted")
	}
}

func TestLimiterCountsInFlight(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for i := range limitFailures {
		if _, ok := l.reserve(now, userKey("a")); !ok {
			t.Fatalf("reserve %d refused", i)
		}
	}
	wait, ok := l.reserve(now, userKey("a"))
	if ok || wait != inFlightRetry {
		t.Fatalf("sixth in flight: %v %v", wait, ok)
	}
	l.release(now, userKey("a"))
	if _, ok := l.reserve(now, userKey("a")); !ok {
		t.Fatal("released slot not reusable")
	}
}

func TestUnlockUsernamePreservesIsolationAndReservations(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range limitFailures {
		l.reserve(now, userKey("alice"), clientKey("one"))
		l.fail(now, userKey("alice"), clientKey("one"))
	}
	for range limitFailures {
		l.reserve(now, userKey("bob"))
		l.fail(now, userKey("bob"))
	}
	l.UnlockUsername("  ALICE  ")
	if _, ok := l.reserve(now, userKey("alice")); !ok {
		t.Fatal("username still locked")
	}
	l.release(now, userKey("alice"))
	if _, ok := l.reserve(now, userKey("bob")); ok {
		t.Fatal("other username unlocked")
	}
	if _, ok := l.reserve(now, clientKey("one")); ok {
		t.Fatal("IP unlocked")
	}
	for range limitFailures {
		if _, ok := l.reserve(now, userKey("alice")); !ok {
			t.Fatal("reservation refused")
		}
	}
	l.UnlockUsername("alice")
	if _, ok := l.reserve(now, userKey("alice")); ok {
		t.Fatal("unlock lost in-flight reservations")
	}
	for range limitFailures {
		l.fail(now, userKey("alice"))
	}
	if _, ok := l.reserve(now, userKey("alice")); ok {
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
				if _, ok := l.reserve(now, userKey("alice"), clientKey("one")); ok {
					l.fail(now, userKey("alice"), clientKey("one"))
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
		if _, ok := l.reserve(now, userKey("alice")); !ok {
			t.Fatal("prior reservation refused")
		}
		l.fail(now, userKey("alice"))
	}
	if _, ok := l.reserve(now, userKey("alice")); !ok {
		t.Fatal("in-flight reservation refused")
	}
	l.UnlockUsername(" ALICE ")
	e := l.keys[userKey("alice")]
	if e == nil || len(e.failures) != 0 || e.inFlight != 1 {
		t.Fatalf("state after unlock: %+v", e)
	}
	l.fail(now, userKey("alice"))
	if e.inFlight != 0 || len(e.failures) != 1 {
		t.Fatalf("later failure not counted: %+v", e)
	}
	for range 4 {
		if _, ok := l.reserve(now, userKey("alice")); !ok {
			t.Fatal("early lock")
		}
		l.fail(now, userKey("alice"))
	}
	if _, ok := l.reserve(now, userKey("alice")); ok {
		t.Fatal("later failures did not lock")
	}
}

func TestUnlockRespectsDeadlineWhileWaitingForLimiter(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	for range limitFailures {
		l.reserve(now, userKey("alice"))
		l.fail(now, userKey("alice"))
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
	if _, ok := l.reserve(now, userKey("alice")); ok {
		t.Fatal("lock did not survive")
	}
}

func lock(l *limiter, now time.Time, k limitKey) {
	for range limitFailures {
		l.reserve(now, k)
		l.fail(now, k)
	}
}

// Unlocking a username covers the shared key and each remembered browser's,
// and nothing that only looks like it.
func TestUnlockUsernameClearsEveryBrowser(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	cleared := []limitKey{userKey("alice"), browserKey("alice", "b1"), browserKey("Alice", "b2")}
	kept := []limitKey{userKey("bob"), browserKey("bob", "b1"), clientKey("alice"), userKey("alice b1")}
	for _, k := range append(append([]limitKey{}, cleared...), kept...) {
		lock(l, now, k)
	}
	// An attempt in flight on a browser's key is still counted afterwards.
	busy := browserKey("alice", "b3")
	l.reserve(now, busy)
	l.fail(now, busy)
	l.reserve(now, busy)
	l.UnlockUsername(" ALICE ")
	for _, k := range cleared {
		if _, ok := l.reserve(now, k); !ok {
			t.Errorf("%+v still locked", k)
		}
	}
	for _, k := range kept {
		if _, ok := l.reserve(now, k); ok {
			t.Errorf("%+v was unlocked", k)
		}
	}
	if e := l.keys[busy]; e == nil || e.inFlight != 1 || len(e.failures) != 0 {
		t.Errorf("browser with an attempt in flight = %+v", e)
	}
}

// A success clears only its own key.
func TestBrowserSuccessLeavesTheSharedKey(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	shared, own, client := userKey("alice"), browserKey("alice", "b1"), clientKey("one")
	lock(l, now, shared)
	l.reserve(now, own, client)
	l.succeed(now, own, client)
	if _, ok := l.reserve(now, shared); ok {
		t.Fatal("a remembered browser's success cleared the shared lock")
	}
	if l.keys[own] != nil {
		t.Fatal("the browser's own key was kept")
	}
}

// A flood of addresses and usernames can't push out a locked browser key.
func TestLockedBrowserKeySurvivesAFlood(t *testing.T) {
	l := newLimiter()
	l.maxKeys = 50
	now := time.Now()
	own := browserKey("alice", "b1")
	lock(l, now, own)
	for i := range 200 {
		k := userKey(strconv.Itoa(i))
		l.reserve(now, k)
		l.fail(now, k)
	}
	if _, ok := l.reserve(now, own); ok || len(l.keys) > l.maxKeys+1 {
		t.Fatalf("locked browser key evicted: %v, %d keys", ok, len(l.keys))
	}
}
