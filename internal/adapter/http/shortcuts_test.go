package http

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// BEN-52: the single-key shortcut switch is personal, on by default, and
// needs a signed-in session.
func TestSingleKeyShortcutRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	const path = "/api/v1/settings/single-key-shortcuts"
	if rec := c.do("GET", path, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	c.signIn(rootPassword)
	if rec := c.do("GET", path, nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"enabled":true}` {
		t.Fatalf("default: %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmdWith(settings.CmdSetSingleKeyShortcuts, map[string]any{"enabled": false}, nil); rec.Code != 403 {
		t.Fatalf("csrf: %d", rec.Code)
	}
	if rec := c.cmd(settings.CmdSetSingleKeyShortcuts, map[string]any{"enabled": false}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("write: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", path+"?userId=other", nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"enabled":false}` {
		t.Fatalf("own: %d %s", rec.Code, rec.Body)
	}
	// The pointer focus preference is a separate key.
	if rec := c.do("GET", "/api/v1/settings/pointer-focus", nil, nil); strings.TrimSpace(rec.Body.String()) != `{"enabled":false}` {
		t.Fatalf("pointer focus: %s", rec.Body)
	}
}
