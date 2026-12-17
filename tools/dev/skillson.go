package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// .agents/skills-on.txt lists the skills Nucleus loads. Claude Code has no
// project setting that loads only listed skills, so every installed skill
// not on the list is set to "off" in skillOverrides: skills in
// .agents/skills in the committed .claude/settings.json, skills in the
// user's ~/.claude/skills in the untracked .claude/settings.local.json, so
// personal skill names never reach the repo.
const (
	skillsOnFile      = ".agents/skills-on.txt"
	settingsFile      = ".claude/settings.json"
	settingsLocalFile = ".claude/settings.local.json"
)

// userSkillsDir is ~/.claude/skills, or "" when the home folder is unknown.
func userSkillsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "skills")
}

// readSkillsOn reads the keep list: one name per line, # starts a comment.
func readSkillsOn(root string) (map[string]bool, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(skillsOnFile)))
	if os.IsNotExist(err) {
		return nil, nil // no list: load everything, change nothing
	}
	if err != nil {
		return nil, err
	}
	on := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if name := strings.TrimSpace(line); name != "" {
			on[name] = true
		}
	}
	return on, nil
}

// installedSkills lists the skills in dir: each folder that holds a SKILL.md
// (a link to such a folder counts), by the skill's name.
func installedSkills(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		names = append(names, skillName(b, e.Name()))
	}
	slices.Sort(names)
	return names, nil
}

// skillName is the frontmatter "name:" of a SKILL.md, which is what
// skillOverrides matches; the folder name when there is none.
func skillName(skillMD []byte, folder string) string {
	lines := strings.Split(string(skillMD), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return folder
	}
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		if v, ok := strings.CutPrefix(l, "name:"); ok {
			if name := strings.Trim(strings.TrimSpace(v), `"'`); name != "" {
				return name
			}
		}
	}
	return folder
}

// syncSkillSettings writes the "off" entries. With check it only compares
// the committed file, because the local one differs per machine. userDir ""
// skips the local file.
func syncSkillSettings(root, userDir string, check bool, out io.Writer) error {
	on, err := readSkillsOn(root)
	if err != nil || on == nil {
		return err
	}
	agentSkills, err := installedSkills(filepath.Join(root, filepath.FromSlash(skillSource)))
	if err != nil {
		return err
	}
	type target struct {
		file   string
		skills []string
	}
	targets := []target{{settingsFile, agentSkills}}
	if userDir != "" && !check {
		userSkills, err := installedSkills(userDir)
		if err != nil {
			return err
		}
		targets = append(targets, target{settingsLocalFile, userSkills})
	}
	var drift []string
	for _, t := range targets {
		path := filepath.Join(root, filepath.FromSlash(t.file))
		old, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		want, off, err := withSkillsOff(old, t.skills, on)
		if err != nil {
			return fmt.Errorf("%s: %w", t.file, err)
		}
		if bytes.Equal(bytes.ReplaceAll(old, []byte("\r\n"), []byte("\n")), want) {
			continue
		}
		if !check {
			fmt.Fprintf(out, "skills load: %s: %d off\n", t.file, off)
		}
		drift = append(drift, t.file)
		if !check {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				return err
			}
		}
	}
	if check && len(drift) > 0 {
		return fmt.Errorf("%s doesn't match %s; run dev sync-skills", strings.Join(drift, ", "), skillsOnFile)
	}
	return nil
}

// withSkillsOff returns the settings JSON with skillOverrides set to "off"
// for every installed skill not on the list. Other keys stay, and so do
// entries that aren't "off"; an "off" entry for a skill that is listed or no
// longer installed is dropped. It also returns how many skills are off.
func withSkillsOff(old []byte, installed []string, on map[string]bool) ([]byte, int, error) {
	settings := map[string]any{}
	if len(bytes.TrimSpace(old)) > 0 {
		if err := json.Unmarshal(old, &settings); err != nil {
			return nil, 0, err
		}
	}
	overrides, _ := settings["skillOverrides"].(map[string]any)
	next := map[string]any{}
	for name, state := range overrides {
		if state != "off" {
			next[name] = state
		}
	}
	off := 0
	for _, name := range installed {
		if !on[name] {
			next[name] = "off"
			off++
		}
	}
	if len(next) > 0 {
		settings["skillOverrides"] = next
	} else {
		delete(settings, "skillOverrides")
	}
	b, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, 0, err
	}
	return append(b, '\n'), off, nil
}
