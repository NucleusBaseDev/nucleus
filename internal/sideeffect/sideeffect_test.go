package sideeffect

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type recWriter struct {
	mu      sync.Mutex
	batches []map[string]time.Time
	fail    error
}

func (w *recWriter) TouchSessions(_ context.Context, seen map[string]time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.fail != nil {
		return w.fail
	}
	w.batches = append(w.batches, seen)
	return nil
}

func TestFailedWriteIsRequeued(t *testing.T) {
	w := &recWriter{fail: errors.New("disk")}
	s := New(w, nil)
	at := time.Now()
	s.SessionSeen("a", at)
	if err := s.Flush(context.Background()); err == nil {
		t.Fatal("no error")
	}
	w.fail = nil
	// Not suppressed for a minute: the same key is written on the next flush.
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.batches) != 1 || !w.batches[0]["a"].Equal(at) {
		t.Fatalf("batches = %v", w.batches)
	}
}

func TestCoalescesAndWritesAtMostOncePerMinute(t *testing.T) {
	w := &recWriter{}
	s := New(w, nil)
	clock := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }

	s.SessionSeen("a", clock)
	s.SessionSeen("a", clock.Add(time.Second)) // coalesced into the pending write
	s.SessionSeen("b", clock)
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.batches) != 1 || len(w.batches[0]) != 2 || !w.batches[0]["a"].Equal(clock.Add(time.Second)) {
		t.Fatalf("batches = %v", w.batches)
	}
	// Within a minute of the write: dropped.
	s.SessionSeen("a", clock.Add(30*time.Second))
	_ = s.Flush(context.Background())
	if len(w.batches) != 1 {
		t.Fatalf("wrote within a minute: %v", w.batches)
	}
	// A minute later: written again.
	clock = clock.Add(2 * time.Minute)
	s.SessionSeen("a", clock)
	_ = s.Flush(context.Background())
	if len(w.batches) != 2 || !w.batches[1]["a"].Equal(clock) {
		t.Fatalf("batches = %v", w.batches)
	}
}

func TestRunDrainsAndFlushesOnStop(t *testing.T) {
	w := &recWriter{}
	s := New(w, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	s.SessionSeen("a", time.Now())
	deadline := time.Now().Add(2 * time.Second)
	for {
		w.mu.Lock()
		n := len(w.batches)
		w.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not drained")
		}
		time.Sleep(5 * time.Millisecond)
	}
	// An effect recorded right before stop is flushed on the way out.
	last := time.Now().Add(2 * time.Minute)
	s.SessionSeen("b", last)
	cancel()
	<-done
	w.mu.Lock()
	defer w.mu.Unlock()
	found := false
	for _, b := range w.batches {
		found = found || b["b"].Equal(last)
	}
	if !found {
		t.Fatalf("effect recorded before stop not flushed: %v", w.batches)
	}
}
