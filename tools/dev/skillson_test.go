package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, name string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, name, "SKILL.md"), "---\nname: "+name+"\n---\n")
}

func TestSyncSkillSettings(t *testing.T) {
	root, user := t.TempDir(), t.TempDir()
	skills := filepath.Join(root, ".agents/skills")
	writeSkill(t, skills, "nucleus-fix")
	writeSkill(t, skills, "bmad-build")
	writeSkill(t, skills, "bmad-brainstorming") // new, unlisted
	writeSkill(t, user, "my-private-skill")
	writeSkill(t, user, "graphify")
	writeFile(t, filepath.Join(user, "fedramp-review", "SKILL.md"), "---\nname: compliance-fedramp-review\n---\n") // folder differs from name
	writeFile(t, filepath.Join(root, skillsOnFile), "# comment\nnucleus-fix\nbmad-build # inline\ngraphify\n")
	writeFile(t, filepath.Join(root, settingsFile), `{"model":"opus","skillOverrides":{"bmad-build":"off","gone-skill":"off","kept":"on"}}`)

	var out bytes.Buffer
	if err := syncSkillSettings(root, user, true, &out); err == nil {
		t.Fatal("check: want drift")
	}
	if _, err := os.Stat(filepath.Join(root, settingsLocalFile)); !os.IsNotExist(err) {
		t.Error("check wrote the local file")
	}
	if err := syncSkillSettings(root, user, false, &out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, settingsFile))
	want := "{\n  \"model\": \"opus\",\n  \"skillOverrides\": {\n    \"bmad-brainstorming\": \"off\",\n    \"kept\": \"on\"\n  }\n}\n"
	if string(got) != want {
		t.Errorf("settings.json:\n%s", got)
	}
	local, _ := os.ReadFile(filepath.Join(root, settingsLocalFile))
	if !strings.Contains(string(local), `"my-private-skill": "off"`) || strings.Contains(string(local), "graphify") {
		t.Errorf("settings.local.json:\n%s", local)
	}
	if !strings.Contains(string(local), `"compliance-fedramp-review": "off"`) {
		t.Errorf("skill not keyed by its frontmatter name:\n%s", local)
	}
	if strings.Contains(string(got), "my-private-skill") {
		t.Error("a personal skill reached the committed file")
	}
	if err := syncSkillSettings(root, user, true, &out); err != nil {
		t.Errorf("check after sync: %v", err)
	}
	// A skill installed later is drift.
	writeSkill(t, skills, "bmad-eval")
	if err := syncSkillSettings(root, user, true, &out); err == nil {
		t.Error("check: new skill not caught")
	}
}

func TestSyncSkillSettingsNoList(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, filepath.Join(root, ".agents/skills"), "bmad-eval")
	if err := syncSkillSettings(root, "", false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, settingsFile)); !os.IsNotExist(err) {
		t.Error("wrote settings without a list")
	}
}
