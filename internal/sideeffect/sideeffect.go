// Package sideeffect is the one sink for side effects of reads (AD-30): a
// read never opens a write transaction; it records an effect here and one
// background writer drains the effects into instance.db.
//
// v0 carries the last-use time of sessions and access tokens, best effort and
// at most once a minute for each.
package sideeffect

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Writer persists drained effects. store/sqlite implements it.
type Writer interface {
	// TouchSessions records each session's last use (keyed by session hash).
	TouchSessions(ctx context.Context, seen map[string]time.Time) error
	// TouchTokens records each access token's last use (keyed by token id).
	TouchTokens(ctx context.Context, used map[string]time.Time) error
}

// MinInterval is the shortest gap between two writes for one key.
const MinInterval = time.Minute

// retryDelay is the wait before retrying a failed write.
var retryDelay = 5 * time.Second

// effect is what a last-use time belongs to.
type effect int

const (
	sessionUse effect = iota
	tokenUse
	effects
)

type key struct {
	effect effect
	id     string // session hash or token id
}

// Sink collects effects and writes them in the background.
type Sink struct {
	w   Writer
	log *slog.Logger

	mu      sync.Mutex
	pending map[key]time.Time // last use not yet written
	written map[key]time.Time // when last written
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
		pending: map[key]time.Time{},
		written: map[key]time.Time{},
		wake:    make(chan struct{}, 1),
		now:     time.Now,
	}
}

// SessionSeen records that a session was used at at. It never blocks and is
// dropped when the session was written less than MinInterval ago.
func (s *Sink) SessionSeen(hash string, at time.Time) { s.record(key{sessionUse, hash}, at) }

// TokenUsed records that an access token was used at at, under the same
// rules as SessionSeen.
func (s *Sink) TokenUsed(tokenID string, at time.Time) { s.record(key{tokenUse, tokenID}, at) }

func (s *Sink) record(k key, at time.Time) {
	s.mu.Lock()
	if last, ok := s.written[k]; ok && at.Sub(last) < MinInterval {
		s.mu.Unlock()
		return
	}
	if p, ok := s.pending[k]; !ok || at.After(p) {
		s.pending[k] = at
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
	pending := s.pending
	s.pending = map[key]time.Time{}
	now := s.now()
	for k := range pending {
		s.written[k] = now
	}
	// Forget keys written long ago so the map stays small.
	for k, at := range s.written {
		if now.Sub(at) > 2*MinInterval {
			delete(s.written, k)
		}
	}
	s.mu.Unlock()

	var batches [effects]map[string]time.Time
	for k, at := range pending {
		if batches[k.effect] == nil {
			batches[k.effect] = map[string]time.Time{}
		}
		batches[k.effect][k.id] = at
	}
	write := [effects]func(context.Context, map[string]time.Time) error{
		sessionUse: s.w.TouchSessions,
		tokenUse:   s.w.TouchTokens,
	}
	var errs []error
	for e, batch := range batches {
		if len(batch) == 0 {
			continue
		}
		if err := write[e](ctx, batch); err != nil {
			s.requeue(effect(e), batch)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// requeue puts a failed batch back for the next flush, keeping any newer
// time recorded meanwhile, and lifts the once-a-minute suppression.
func (s *Sink) requeue(e effect, batch map[string]time.Time) {
	s.mu.Lock()
	for id, at := range batch {
		k := key{e, id}
		delete(s.written, k)
		if p, ok := s.pending[k]; !ok || at.After(p) {
			s.pending[k] = at
		}
	}
	s.mu.Unlock()
}
