package org

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Remembered browsers (AD-33, NFR-9). A browser that has signed in as a user
// gets its own sign-in limit for that username, so failures from elsewhere
// can't lock the user out of it. The adapter keeps a random id in a cookie, one
// for each user of the browser; only its hash comes here.

const (
	// BrowserLifetime is how long a browser is remembered after the user's
	// last sign-in from it.
	BrowserLifetime = 180 * 24 * time.Hour
	// maxUserBrowsers caps the browsers remembered for one user; the one
	// with the oldest sign-in is forgotten first.
	maxUserBrowsers = 20
)

// Browser is a browser remembered for a user: only the SHA-256 of its id.
type Browser struct {
	Hash         string
	UserID       string
	CreatedAt    time.Time
	LastSignInAt time.Time
}

// BrowserPort stores remembered browsers, bound to one write transaction.
type BrowserPort interface {
	// RememberBrowser stores a sign-in: a new browser, or a later
	// LastSignInAt for one already remembered for the user.
	RememberBrowser(ctx context.Context, b Browser) error
	// DeleteExpiredBrowsers forgets the user's browsers last signed in from
	// at or before the cut-off.
	DeleteExpiredBrowsers(ctx context.Context, userID string, before time.Time) error
	// DeleteOldestBrowsers forgets the user's browsers with the oldest
	// sign-ins until `keep` are left besides currentHash, which stays.
	DeleteOldestBrowsers(ctx context.Context, userID, currentHash string, keep int) error
	// DeleteUserBrowsers forgets every browser of the user except the one
	// with keepHash ("" keeps none).
	DeleteUserBrowsers(ctx context.Context, userID, keepHash string) error
}

// BrowserStore is the read side of remembered browsers.
type BrowserStore interface {
	// BrowserRemembered reports whether the browser is remembered for the
	// active user with this username and was signed in from after the cut-off.
	// The lookup starts from the browser, so its cost says nothing about
	// whether the username exists.
	BrowserRemembered(ctx context.Context, hash, usernameFold string, after time.Time) (bool, error)
}

// BrowserRemembered reports whether the browser with this hash is remembered
// at now for the username.
func (r *Reader) BrowserRemembered(ctx context.Context, hash, username string, now time.Time) (bool, error) {
	if !validSessionHash(hash) {
		return false, nil
	}
	return r.store.BrowserRemembered(ctx, hash, foldName(username), now.Add(-BrowserLifetime))
}

// checkBrowserHash accepts the adapter's browser hash, or "" for none.
func checkBrowserHash(hash string) error {
	if hash != "" && !validSessionHash(hash) {
		return shared.Invalid("browser", "malformed browser")
	}
	return nil
}

// rememberBrowser records a successful sign-in from the browser and forgets
// the user's expired and surplus ones.
func rememberBrowser(ctx context.Context, p BrowserPort, userID, hash string, at time.Time) error {
	if hash == "" {
		return nil
	}
	if err := p.DeleteExpiredBrowsers(ctx, userID, at.Add(-BrowserLifetime)); err != nil {
		return err
	}
	if err := p.RememberBrowser(ctx, Browser{Hash: hash, UserID: userID, CreatedAt: at, LastSignInAt: at}); err != nil {
		return err
	}
	return p.DeleteOldestBrowsers(ctx, userID, hash, maxUserBrowsers-1)
}
