package org_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func browserHash(seed string) string { return sessionHash("browser " + seed) }

func (w *world) signInFrom(username, password, session, browser string) error {
	w.t.Helper()
	b, err := w.dispatch(org.CmdSignIn, map[string]string{"username": username, "password": password,
		"sessionHash": sessionHash(session), "browserHash": browser}, access.Anonymous())
	if err != nil {
		return err
	}
	var sr org.SessionResult
	w.decode(b, &sr)
	if !sr.Authenticated {
		return pipeline.Errorf(pipeline.CodeUnauthenticated, "not signed in")
	}
	return nil
}

func (w *world) remembered(username, seed string) bool {
	w.t.Helper()
	ok, err := w.r.BrowserRemembered(context.Background(), browserHash(seed), username, time.Now())
	if err != nil {
		w.t.Fatal(err)
	}
	return ok
}

func (w *world) browsers(userID string) int {
	return w.count(pipeline.InstanceFile(), "SELECT count(*) FROM user_browsers WHERE user_id = ?", userID)
}

// Only a successful sign-in remembers a browser, and a malformed hash never
// gets in.
func TestSignInRemembersTheBrowser(t *testing.T) {
	w := newWorld(t)
	u := w.user("ana")
	if err := w.signInFrom("ana", "a wrong password", "s1", browserHash("a")); err == nil || w.browsers(u) != 0 {
		t.Fatalf("failed sign-in: %v, %d browsers", err, w.browsers(u))
	}
	if code, reason := codeOf(w.signInFrom("ana", firstPassword, "s2", "x")); code != pipeline.CodeValidation || reason != "browser" {
		t.Fatalf("malformed hash = %v %v", code, reason)
	}
	for _, s := range []string{"s3", "s4"} {
		if err := w.signInFrom("ana", firstPassword, s, browserHash("a")); err != nil {
			t.Fatal(err)
		}
	}
	if !w.remembered(" ANA ", "a") || w.remembered("root", "a") || w.remembered("ana", "b") || w.browsers(u) != 1 {
		t.Fatalf("remembered: ana %v, root %v, another browser %v, rows %d",
			w.remembered("ana", "a"), w.remembered("root", "a"), w.remembered("ana", "b"), w.browsers(u))
	}
}

// At most 20 browsers per user: the one not used for longest goes first. One
// past its lifetime goes at the next sign-in.
func TestBrowsersPerUserAreCapped(t *testing.T) {
	w := newWorld(t)
	u := w.user("ana")
	base := time.Now().Add(-time.Hour)
	for i := range 20 {
		at := base.Add(time.Duration(i) * time.Minute)
		w.remember(org.Browser{Hash: browserHash(strconv.Itoa(i)), UserID: u, CreatedAt: base, LastSignInAt: at})
	}
	// Signing in again from the oldest makes it the newest.
	if err := w.signInFrom("ana", firstPassword, "s1", browserHash("0")); err != nil {
		t.Fatal(err)
	}
	if err := w.signInFrom("ana", firstPassword, "s2", browserHash("new")); err != nil {
		t.Fatal(err)
	}
	if n := w.browsers(u); n != 20 || w.remembered("ana", "1") || !w.remembered("ana", "0") || !w.remembered("ana", "2") || !w.remembered("ana", "new") {
		t.Fatalf("%d browsers; oldest kept %v, reused kept %v, next kept %v, new kept %v", n,
			w.remembered("ana", "1"), w.remembered("ana", "0"), w.remembered("ana", "2"), w.remembered("ana", "new"))
	}

	old := w.user("ben")
	past := time.Now().Add(-org.BrowserLifetime - time.Minute)
	w.remember(org.Browser{Hash: browserHash("old"), UserID: old, CreatedAt: past, LastSignInAt: past})
	if w.remembered("ben", "old") {
		t.Fatal("a browser past its lifetime is remembered")
	}
	if err := w.signInFrom("ben", firstPassword, "s3", browserHash("ben's")); err != nil {
		t.Fatal(err)
	}
	if n := w.browsers(old); n != 1 {
		t.Fatalf("expired browser kept: %d rows", n)
	}
}

// Changing the password keeps this browser and forgets the user's others; a
// reset forgets them all. Other users aren't affected.
func TestPasswordCommandsForgetBrowsers(t *testing.T) {
	w := newWorld(t)
	u, other := w.user("ana"), w.user("ben")
	for i, b := range []string{"desk", "phone"} {
		if err := w.signInFrom("ana", firstPassword, "s"+strconv.Itoa(i), browserHash(b)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.signInFrom("ben", firstPassword, "ben", browserHash("ben's")); err != nil {
		t.Fatal(err)
	}
	const next = "the second long password"
	w.must(w.actor(u), org.CmdChangePassword, map[string]string{"sessionHash": sessionHash("s0"), "browserHash": browserHash("desk"),
		"currentPassword": firstPassword, "password": next})
	if !w.remembered("ana", "desk") || w.remembered("ana", "phone") || !w.remembered("ben", "ben's") {
		t.Fatalf("after a change: this browser %v, the other %v, ben's %v",
			w.remembered("ana", "desk"), w.remembered("ana", "phone"), w.remembered("ben", "ben's"))
	}
	w.must(w.root, org.CmdResetPassword, map[string]string{"userId": u, "password": firstPassword})
	if w.browsers(u) != 0 || w.browsers(other) != 1 {
		t.Fatalf("after a reset: ana %d, ben %d", w.browsers(u), w.browsers(other))
	}
}

// remember stores a browser with a sign-in time of the test's choice.
func (w *world) remember(b org.Browser) {
	w.t.Helper()
	ctx := context.Background()
	tx, err := w.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback()
	if err := tx.Port(org.PortInstance).(org.InstancePort).RememberBrowser(ctx, b); err != nil {
		w.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		w.t.Fatal(err)
	}
}
