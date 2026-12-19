package http

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestRetiredPointerFocusRoutes(t *testing.T) {
	c := newServer(t, rootPassword).client()
	c.signIn(rootPassword)
	if rec := c.do("GET", "/api/v1/settings/pointer-focus", nil, nil); rec.Code != 404 {
		t.Fatalf("retired route: %d", rec.Code)
	}
	if rec := c.cmd("settings.SetPointerFocus", map[string]any{"enabled": true}); rec.Code != 404 {
		t.Fatalf("retired command: %d", rec.Code)
	}
}

func TestSeedTimeZone(t *testing.T) {
	s := newServer(t, rootPassword)
	c := s.client()
	c.signIn(rootPassword)
	if rec := c.cmd(settings.CmdSeedTimeZone, map[string]any{"timeZone": "Not/AZone"}); rec.Code != 400 {
		t.Fatalf("invalid: %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmd(settings.CmdSeedTimeZone, map[string]any{"timeZone": "Asia/Kolkata"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Asia/Kolkata") {
		t.Fatalf("first seed: %d %s", rec.Code, rec.Body)
	}
	if rec := c.cmd(settings.CmdSeedTimeZone, map[string]any{"timeZone": "America/New_York"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Asia/Kolkata") {
		t.Fatalf("second seed: %d %s", rec.Code, rec.Body)
	}
}
