package sideeffect

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type recWriter struct {
	mu        sync.Mutex
	batches   []map[string]time.Time
	tokens    []map[string]time.Time
	fail      error
	failToken error
}

func (w *recWriter) TouchTokens(_ context.Context, used map[string]time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failToken != nil {
		return w.failToken
	}
	w.tokens = append(w.tokens, used)
	return nil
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

// Token use follows the session rules, in its own batch.
func TestTokenUseAtMostOncePerMinute(t *testing.T) {
	w := &recWriter{}
	s := New(w, nil)
	clock := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }

	s.TokenUsed("t", clock)
	s.TokenUsed("t", clock.Add(3*time.Second)) // coalesced into the pending write
	s.SessionSeen("t", clock)                  // the same id as a session is another key
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.tokens) != 1 || !w.tokens[0]["t"].Equal(clock.Add(3*time.Second)) || len(w.batches) != 1 || !w.batches[0]["t"].Equal(clock) {
		t.Fatalf("tokens = %v, sessions = %v", w.tokens, w.batches)
	}
	s.TokenUsed("t", clock.Add(30*time.Second))
	_ = s.Flush(context.Background())
	if len(w.tokens) != 1 {
		t.Fatalf("wrote within a minute: %v", w.tokens)
	}
	clock = clock.Add(2 * time.Minute)
	s.TokenUsed("t", clock)
	_ = s.Flush(context.Background())
	if len(w.tokens) != 2 || !w.tokens[1]["t"].Equal(clock) || len(w.batches) != 1 {
		t.Fatalf("tokens = %v, sessions = %v", w.tokens, w.batches)
	}
}

// A failed token write is requeued alone; the sessions written beside it are
// not written again.
func TestFailedTokenWriteIsRequeuedAlone(t *testing.T) {
	w := &recWriter{failToken: errors.New("disk")}
	s := New(w, nil)
	at := time.Now()
	s.SessionSeen("a", at)
	s.TokenUsed("t", at)
	if err := s.Flush(context.Background()); err == nil {
		t.Fatal("no error")
	}
	w.failToken = nil
	if err := s.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.batches) != 1 || len(w.tokens) != 1 || !w.tokens[0]["t"].Equal(at) {
		t.Fatalf("tokens = %v, sessions = %v", w.tokens, w.batches)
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
