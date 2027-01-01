package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// testSQL gives tests raw SQL on instance.db through a port.
const testSQL = "http.test.sql"

func init() {
	sqlite.RegisterPort(testSQL, func(q sqlite.Querier, _ pipeline.FileRef, _ *sqlite.Manager) any { return q })
}

const anaPassword = "ana's long password"

var (
	anaCookie  = browserCookieName("ana")
	rootCookie = browserCookieName("root")
)

// anaServer has a user "ana" and returns the browser she signed in from.
func anaServer(t *testing.T) (*server, *client, string) {
	t.Helper()
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	ana, id := newUserClient(t, s, root, "ana", anaPassword, "192.0.2.10")
	return s, ana, id
}

func (c *client) signInAs(username, password string) int {
	c.s.t.Helper()
	return c.cmdWith(org.CmdSignIn, map[string]string{"username": username, "password": password}, nil).Code
}

// guess tries n wrong passwords for ana, each from a new address and without
// a cookie, and returns how many reached the password check.
func (s *server) guess(n int) int {
	s.t.Helper()
	reached := 0
	for i := range n {
		c := s.client()
		c.ip = fmt.Sprintf("198.51.100.%d", i+1)
		switch code := c.signInAs("ana", "a wrong password"); code {
		case 401:
			reached++
		case 429:
		default:
			s.t.Fatalf("guess %d = %d", i+1, code)
		}
	}
	return reached
}

// visitor is a client at its own address, with a browser cookie for ana when
// value isn't "".
func (s *server) visitor(ip, value string) *client {
	c := s.client()
	c.ip = ip
	if value != "" {
		c.cookies[anaCookie] = &nethttp.Cookie{Name: anaCookie, Value: value}
	}
	return c
}

func (s *server) mustSignIn(c *client, what string, want int) {
	s.t.Helper()
	if code := c.signInAs("ana", anaPassword); code != want {
		s.t.Fatalf("%s: sign-in = %d, want %d", what, code, want)
	}
}

// The two abuse cases over several windows. Lockout: the browser ana has used
// signs in throughout. Distributed guessing: without her cookie, five guesses
// a window reach the password check from any number of addresses, also when she
// signs in meanwhile.
func TestLockoutAbuseLeavesTheRememberedBrowserIn(t *testing.T) {
	s, ana, _ := anaServer(t)
	for window := range 3 {
		if got := s.guess(4); got != 4 {
			t.Fatalf("window %d: %d of the first 4 guesses reached the check", window, got)
		}
		s.mustSignIn(ana, "before the lock", 200)
		if got := s.guess(6); got != 1 {
			t.Fatalf("window %d: %d more guesses after ana signed in, want 1", window, got)
		}
		s.mustSignIn(ana, "during the lock", 200)
		if got := s.guess(3); got != 0 {
			t.Fatalf("window %d: ana's sign-in gave the attacker %d guesses", window, got)
		}
		s.clock = s.clock.Add(limitLock + time.Second)
	}
}

// Accepted risk: during an attack a browser that is new to ana is locked out.
// It recovers when an administrator unlocks her, and when the lock ends.
func TestNewBrowserIsLockedDuringAnAttackAndRecovers(t *testing.T) {
	s := newServer(t, rootPassword)
	limit := NewSignInLimiter()
	s.serve(sqlite.NewOrgStore(s.m), limit)
	root := s.client()
	root.signIn(rootPassword)
	newUserClient(t, s, root, "ana", anaPassword, "192.0.2.10")

	s.guess(5)
	s.mustSignIn(s.visitor("192.0.2.11", ""), "new browser during the attack", 429)
	limit.UnlockUsername("ana")
	laptop := s.visitor("192.0.2.11", "")
	s.mustSignIn(laptop, "after the unlock", 200)

	s.guess(5)
	s.mustSignIn(s.visitor("192.0.2.12", ""), "another new browser", 429)
	s.mustSignIn(laptop, "the browser remembered after the unlock", 200)
	s.clock = s.clock.Add(limitLock + time.Second)
	s.mustSignIn(s.visitor("192.0.2.12", ""), "after the lock ended", 200)
}

// A remembered browser has five failures of its own, for sign-in and for
// changing the password alike, and they don't lock ana out elsewhere.
func TestRememberedBrowserHasItsOwnLimit(t *testing.T) {
	s, ana, _ := anaServer(t)
	for i := range 5 {
		ana.ip = fmt.Sprintf("203.0.113.%d", i+1)
		if i < 3 {
			if code := ana.signInAs("ana", "a wrong password"); code != 401 {
				t.Fatalf("failure %d = %d", i+1, code)
			}
			continue
		}
		rec := ana.cmd(org.CmdChangePassword, map[string]string{"currentPassword": "not it", "password": "another long password"})
		if rec.Code != 400 {
			t.Fatalf("failure %d = %d %s", i+1, rec.Code, rec.Body)
		}
	}
	ana.ip = "203.0.113.9"
	s.mustSignIn(ana, "sixth attempt", 429)
	if rec := ana.cmd(org.CmdChangePassword, map[string]string{"currentPassword": anaPassword, "password": "another long password"}); rec.Code != 429 {
		t.Fatalf("change after the lock = %d %s", rec.Code, rec.Body)
	}
	s.mustSignIn(s.visitor("192.0.2.12", ""), "another browser", 200)
}

// Changing the password works from a remembered browser during an attack. A
// session without the cookie, as from before browsers were remembered, uses
// the shared limit.
func TestChangePasswordUsesTheBrowsersLimit(t *testing.T) {
	s, ana, _ := anaServer(t)
	s.guess(5)
	change := map[string]string{"currentPassword": anaPassword, "password": "ana's newer password"}
	cookie := ana.cookies[anaCookie]
	delete(ana.cookies, anaCookie)
	if rec := ana.cmd(org.CmdChangePassword, change); rec.Code != 429 {
		t.Fatalf("change without the cookie = %d %s", rec.Code, rec.Body)
	}
	ana.cookies[anaCookie] = cookie
	if rec := ana.cmd(org.CmdChangePassword, change); rec.Code != 200 {
		t.Fatalf("change from the remembered browser = %d %s", rec.Code, rec.Body)
	}
	if got := s.guess(3); got != 0 {
		t.Fatalf("the change gave the attacker %d guesses", got)
	}
}

// Any cookie but ana's own gets the shared limit.
func TestOtherBrowserCookiesUseTheSharedLimit(t *testing.T) {
	s, ana, _ := anaServer(t)
	root := s.visitor("192.0.2.50", "")
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	own := ana.cookies[anaCookie].Value
	s.guess(5)
	for name, value := range map[string]string{
		"forged":         base64.RawURLEncoding.EncodeToString(make([]byte, 32)),
		"malformed":      "not base64!",
		"short":          own[:20],
		"another user's": root.cookies[rootCookie].Value,
	} {
		t.Run(name, func(t *testing.T) {
			if code := s.visitor("192.0.2.60", value).signInAs("ana", anaPassword); code != 429 {
				t.Fatalf("sign-in = %d, want 429", code)
			}
		})
	}
	s.mustSignIn(s.visitor("192.0.2.61", own), "her own cookie", 200)
}

// Another site under the same domain can set the cookie too, and the browser
// may send it first: it doesn't hide ana's own. Only the first few are tried.
func TestCookiesSetElsewhereDontHideTheBrowser(t *testing.T) {
	s, ana, _ := anaServer(t)
	own := anaCookie + "=" + ana.cookies[anaCookie].Value
	forged := anaCookie + "=" + base64.RawURLEncoding.EncodeToString(make([]byte, 32)) + "; "
	s.guess(5)
	for planted, want := range map[int]int{1: 200, maxBrowserCookies - 1: 200, maxBrowserCookies: 429} {
		c := s.visitor("192.0.2.60", "")
		rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "ana", "password": anaPassword},
			map[string]string{"Cookie": strings.Repeat(forged, planted) + own})
		if rec.Code != want {
			t.Errorf("%d planted: sign-in = %d, want %d", planted, rec.Code, want)
		}
	}
}

// 180 days after the last sign-in from it, a browser is like any other.
func TestBrowserIsForgottenAfterItsLifetime(t *testing.T) {
	s, ana, _ := anaServer(t)
	s.clock = s.clock.Add(org.BrowserLifetime - time.Hour)
	s.guess(5)
	s.mustSignIn(ana, "within the lifetime", 200)
	s.clock = s.clock.Add(2 * time.Hour)
	s.guess(5)
	s.mustSignIn(ana, "after the lifetime", 429)
}

// A password reset forgets every browser; a deactivated user's don't count.
func TestResetAndDeactivationForgetBrowsers(t *testing.T) {
	s, ana, id := anaServer(t)
	root := s.visitor("192.0.2.50", "")
	root.signIn(rootPassword)
	if rec := root.cmd(org.CmdResetPassword, map[string]string{"userId": id, "password": anaPassword}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	s.guess(5)
	s.mustSignIn(ana, "after a reset", 429)

	s.clock = s.clock.Add(limitLock + time.Second)
	s.mustSignIn(ana, "after the lock", 200)
	setActive := func(active bool) {
		t.Helper()
		if rec := root.cmd(org.CmdSetUserActive, map[string]any{"userId": id, "active": active}); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
	}
	setActive(false)
	s.guess(5)
	s.mustSignIn(ana, "while deactivated", 429)
	setActive(true)
	s.mustSignIn(ana, "the browser after activating", 429)
}

// The memory of a browser is in the database: a restarted server has it, and
// starts with no locks.
func TestRememberedBrowserSurvivesARestart(t *testing.T) {
	s, ana, _ := anaServer(t)
	s.guess(5)
	s.serve(sqlite.NewOrgStore(s.m), NewSignInLimiter())
	if got := s.guess(10); got != 5 {
		t.Fatalf("%d guesses after the restart, want 5", got)
	}
	s.mustSignIn(ana, "after the restart", 200)
}

// The cookie is out of scripts' reach, goes only to commands and outlives the
// session. Each user of the browser has their own, which stays the
// same across sign-ins.
func TestBrowserCookie(t *testing.T) {
	s, ana, id := anaServer(t)
	ck := ana.cookies[anaCookie]
	if ck == nil || !ck.HttpOnly || ck.Secure || ck.SameSite != nethttp.SameSiteLaxMode ||
		ck.Path != "/api/v1/cmd" || ck.MaxAge != 180*24*60*60 {
		t.Fatalf("cookie = %+v", ck)
	}
	first := ck.Value
	if rec := ana.cmd(org.CmdSignOut, map[string]any{}); rec.Code != 200 || ana.cookies[anaCookie] == nil {
		t.Fatalf("sign-out = %d, cookies %v", rec.Code, ana.cookies)
	}
	s.mustSignIn(ana, "again", 200)
	if rec := ana.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if got := ana.cookies[anaCookie].Value; got != first || ana.cookies[rootCookie] == nil || ana.cookies[rootCookie].Value == first {
		t.Fatalf("ana's id kept: %v; root's = %v, want one of its own", got == first, ana.cookies[rootCookie])
	}
	if n := s.count(`SELECT count(*) FROM user_browsers WHERE user_id IN (?, ?)`, id, org.RootUserID); n != 3 {
		t.Fatalf("remembered = %d, want ana's one and root's two", n)
	}
	over := s.visitor("192.0.2.70", "")
	over.tls = true
	s.mustSignIn(over, "over TLS", 200)
	if !over.cookies[anaCookie].Secure {
		t.Fatal("the cookie over TLS isn't Secure")
	}
}

// Setting root up signs in, so it remembers the browser too.
func TestSetupRemembersTheBrowser(t *testing.T) {
	s := newServer(t, "")
	c := s.client()
	if rec := c.cmdWith(org.CmdSetupRoot, map[string]string{"token": s.token, "password": rootPassword}, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	for i := range 5 {
		s.visitor(fmt.Sprintf("198.51.100.%d", i+1), "").signIn("a wrong password")
	}
	if rec := s.visitor("192.0.2.11", "").signIn(rootPassword); rec.Code != 429 {
		t.Fatalf("new browser = %d", rec.Code)
	}
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("the browser that set root up = %d %s", rec.Code, rec.Body)
	}
}

// An id not remembered for the user isn't adopted, whether it came as a cookie
// or in the payload, even one remembered for whoever planted it; a failed
// sign-in remembers and sets nothing.
func TestPlantedBrowserIsNotAdopted(t *testing.T) {
	s, _, id := anaServer(t)
	planted := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	plantedHash := hashSessionID(bytes.Repeat([]byte{7}, 32))
	c := s.visitor("192.0.2.11", planted)

	rows := s.count(`SELECT count(*) FROM user_browsers`)
	if code := c.signInAs("ana", "a wrong password"); code != 401 || c.cookies[anaCookie].Value != planted {
		t.Fatalf("failed sign-in = %d, cookie %v", code, c.cookies[anaCookie])
	}
	if n := s.count(`SELECT count(*) FROM user_browsers`); n != rows {
		t.Fatalf("a failed sign-in changed the browsers: %d, was %d", n, rows)
	}
	rec := c.cmdWith(org.CmdSignIn, map[string]string{"username": "ana", "password": anaPassword,
		"browserHash": plantedHash, "browserhash": plantedHash}, nil)
	if rec.Code != 200 || c.cookies[anaCookie].Value == planted {
		t.Fatalf("sign-in = %d, planted value kept: %v", rec.Code, c.cookies[anaCookie].Value == planted)
	}
	if s.count(`SELECT count(*) FROM user_browsers WHERE browser_hash = ?`, plantedHash) != 0 {
		t.Fatal("the planted browser is remembered")
	}
	root := s.visitor("192.0.2.50", "")
	root.signIn(rootPassword)
	mallory, _ := newUserClient(t, s, root, "mallory", "mallory's password", "192.0.2.80")
	theirs := mallory.cookies[browserCookieName("mallory")].Value
	victim := s.visitor("192.0.2.12", theirs)
	s.mustSignIn(victim, "with another account's browser", 200)
	if victim.cookies[anaCookie].Value == theirs {
		t.Fatal("ana's browser took mallory's id")
	}
	// Nor can a password change keep a browser the client names.
	c.cmd(org.CmdChangePassword, map[string]string{"currentPassword": anaPassword, "password": "ana's newer password", "browserHash": plantedHash})
	if n := s.count(`SELECT count(*) FROM user_browsers WHERE user_id = ?`, id); n != 1 {
		t.Fatalf("browsers after the change = %d, want this one", n)
	}
}

// Neither the raw id nor its hash leaves the server except as the cookie, and
// the raw id isn't stored.
func TestBrowserIDStaysSecret(t *testing.T) {
	s, ana, _ := anaServer(t)
	raw := ana.cookies[anaCookie].Value
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	rec := ana.cmdWith(org.CmdSignIn, map[string]string{"username": "ana", "password": anaPassword}, nil)
	for what, text := range map[string]string{"response": rec.Body.String(), "logs": s.logs.String()} {
		if bytes.Contains([]byte(text), []byte(raw)) || bytes.Contains([]byte(text), []byte(hashSessionID(b))) {
			t.Errorf("the browser is in the %s", what)
		}
	}
	if n := s.count(`SELECT count(*) FROM audit_log WHERE instr(COALESCE(details, ''), ?) > 0`, hashSessionID(b)); n != 0 {
		t.Error("the browser is in the audit log")
	}
	_ = s.m.Close()
	files, _ := filepath.Glob(filepath.Join(s.dir, "instance.db*"))
	if len(files) == 0 {
		t.Fatal("no database files")
	}
	for _, f := range files {
		all, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(all, []byte(raw)) || bytes.Contains(all, b) {
			t.Errorf("the raw browser id is in %s", filepath.Base(f))
		}
	}
}

// brokenBrowsers fails every browser lookup.
type brokenBrowsers struct{ org.Store }

func (brokenBrowsers) BrowserRemembered(context.Context, string, string, time.Time) (bool, error) {
	return false, errors.New("disk error")
}

// When the browser can't be looked up the attempt is refused, never let past
// the limit.
func TestBrowserLookupErrorRefusesTheAttempt(t *testing.T) {
	s, ana, _ := anaServer(t)
	s.serve(brokenBrowsers{sqlite.NewOrgStore(s.m)}, NewSignInLimiter())
	attempts := s.count(`SELECT count(*) FROM audit_log WHERE kind LIKE 'sign_in%'`)
	if code := ana.signInAs("ana", anaPassword); code < 500 {
		t.Fatalf("sign-in = %d, want a server error", code)
	}
	if n := s.count(`SELECT count(*) FROM audit_log WHERE kind LIKE 'sign_in%'`); n != attempts {
		t.Fatal("the attempt reached the sign-in handler")
	}
}

// serve replaces the handler, as a restart does, over the same database.
func (s *server) serve(st org.Store, limit *SignInLimiter) {
	s.h = New(Config{
		Logger: slog.New(slog.NewJSONHandler(s.logs, nil)), Static: testStatic, Dispatcher: s.d,
		Org: org.NewReader(st), Seen: s.seen, SignInLimiter: limit, Now: func() time.Time { return s.clock },
	})
}

// exec writes to instance.db what no command does yet.
func (s *server) exec(q string, args ...any) {
	s.t.Helper()
	tx, err := s.m.Begin(context.Background(), pipeline.InstanceFile())
	if err != nil {
		s.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Port(testSQL).(sqlite.Querier).ExecContext(context.Background(), q, args...); err != nil {
		s.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		s.t.Fatal(err)
	}
}
