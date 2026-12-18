package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The shared Nucleus skills live in .agents/skills (Codex reads them there);
// Claude Code reads .claude/skills, so the tool keeps a copy in step.
const (
	skillSource = ".agents/skills"
	skillPrefix = "nucleus-"
)

var skillTargets = []string{".claude/skills"}

func cmdSyncSkills(args []string, out io.Writer) error {
	fs := newFlags("sync-skills", "sync-skills [--check]", out)
	check := fs.Bool("check", false, "change nothing; fail when a copy differs from .agents/skills")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return syncSkills(root, *check, out)
}

// syncSkills keeps the agents' copies in step with .agents: the skills,
// then the subagent roles (agents.go), then which skills load.
func syncSkills(root string, check bool, out io.Writer) error {
	return errors.Join(
		syncSkillCopies(root, check, out),
		syncAgents(root, check, out),
		syncSkillSettings(root, userSkillsDir(), check, out),
		syncCodexSkills(root, codexSkillsDir(), check, out),
	)
}

// syncSkillCopies makes every target's nucleus-* folders equal to the
// source's: same files, same bytes, nothing extra. Other skills are left alone.
func syncSkillCopies(root string, check bool, out io.Writer) error {
	src := filepath.Join(root, filepath.FromSlash(skillSource))
	want, err := skillFiles(src)
	if err != nil {
		return err
	}
	var drift []string
	for _, target := range skillTargets {
		dst := filepath.Join(root, filepath.FromSlash(target))
		have, err := skillFiles(dst)
		if err != nil {
			return err
		}
		for _, rel := range sortedKeys(want) {
			if b, ok := have[rel]; ok && bytes.Equal(b, want[rel]) {
				continue
			}
			drift = append(drift, target+"/"+rel)
			if !check {
				p := filepath.Join(dst, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(p, want[rel], 0o644); err != nil {
					return err
				}
			}
		}
		for _, rel := range sortedKeys(have) {
			if _, ok := want[rel]; ok {
				continue
			}
			drift = append(drift, target+"/"+rel+" (not in "+skillSource+")")
			if !check {
				if err := os.Remove(filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
					return err
				}
			}
		}
		if !check {
			if err := removeEmptySkillDirs(dst); err != nil {
				return err
			}
		}
	}
	switch {
	case len(drift) == 0:
		fmt.Fprintf(out, "skills: in step (%d files)\n", len(want))
		return nil
	case check:
		for _, d := range drift {
			fmt.Fprintln(out, "differs: "+d)
		}
		return fmt.Errorf("%d skill file(s) out of step; run dev sync-skills", len(drift))
	default:
		fmt.Fprintf(out, "skills: updated %d file(s)\n", len(drift))
		return nil
	}
}

// skillFiles reads every file under dir/nucleus-*/, keyed by slash path
// relative to dir. A missing dir has no files.
func skillFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), skillPrefix) {
			continue
		}
		err := filepath.WalkDir(filepath.Join(dir, e.Name()), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			// Line endings are compared as LF, so a Windows checkout is in step.
			files[filepath.ToSlash(rel)] = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

// removeEmptySkillDirs deletes folders under dir/nucleus-* left empty,
// deepest first.
func removeEmptySkillDirs(dir string) error {
	var dirs []string
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), skillPrefix) {
			continue
		}
		_ = filepath.WalkDir(filepath.Join(dir, e.Name()), func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				dirs = append(dirs, p)
			}
			return nil
		})
	}
	slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
	for _, d := range dirs {
		if left, err := os.ReadDir(d); err == nil && len(left) == 0 {
			if err := os.Remove(d); err != nil {
				return err
			}
		}
	}
	return nil
}

func sortedKeys(m map[string][]byte) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
