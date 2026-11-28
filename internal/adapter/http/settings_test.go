package http

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestPointerFocusRoutes(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	if rec := c.do("GET", "/api/v1/settings/pointer-focus", nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	c.signIn(rootPassword)
	if rec := c.do("GET", "/api/v1/settings/pointer-focus", nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"enabled":false}` {
		t.Fatalf("default: %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmdWith(settings.CmdSetPointerFocus, map[string]any{"enabled": true}, nil); rec.Code != 403 {
		t.Fatalf("csrf: %d", rec.Code)
	}
	if rec := c.cmd(settings.CmdSetPointerFocus, map[string]any{"enabled": true}); rec.Code != 200 {
		t.Fatalf("write: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("GET", "/api/v1/settings/pointer-focus?userId=other", nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"enabled":true}` {
		t.Fatalf("own: %d %s", rec.Code, rec.Body)
	}
}
