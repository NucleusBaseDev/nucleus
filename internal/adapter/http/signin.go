package http

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	nethttp "net/http"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Password attempts: which sign-in limit applies, and the cookie that tells a
// browser that has signed in before from any other.

const (
	// browserCookiePrefix starts the name of a browser cookie. Each user of
	// the browser has their own, so an id remembered for one account never
	// counts for another, whoever put it there.
	browserCookiePrefix = "nucleus_browser_"
	// browserCookiePath covers the commands that check or set a password and
	// nothing else: no page or read needs the cookie.
	browserCookiePath = "/api/v1/cmd"
	// maxBrowserCookies caps the lookups one request can cause.
	maxBrowserCookies = 5
)

// browserCookieName names the cookie by a hash: a username may hold characters
// a cookie name can't.
func browserCookieName(username string) string {
	sum := sha256.Sum256([]byte(org.NormalizeUsername(username)))
	return browserCookiePrefix + hex.EncodeToString(sum[:8])
}

// browser is a browser remembered for a user: its id (the cookie value) and
// the id's hash, the only form stored. Zero when it isn't remembered.
type browser struct{ raw, hash string }

func setBrowserCookie(w nethttp.ResponseWriter, r *nethttp.Request, username, raw string) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: browserCookieName(username), Value: raw, Path: browserCookiePath,
		MaxAge:   int(org.BrowserLifetime / time.Second),
		HttpOnly: true, SameSite: nethttp.SameSiteLaxMode, Secure: requestInfo(r).Secure,
	})
}

// requestBrowser is the browser a request about the username comes from. A
// malformed id, or one not remembered for that user, is no browser: someone
// else may have planted it.
func (a *api) requestBrowser(ctx context.Context, r *nethttp.Request, username string) (browser, error) {
	// Another site under the same domain can set a cookie of this name too,
	// and the browser may send it first.
	cookies := r.CookiesNamed(browserCookieName(username))
	for _, c := range cookies[:min(len(cookies), maxBrowserCookies)] {
		b, err := base64.RawURLEncoding.DecodeString(c.Value)
		if err != nil || len(b) != 32 {
			continue
		}
		hash := hashSessionID(b)
		if ok, err := a.org.BrowserRemembered(ctx, hash, username, a.now()); err != nil {
			return browser{}, err
		} else if ok {
			return browser{raw: c.Value, hash: hash}, nil
		}
	}
	return browser{}, nil
}

// orNew returns the browser, or a fresh id for one that isn't remembered.
func (b browser) orNew() (browser, error) {
	if b.raw != "" {
		return b, nil
	}
	raw, hash, err := newSessionID()
	return browser{raw: raw, hash: hash}, err
}

// passwordAttempt is one password check under the sign-in limit. Once reserved
// it ends once, as a failure, a success or neither; ending it again, or ending
// one that was never reserved, does nothing.
type passwordAttempt struct {
	limit        *limiter
	now          func() time.Time
	user, client limitKey
	open         bool
	browser      browser
}

func (p *passwordAttempt) fail() {
	if p.open {
		p.open = false
		p.limit.fail(p.now(), p.user, p.client)
	}
}

func (p *passwordAttempt) succeed() {
	if p.open {
		p.open = false
		p.limit.succeed(p.now(), p.user, p.client)
	}
}

func (p *passwordAttempt) release() {
	if p.open {
		p.open = false
		p.limit.release(p.now(), p.user, p.client)
	}
}

// reserveAttempt counts an attempt on the username before its password is
// checked, or refuses it. A browser remembered for the username counts on its
// own limit, any other on the one they share; the client counts either way.
func (a *api) reserveAttempt(ctx context.Context, r *nethttp.Request, p *passwordAttempt, username string) error {
	b, err := a.requestBrowser(ctx, r, username)
	if err != nil {
		return err
	}
	p.browser, p.user, p.client = b, userKey(username), clientKey(clientIP(r))
	if b.hash != "" {
		p.user = browserKey(username, b.hash)
	}
	wait, ok := p.limit.reserve(p.now(), p.user, p.client)
	if !ok {
		a.auditLimited(ctx)
		return pipeline.Errorf(pipeline.CodeRateLimited, "too many sign-in attempts").
			WithDetails(map[string]any{"retryAfterSeconds": retrySeconds(wait)})
	}
	p.open = true
	return nil
}

// checkPassword runs the password check a command needs before Dispatch, under
// the sign-in limit, and names the browser in its payload. It returns ctx with
// the outcome for the handler; the caller ends the attempt p. Any other
// command leaves p unreserved.
func (a *api) checkPassword(ctx context.Context, r *nethttp.Request, p *passwordAttempt, name string, fields map[string]json.RawMessage, sess requestSession, password, current string) (context.Context, error) {
	switch name {
	case org.CmdSetupRoot:
		var err error
		if p.browser, err = p.browser.orNew(); err != nil {
			return ctx, err
		}
		setOwned(fields, "browserHash", p.browser.hash)
	case org.CmdSignIn:
		return a.checkSignIn(ctx, r, p, fields, password)
	case org.CmdChangePassword:
		return a.checkCurrentPassword(ctx, r, p, fields, sess, current)
	}
	return ctx, nil
}

func (a *api) checkSignIn(ctx context.Context, r *nethttp.Request, p *passwordAttempt, fields map[string]json.RawMessage, password string) (context.Context, error) {
	var username string
	if raw, ok := fields["username"]; !ok || json.Unmarshal(raw, &username) != nil {
		return ctx, pipeline.Errorf(pipeline.CodeValidation, "username must be a string")
	}
	err := a.reserveAttempt(ctx, r, p, username)
	if err != nil {
		return ctx, err
	}
	if p.browser, err = p.browser.orNew(); err != nil {
		return ctx, err
	}
	setOwned(fields, "browserHash", p.browser.hash)
	return a.org.CheckSignIn(ctx, username, password)
}

// checkCurrentPassword checks the current password of a user changing it: a
// wrong one counts toward the sign-in limit like a failed sign-in (FR-9).
func (a *api) checkCurrentPassword(ctx context.Context, r *nethttp.Request, p *passwordAttempt, fields map[string]json.RawMessage, sess requestSession, current string) (context.Context, error) {
	if err := a.reserveAttempt(ctx, r, p, sess.info.Username); err != nil {
		return ctx, err
	}
	// The change forgets the user's other browsers.
	setOwned(fields, "browserHash", p.browser.hash)
	ctx, match, err := a.org.CheckPassword(ctx, sess.info.UserID, current)
	if err != nil {
		return ctx, err
	}
	if !match {
		p.fail()
		return ctx, pipeline.Errorf(pipeline.CodeValidation, "the current password is wrong").
			WithDetails(map[string]any{"reason": "current_password"})
	}
	return ctx, nil
}
