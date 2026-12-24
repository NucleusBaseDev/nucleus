package http

import (
	"context"
	"encoding/json"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// recorder is a Dispatcher that keeps what reaches it and answers with err.
type recorder struct {
	got []pipeline.Envelope
	err error
}

func (d *recorder) Dispatch(_ context.Context, env pipeline.Envelope) (json.RawMessage, error) {
	d.got = append(d.got, env)
	return nil, d.err
}

// recordedServer has root signed in over a real store, then hands every
// command to a recorder.
func recordedServer(t *testing.T) (*client, *recorder) {
	t.Helper()
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	d := &recorder{err: pipeline.Errorf(pipeline.CodeLocked, "recorded")}
	s.h = New(Config{Static: testStatic, Dispatcher: d, Org: org.NewReader(sqlite.NewOrgStore(s.m))})
	return c, d
}

// takenFields are the payload fields the adapter keeps from the pipeline, and
// ownedFields those it sets itself. A command in neither passes unchanged.
var (
	takenFields = map[string][]string{
		org.CmdSignIn:         {"password"},
		org.CmdSetupRoot:      {"password"},
		org.CmdCreateUser:     {"password"},
		org.CmdResetPassword:  {"password"},
		org.CmdChangePassword: {"password", "currentPassword"},
	}
	ownedFields = map[string][]string{
		org.CmdSignIn:            {"sessionHash", "browserHash"},
		org.CmdSetupRoot:         {"sessionHash", "browserHash"},
		org.CmdSignOut:           {"sessionHash"},
		org.CmdChangePassword:    {"sessionHash", "browserHash"},
		org.CmdCreateAccessToken: {"tokenHash", "prefixHint"},
	}
)

// Each registered command reaches the pipeline once with its own name, the
// caller's ids and actor, and only the payload fields it may carry. Those the
// server dispatches itself aren't there for a client.
func TestEveryCommandReachesThePipelineAsItself(t *testing.T) {
	c, d := recordedServer(t)
	var public, internal []string
	for _, reg := range pipeline.Commands() {
		d.got = nil
		commandID, tabID := newID(), newID()
		sent := map[string]string{"username": "root", "password": rootPassword, "currentPassword": rootPassword}
		body := map[string]any{"commandId": commandID, "payload": sent}
		rec := c.do("POST", "/api/v1/cmd/"+reg.Name, body, map[string]string{csrfHeader: c.csrf, "X-Tab-Id": tabID})
		if org.Internal(reg.Name) {
			internal = append(internal, reg.Name)
			if e := errOf(t, rec); rec.Code != 404 || e.Message != "no command "+reg.Name || len(d.got) != 0 {
				t.Errorf("%s = %d %s, dispatched %d", reg.Name, rec.Code, rec.Body, len(d.got))
			}
			continue
		}
		if rec.Code != 423 || len(d.got) != 1 {
			t.Errorf("%s = %d %s, dispatched %d", reg.Name, rec.Code, rec.Body, len(d.got))
			continue
		}
		env, actor := d.got[0], org.RootUserID
		if reg.Public() {
			public, actor = append(public, reg.Name), ""
		}
		if env.Name != reg.Name || env.CommandID != commandID || env.TabID != tabID || env.Actor.UserID != actor || env.Actor.Root != (actor != "") {
			t.Errorf("%s: envelope = %+v", reg.Name, env)
		}
		want := map[string]bool{"username": true, "password": true, "currentPassword": true}
		for _, f := range takenFields[reg.Name] {
			delete(want, f)
		}
		for _, f := range ownedFields[reg.Name] {
			want[f] = true
		}
		var got map[string]string
		if err := json.Unmarshal(env.Payload, &got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))) {
			t.Errorf("%s: payload fields = %v, want %v", reg.Name, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	}
	if want := []string{org.CmdSetupRoot, org.CmdSignIn}; !slices.Equal(public, want) {
		t.Errorf("commands without a session = %v, want %v", public, want)
	}
	if want := []string{org.CmdInitRootPassword, org.CmdRecordLocalUnlock, org.CmdRecordRootAccess, org.CmdRecordSignInLimited}; !slices.Equal(internal, want) {
		t.Errorf("internal commands = %v, want %v", internal, want)
	}
}

// Every command but the public ones is refused without a session, then without
// its CSRF token; a public one is refused from another origin. The body is
// read after that, and nothing is dispatched.
func TestEveryCommandChecksTheCallerFirst(t *testing.T) {
	c, d := recordedServer(t)
	post := func(who *client, name string, hdr map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		body := &unread{}
		rec := who.send("POST", "/api/v1/cmd/"+name, body, hdr)
		if body.read {
			t.Errorf("%s: the body was read before %d %s", name, rec.Code, rec.Body)
		}
		return rec
	}
	foreign := map[string]string{csrfHeader: c.csrf, "Origin": "https://evil.example"}
	for _, reg := range append(pipeline.Commands(), pipeline.Registered{Name: "kb.Nope"}, pipeline.Registered{Name: "KB.CREATEPAGE"}) {
		_, known := pipeline.Lookup(reg.Name)
		switch {
		case !known || org.Internal(reg.Name):
			for _, who := range []*client{c, c.s.client()} {
				if rec := post(who, reg.Name, foreign); rec.Code != 404 || errOf(t, rec).Message != "no command "+reg.Name {
					t.Errorf("%s = %d %s", reg.Name, rec.Code, rec.Body)
				}
			}
		case reg.Public():
			for _, origin := range []string{"https://evil.example", "null", "http://example.com.evil.example", "http://example.com:81"} {
				if rec := post(c, reg.Name, map[string]string{"Origin": origin}); rec.Code != 403 || errOf(t, rec).Message != "cross-origin request" {
					t.Errorf("%s from %s = %d %s", reg.Name, origin, rec.Code, rec.Body)
				}
			}
		default:
			if rec := post(c.s.client(), reg.Name, foreign); rec.Code != 401 || errOf(t, rec).Code != "unauthenticated" {
				t.Errorf("%s signed out = %d %s", reg.Name, rec.Code, rec.Body)
			}
			if rec := post(c, reg.Name, nil); rec.Code != 403 || errOf(t, rec).Message != "missing or wrong CSRF token" {
				t.Errorf("%s without the token = %d %s", reg.Name, rec.Code, rec.Body)
			}
		}
	}
	if len(d.got) != 0 {
		t.Errorf("dispatched %+v", d.got)
	}
}

// A malformed body is refused by the first thing wrong with it, before
// anything is dispatched: root's entry into the organization included.
func TestCommandBodyChecksInOrder(t *testing.T) {
	c, d := recordedServer(t)
	const badBody, badPayload = "body must be {commandId, payload}", "payload must be a JSON object"
	orgID := newID()
	for _, tc := range []struct{ name, body, code, message string }{
		{kb.CmdCreatePage, ``, "validation", badBody},
		{kb.CmdCreatePage, `[]`, "validation", badBody},
		{kb.CmdCreatePage, `{"commandId":"x","payload":{},"actor":"root"}`, "validation", badBody},
		{kb.CmdCreatePage, `{"commandId":"x","payload":[]}`, "validation", badPayload},
		{kb.CmdCreatePage, `{"commandId":"x","payload":"` + strings.Repeat("a", maxBody) + `"}`, "too_large", "body over 4194304 bytes"},
		{org.CmdSignIn, `{"payload":{"password":7}}`, "validation", "password must be a string"},
		{org.CmdSignIn, `{"payload":{"password":"x"}}`, "validation", "username must be a string"},
		{org.CmdCreateUser, `{"payload":{"password":7,"orgId":"` + orgID + `"}}`, "validation", "password must be a string"},
		{org.CmdChangePassword, `{"payload":{"password":7,"currentPassword":7}}`, "validation", "password must be a string"},
		{org.CmdChangePassword, `{"payload":{"currentPassword":7}}`, "validation", "currentPassword must be a string"},
		{org.CmdChangePassword, `{"payload":{"password":"x","currentPassword":"wrong"}}`, "validation", "the current password is wrong"},
		{org.CmdChangePassword, `{"payload":{"password":"x","currentPassword":"` + rootPassword + `"}}`, "validation", "password must be 12 to 1024 characters"},
		{org.CmdCreateUser, `{"payload":{"password":"x"}}`, "validation", "password must be 12 to 1024 characters"},
		{org.CmdSetupRoot, `{"payload":{}}`, "validation", "password must be 12 to 1024 characters"},
	} {
		rec := c.send("POST", "/api/v1/cmd/"+tc.name, strings.NewReader(tc.body), map[string]string{csrfHeader: c.csrf})
		if e := errOf(t, rec); e.Code != tc.code || e.Message != tc.message || len(d.got) != 0 {
			t.Errorf("%s %.80s = %d %s, dispatched %d", tc.name, tc.body, rec.Code, rec.Body, len(d.got))
		}
	}
	// Bytes after the object aren't looked at, and a payload may be missing.
	for _, body := range []string{`{} x`, `{"payload":null}`, `{"payload": null , "commandId":"x"}`} {
		d.got = nil
		rec := c.send("POST", "/api/v1/cmd/"+kb.CmdCreatePage, strings.NewReader(body), map[string]string{csrfHeader: c.csrf})
		if rec.Code != 423 || len(d.got) != 1 || string(d.got[0].Payload) != `{}` {
			t.Errorf("%s = %d %s, dispatched %+v", body, rec.Code, rec.Body, d.got)
		}
	}
	// Root's entry comes first, and the command doesn't run when it fails.
	d.got = nil
	rec := c.send("POST", "/api/v1/cmd/"+kb.CmdCreatePage, strings.NewReader(`{"payload":{"orgId":"`+orgID+`"}}`), map[string]string{csrfHeader: c.csrf})
	if rec.Code != 423 || len(d.got) != 1 || d.got[0].Name != org.CmdRecordRootAccess {
		t.Errorf("root's entry = %d %s, dispatched %+v", rec.Code, rec.Body, d.got)
	}
}
