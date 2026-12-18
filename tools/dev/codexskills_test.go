package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexSkillSync(t *testing.T) {
	root, user := t.TempDir(), t.TempDir()
	writeSkill(t, filepath.Join(root, skillSource), "allowed")
	writeSkill(t, filepath.Join(root, skillSource, "nested"), "unused")
	writeSkill(t, filepath.Join(user, ".system"), "private")
	writeFile(t, filepath.Join(root, skillsOnFile), "allowed\n")
	path := filepath.Join(root, codexLocal)
	local := "[mcp_servers.example]\r\ncommand = 'example'\r\n[[skills.config]]\r\nname = 'manual'\r\nenabled = true\r\n"
	writeFile(t, path, local)
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	sync := func(check bool) error { return syncCodexSkills(root, user, check, io.Discard) }
	if sync(true) == nil || read(path) != local {
		t.Fatal("check must report the missing template without writing")
	}
	if err := sync(false); err != nil {
		t.Fatal(err)
	}
	template := read(filepath.Join(root, codexTemplate))
	if !strings.Contains(template, "name = \"unused\"\nenabled = false") || strings.Contains(template, "allowed") || strings.Contains(template, "private") {
		t.Fatalf("unexpected portable template: %s", template)
	}
	first := read(path)
	if !strings.HasPrefix(first, local) || !strings.Contains(first, "path = ") || !strings.Contains(first, "private") || !strings.Contains(first, "unused") {
		t.Fatal("local settings or generated rules missing")
	}
	if err := sync(false); err != nil || read(path) != first {
		t.Fatalf("sync is not idempotent: %v", err)
	}
	writeFile(t, path, first+"# manual edit\n")
	if err := sync(true); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, skillsOnFile), "allowed\nunused\nprivate\n")
	if sync(true) == nil {
		t.Fatal("missed allowlist drift")
	}
	if err := sync(false); err != nil {
		t.Fatal(err)
	}
	if read(path) != local+"# manual edit\n" {
		t.Fatal("stale generated rules or lost manual edit")
	}
}

func TestCodexMalformedMarkers(t *testing.T) {
	for _, old := range []string{codexBegin + "\n", codexEnd, codexBegin + "\n" + codexBegin + "\n" + codexEnd} {
		if _, err := mergeCodexRules(old, ""); err == nil {
			t.Fatal("accepted ambiguous markers")
		}
	}
}

func TestCodexInlineRulesKeepOriginalConfig(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, filepath.Join(root, skillSource), "unused")
	writeFile(t, filepath.Join(root, skillsOnFile), "")
	path := filepath.Join(root, codexLocal)
	for _, old := range []string{
		"[skills]\nconfig = [{name = 'manual', enabled = true}]\n",
		"skills = { config = [{name = 'manual', enabled = true}] }\n",
	} {
		writeFile(t, path, old)
		if err := syncCodexSkills(root, "", false, io.Discard); err == nil {
			t.Fatal("accepted conflicting inline skill rules")
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != old {
			t.Fatal("original config was changed")
		}
	}
}
