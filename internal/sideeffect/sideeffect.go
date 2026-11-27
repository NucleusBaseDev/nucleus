// Package sideeffect is the one sink for side effects of reads (AD-30): a
// read never opens a write transaction; it records an effect here and one
// background writer drains the effects into instance.db.
//
// v0 carries sessions' last-use time, best effort and at most once a minute
// per session.
package sideeffect

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Writer persists drained effects. store/sqlite implements it.
type Writer interface {
	// TouchSessions records each session's last use (keyed by session hash).
	TouchSessions(ctx context.Context, seen map[string]time.Time) error
}

// MinInterval is the shortest gap between two writes for one key.
const MinInterval = time.Minute

// retryDelay is the wait before retrying a failed write.
var retryDelay = 5 * time.Second

// Sink collects effects and writes them in the background.
type Sink struct {
	w   Writer
	log *slog.Logger

	mu      sync.Mutex
	pending map[string]time.Time // session hash -> last seen
	written map[string]time.Time // session hash -> when last written
	wake    chan struct{}
	now     func() time.Time
}

// New returns a sink writing through w. Call Run to start the writer.
func New(w Writer, log *slog.Logger) *Sink {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Sink{
		w: w, log: log,
		pending: map[string]time.Time{},
		written: map[string]time.Time{},
		wake:    make(chan struct{}, 1),
		now:     time.Now,
	}
}

// SessionSeen records that a session was used at at. It never blocks and is
// dropped when the session was written less than MinInterval ago.
func (s *Sink) SessionSeen(hash string, at time.Time) {
	s.mu.Lock()
	if last, ok := s.written[hash]; ok && at.Sub(last) < MinInterval {
		s.mu.Unlock()
		return
	}
	if p, ok := s.pending[hash]; !ok || at.After(p) {
		s.pending[hash] = at
	}
	s.mu.Unlock()
	s.poke()
}

func (s *Sink) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run drains the sink until ctx is done, then flushes what is left.
func (s *Sink) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = s.Flush(flushCtx)
			cancel()
			return
		case <-s.wake:
			if err := s.Flush(ctx); err != nil && ctx.Err() == nil {
				s.log.Warn("side-effect write failed; retrying", slog.String("error", err.Error()))
				time.AfterFunc(retryDelay, s.poke)
			}
		}
	}
}

// Flush writes every pending effect now.
func (s *Sink) Flush(ctx context.Context) error {
	s.mu.Lock()
	batch := s.pending
	s.pending = map[string]time.Time{}
	now := s.now()
	for h := range batch {
		s.written[h] = now
	}
	// Forget keys written long ago so the map stays small.
	for h, at := range s.written {
		if now.Sub(at) > 2*MinInterval {
			delete(s.written, h)
		}
	}
	s.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	if err := s.w.TouchSessions(ctx, batch); err != nil {
		s.requeue(batch)
		return err
	}
	return nil
}

// requeue puts a failed batch back for the next flush, keeping any newer
// time recorded meanwhile, and lifts the once-a-minute suppression.
func (s *Sink) requeue(batch map[string]time.Time) {
	s.mu.Lock()
	for h, at := range batch {
		delete(s.written, h)
		if p, ok := s.pending[h]; !ok || at.After(p) {
			s.pending[h] = at
		}
	}
	s.mu.Unlock()
}
