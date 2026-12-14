package http

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestAppearance(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	const path = "/api/v1/settings/appearance"
	const cmd = settings.CmdSetAppearance
	if rec := c.do("GET", path, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	if rec := c.cmd(cmd, map[string]any{"safeMode": true}); rec.Code != 401 {
		t.Fatalf("anonymous write: %d", rec.Code)
	}
	c.signIn(rootPassword)
	read := func(u *client, want string) {
		t.Helper()
		if rec := u.do("GET", path+"?userId=other", nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
			t.Fatalf("read: %d %s, want %s", rec.Code, rec.Body, want)
		}
	}
	save := func(payload map[string]any) {
		t.Helper()
		if rec := c.cmd(cmd, payload); rec.Code != 200 {
			t.Fatalf("write: %d %s", rec.Code, rec.Body)
		}
	}
	const defaults = `{"appearance":"system","safeMode":false}`
	read(c, defaults)
	if rec := c.cmdWith(cmd, map[string]any{"safeMode": true}, nil); rec.Code != 403 {
		t.Fatalf("csrf: %d", rec.Code)
	}
	save(map[string]any{"appearance": "light", "safeMode": true})
	save(map[string]any{"appearance": "dark"})
	for _, bad := range []map[string]any{{}, {"appearance": "other", "safeMode": false}, {"safeMode": "false"}} {
		if rec := c.cmd(cmd, bad); rec.Code < 400 || rec.Code >= 500 {
			t.Fatalf("invalid: %d %s", rec.Code, rec.Body)
		}
	}
	another := s.client()
	another.signIn(rootPassword)
	read(another, `{"appearance":"dark","safeMode":true}`)
	other, _ := newUserClient(t, s, c, "another", rootPassword, "192.0.2.23")
	read(other, defaults)
	save(map[string]any{"safeMode": false})
	read(c, `{"appearance":"dark","safeMode":false}`)
	save(map[string]any{"appearance": "system"})
	read(c, defaults)
}
