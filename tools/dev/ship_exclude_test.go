package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const excludeMessage = "AIO-9: ship only the batch\n\nCodex:test"

func TestShipExclude(t *testing.T) {
	for _, mode := range []string{"success", "gate", "push", "conflict", "overlap"} {
		t.Run(mode, func(t *testing.T) {
			repo, origin, other := shipRepo(t)
			exclude, upstream, stash := seedExclusions(t, repo, other, mode)
			before := excludedState(t, repo, exclude)
			writeFile(t, filepath.Join(repo, "a.txt"), "batch")
			check := func() error {
				if status := git(t, repo, "status", "--porcelain"); status != "" {
					t.Errorf("dirty during check: %s", status)
				}
				if mode == "gate" {
					return errors.New("gate failed")
				}
				return nil
			}
			var out strings.Builder
			err := ship(repo, shipOptions{message: excludeMessage, exclude: exclude}, check, &out)
			if (err == nil) != (mode == "success") {
				t.Fatalf("ship: %v\n%s", err, out.String())
			}
			if mode == "overlap" || mode == "conflict" {
				if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), upstream) {
					t.Errorf("expected stop naming %s, got %v", upstream, err)
				}
			}
			if mode != "overlap" && (!strings.Contains(out.String(), "committing these files:\na.txt\n") || strings.Contains(out.String(), "partial.txt")) {
				t.Errorf("commit list:\n%s", out.String())
			}
			if got := excludedState(t, repo, exclude); got != before {
				t.Errorf("excluded edits changed:\n%s\nwant:\n%s", got, before)
			}
			if got := git(t, repo, "rev-parse", "refs/stash"); got != stash {
				t.Errorf("stash = %s, want %s", got, stash)
			}
			if got := git(t, origin, "log", "-1", "--format=%s"); strings.Contains(got, "ship only") != (mode == "success") {
				t.Errorf("origin has %s", got)
			}
		})
	}
}

func seedExclusions(t *testing.T, repo, other, mode string) ([]string, string, string) {
	t.Helper()
	seed := map[string]string{"partial.txt": "base", "staged.txt": "base", "deleted.txt": "base", "unstaged.txt": "base"}
	for name, body := range seed {
		writeFile(t, filepath.Join(repo, name), body)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-qm", "seed")
	git(t, repo, "push", "-q", "origin", "main")
	git(t, other, "pull", "-q", "--ff-only")
	upstream := "next.txt"
	if mode == "conflict" {
		upstream = "a.txt"
	}
	if mode == "overlap" {
		upstream = "partial.txt"
	}
	commit(t, other, upstream, "upstream", "upstream")
	git(t, other, "push", "-q", "origin", "main")
	if mode == "push" {
		git(t, repo, "remote", "set-url", "--push", "origin", filepath.Join(t.TempDir(), "missing"))
	}
	writeFile(t, filepath.Join(repo, "partial.txt"), "before")
	git(t, repo, "stash", "push", "-q")
	stash := git(t, repo, "rev-parse", "refs/stash")
	for _, name := range []string{"partial.txt", "staged.txt", "added.txt"} {
		writeFile(t, filepath.Join(repo, name), "staged")
		git(t, repo, "add", "--", name)
	}
	git(t, repo, "rm", "-q", "deleted.txt")
	for _, name := range []string{"partial.txt", "unstaged.txt", "sub/new [1].txt"} {
		writeFile(t, filepath.Join(repo, name), "local")
	}
	exclude := []string{"partial.txt", "staged.txt", "deleted.txt", "unstaged.txt", "added.txt", "sub/new [1].txt"}
	writeFile(t, filepath.Join(repo, "intent.txt"), "pending")
	git(t, repo, "add", "-N", "intent.txt")
	return append(exclude, "intent.txt"), upstream, stash
}

func excludedState(t *testing.T, repo string, names []string) string {
	t.Helper()
	var state strings.Builder
	for _, args := range [][]string{{"status", "--porcelain", "--no-renames", "--"}, {"diff", "--cached", "--binary", "--"}, {"diff", "--binary", "--"}} {
		state.WriteString(git(t, repo, append(args, names...)...))
	}
	raw, err := os.ReadFile(filepath.Join(repo, "sub/new [1].txt"))
	if err != nil {
		t.Fatal(err)
	}
	state.Write(raw)
	return state.String()
}

func TestShipExcludeInvalid(t *testing.T) {
	if err := cmdShip([]string{"--exclude", "a.txt"}, io.Discard); err == nil || !strings.Contains(err.Error(), "needs -m") {
		t.Fatalf("exclude without message: %v", err)
	}
	repo, _, _ := shipRepo(t)
	writeFile(t, filepath.Join(repo, "folder", "a.txt"), "pending")
	for _, path := range []string{"../outside", "folder", "folder/*.txt", "a.txt"} {
		_, err := newShipExclusions(repo, []string{path}, "origin/main")
		if !errors.Is(err, errStopped) {
			t.Errorf("exclude %q: %v", path, err)
		}
	}
}

// If an editor saves another copy during the check, retain both edits.
func TestShipExcludeRecovery(t *testing.T) {
	repo, origin, _ := shipRepo(t)
	writeFile(t, filepath.Join(repo, "a.txt"), "owner")
	git(t, repo, "add", "a.txt")
	writeFile(t, filepath.Join(repo, "a.txt"), "later")
	writeFile(t, filepath.Join(repo, "batch.txt"), "batch")
	before := git(t, origin, "rev-parse", "main")
	check := func() error {
		writeFile(t, filepath.Join(repo, "a.txt"), "concurrent")
		return nil
	}
	err := ship(repo, shipOptions{message: excludeMessage, exclude: []string{"a.txt"}}, check, io.Discard)
	if !errors.Is(err, errStopped) || git(t, origin, "rev-parse", "main") != before {
		t.Fatalf("ship should stop before pushing: %v", err)
	}
	matches, globErr := filepath.Glob(filepath.Join(repo, ".git", "dev-ship-*"))
	if globErr != nil || len(matches) != 1 || !strings.Contains(err.Error(), filepath.Base(matches[0])) {
		t.Fatalf("recovery directory: %v %v, %v", matches, globErr, err)
	}
	for path, want := range map[string]string{filepath.Join(repo, "a.txt"): "concurrent", filepath.Join(matches[0], "files", "a.txt"): "later"} {
		if raw, readErr := os.ReadFile(path); readErr != nil || string(raw) != want {
			t.Errorf("%s: %s %v", path, raw, readErr)
		}
	}
	var saved struct{ Index string }
	if ok, err := readJSON(filepath.Join(matches[0], "saved.json"), &saved); err != nil || !ok || git(t, repo, "show", saved.Index+":a.txt") != "owner" {
		t.Errorf("saved staging: %v %v", saved, err)
	}
}
