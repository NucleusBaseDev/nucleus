package http

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
)

// Sign-in rate limiting (NFR-9, AD-33): in memory, per username and per
// client IP. A browser remembered for the username has a key of its own in
// place of the username's, so failures elsewhere can't lock it out and its own
// can't lock anyone else out. limitFailures failures within limitWindow lock
// that key for limitLock. Attempts are reserved before Dispatch and in-flight
// attempts count toward the limit, so concurrent sign-ins cannot all slip
// through.
const (
	limitFailures = 5
	limitWindow   = 15 * time.Minute
	limitLock     = 15 * time.Minute
	// limitMaxKeys caps memory: past it, expired keys are swept, then the
	// least recently used idle keys are evicted. Locked keys and keys with
	// attempts in flight are kept.
	limitMaxKeys = 10000
	// inFlightRetry is the wait reported when only in-flight attempts fill
	// the limit.
	inFlightRetry = time.Second
)

// limitKey names what a limit applies to. A struct, so that no username can
// spell another key.
type limitKey struct {
	kind limitKind
	// name is the normalized username, or the client's IP address.
	name string
	// browser is a remembered browser's hash; "" is the limit every other
	// browser shares.
	browser string
}

type limitKind int

const (
	limitUser limitKind = iota + 1
	limitClient
)

func userKey(username string) limitKey {
	return limitKey{kind: limitUser, name: org.NormalizeUsername(username)}
}

// browserKey is for a browser the store remembers for the username, never for
// one that only claims to be: each such key allows limitFailures more guesses.
func browserKey(username, browserHash string) limitKey {
	return limitKey{kind: limitUser, name: org.NormalizeUsername(username), browser: browserHash}
}

func clientKey(ip string) limitKey { return limitKey{kind: limitClient, name: ip} }

type limitEntry struct {
	failures    []time.Time
	lockedUntil time.Time
	inFlight    int
	lastUsed    time.Time
}

// SignInLimiter is shared by HTTP sign-in and the local recovery control.
type SignInLimiter struct {
	mu      sync.Mutex
	keys    map[limitKey]*limitEntry
	maxKeys int
}

type limiter = SignInLimiter

func NewSignInLimiter() *SignInLimiter {
	return &SignInLimiter{keys: map[limitKey]*limitEntry{}, maxKeys: limitMaxKeys}
}
func newLimiter() *limiter { return NewSignInLimiter() }

// UnlockUsername clears failures and locks of the username, for the shared key
// and every remembered browser's, retaining every outstanding reservation.
func (l *SignInLimiter) UnlockUsername(username string) {
	l.UnlockUsernameBefore(context.Background(), username)
}

// UnlockUsernameBefore checks the request deadline under the limiter lock, so
// a request waiting for that lock cannot clear it after the deadline expires.
func (l *SignInLimiter) UnlockUsernameBefore(ctx context.Context, username string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if deadline, ok := ctx.Deadline(); ctx.Err() != nil || (ok && !time.Now().Before(deadline)) {
		return false
	}
	name := org.NormalizeUsername(username)
	for key, e := range l.keys {
		if key.kind != limitUser || key.name != name {
			continue
		}
		if e.inFlight == 0 {
			delete(l.keys, key)
		} else {
			e.failures = nil
			e.lockedUntil = time.Time{}
		}
	}
	return true
}

func (e *limitEntry) prune(now time.Time) {
	kept := e.failures[:0]
	for _, t := range e.failures {
		if now.Sub(t) < limitWindow {
			kept = append(kept, t)
		}
	}
	e.failures = kept
}

// reserve atomically checks every key and, when none is over the limit,
// counts one in-flight attempt on each. It returns how long to wait when
// refused. Every successful reserve is followed by fail, succeed or release.
func (l *limiter) reserve(now time.Time, keys ...limitKey) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var wait time.Duration
	for _, k := range keys {
		e := l.keys[k]
		if e == nil {
			continue
		}
		if now.Before(e.lockedUntil) {
			wait = max(wait, e.lockedUntil.Sub(now))
			continue
		}
		e.prune(now)
		if len(e.failures)+e.inFlight >= limitFailures {
			w := inFlightRetry
			if len(e.failures) >= limitFailures {
				w = limitWindow - now.Sub(e.failures[len(e.failures)-limitFailures])
			}
			wait = max(wait, w)
		}
	}
	if wait > 0 {
		return wait, false
	}
	for _, k := range keys {
		e := l.keys[k]
		if e == nil {
			e = &limitEntry{}
			l.keys[k] = e
		}
		e.inFlight++
		e.lastUsed = now
	}
	l.evict(now)
	return 0, true
}

// fail ends reserved attempts as failures; the limitFailures-th within the
// window locks the key.
func (l *limiter) fail(now time.Time, keys ...limitKey) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		e := l.end(k, now)
		e.prune(now)
		e.failures = append(e.failures, now)
		if len(e.failures) >= limitFailures {
			e.lockedUntil = now.Add(limitLock)
			e.failures = nil
		}
	}
}

// succeed ends reserved attempts; a successful sign-in clears its own user
// key only. One from a remembered browser leaves the username's shared key as
// it is: clearing it would hand an attacker new guesses.
func (l *limiter) succeed(now time.Time, user, client limitKey) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.end(client, now)
	if e := l.end(user, now); e.inFlight == 0 {
		delete(l.keys, user)
	} else {
		e.failures, e.lockedUntil = nil, time.Time{}
	}
}

// release ends reserved attempts that were neither a failure nor a success
// (validation errors, store errors).
func (l *limiter) release(now time.Time, keys ...limitKey) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		l.end(k, now)
	}
}

func (l *limiter) end(k limitKey, now time.Time) *limitEntry {
	e := l.keys[k]
	if e == nil {
		e = &limitEntry{}
		l.keys[k] = e
	}
	if e.inFlight > 0 {
		e.inFlight--
	}
	e.lastUsed = now
	return e
}

// evict keeps the map at most maxKeys entries when it can: first expired
// keys go, then the least recently used idle keys (not locked, nothing in
// flight).
func (l *limiter) evict(now time.Time) {
	if len(l.keys) <= l.maxKeys {
		return
	}
	var idle []limitKey
	for k, e := range l.keys {
		if now.Before(e.lockedUntil) || e.inFlight > 0 {
			continue
		}
		e.prune(now)
		if len(e.failures) == 0 {
			delete(l.keys, k)
			continue
		}
		idle = append(idle, k)
	}
	if over := len(l.keys) - l.maxKeys; over > 0 {
		sort.Slice(idle, func(i, j int) bool { return l.keys[idle[i]].lastUsed.Before(l.keys[idle[j]].lastUsed) })
		for _, k := range idle[:min(over, len(idle))] {
			delete(l.keys, k)
		}
	}
}

func retrySeconds(d time.Duration) int { return int(math.Ceil(d.Seconds())) }
