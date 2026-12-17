package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dev update (AIO-29) rebases the branch on origin/main without pushing; a
// conflict is aborted, leaving the checkout as it was, and names the files.
func TestUpdate(t *testing.T) {
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	repo := gitRepo(t)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")
	git(t, repo, "switch", "-q", "-c", "BEN-1-work")
	commit(t, repo, "b.txt", "mine\n", "BEN-1: mine")
	git(t, repo, "push", "-q", "origin", "BEN-1-work")
	pushed := git(t, repo, "rev-parse", "HEAD")

	var out bytes.Buffer
	if err := update(repo, &out); err != nil || !strings.Contains(out.String(), "up to date: BEN-1-work") {
		t.Fatalf("up to date: %v\n%s", err, out.String())
	}

	other := filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	commit(t, other, "c.txt", "fix\n", "FEN-2: upstream fix")
	git(t, other, "push", "-q", "origin", "main")

	// A dirty tree is refused with nothing changed.
	writeFile(t, filepath.Join(repo, "b.txt"), "edited\n")
	if err := update(repo, &out); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("dirty tree: %v", err)
	}
	git(t, repo, "checkout", "-q", "--", "b.txt")

	// Behind: rebased on origin/main, the branch keeps its commit, nothing pushed.
	out.Reset()
	if err := update(repo, &out); err != nil {
		t.Fatalf("update: %v\n%s", err, out.String())
	}
	if got := git(t, repo, "log", "--format=%s", "-3"); got != "BEN-1: mine\nFEN-2: upstream fix\ninit" {
		t.Errorf("log after update:\n%s", got)
	}
	if !strings.Contains(out.String(), "updated: BEN-1-work") || !strings.Contains(out.String(), "nothing pushed") {
		t.Errorf("output:\n%s", out.String())
	}
	if remote := git(t, "", "--git-dir", origin, "rev-parse", "BEN-1-work"); remote != pushed {
		t.Error("update pushed the branch")
	}
	if remote := git(t, "", "--git-dir", origin, "rev-parse", "main"); remote != git(t, other, "rev-parse", "HEAD") {
		t.Error("update changed origin/main")
	}

	// A conflict: aborted, the checkout as it was, the files listed, exit 3.
	commit(t, other, "b.txt", "theirs\n", "FEN-3: theirs")
	git(t, other, "push", "-q", "origin", "main")
	before := git(t, repo, "rev-parse", "HEAD")
	err := update(repo, &out)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "b.txt") || !strings.Contains(err.Error(), "nothing was changed") ||
		!strings.Contains(err.Error(), "resolve with the owner") {
		t.Fatalf("conflict: %v", err)
	}
	if code := exitCode("update", err, io.Discard); code != 3 {
		t.Errorf("conflict exit code = %d, want 3", code)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before {
		t.Errorf("conflict moved HEAD: %s → %s", before, after)
	}
	if st := git(t, repo, "status", "--porcelain"); st != "" {
		t.Errorf("conflict left the tree dirty: %q", st)
	}
	if rebaseInProgress(repo, func(a ...string) (string, error) { return output(repo, "git", a...) }) {
		t.Error("conflict left a rebase in progress")
	}
	if branch := git(t, repo, "rev-parse", "--abbrev-ref", "HEAD"); branch != "BEN-1-work" {
		t.Errorf("on %s after the conflict", branch)
	}
}

// An untracked file in the way stops the rebase before it starts: exit 3,
// nothing changed, and no rebase --abort error.
func TestUpdateUntrackedInTheWay(t *testing.T) {
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	repo := gitRepo(t)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")
	other := filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	commit(t, other, "new.txt", "theirs\n", "FEN-4: new file")
	git(t, other, "push", "-q", "origin", "main")

	writeFile(t, filepath.Join(repo, "new.txt"), "my untracked notes\n")
	before := git(t, repo, "rev-parse", "HEAD")
	err := update(repo, io.Discard)
	if !errors.Is(err, errStopped) || strings.Contains(err.Error(), "resolve with the owner") {
		t.Fatalf("untracked in the way: %v", err)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before {
		t.Errorf("HEAD moved: %s → %s", before, after)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "new.txt")); string(b) != "my untracked notes\n" {
		t.Errorf("untracked file changed: %q", b)
	}
}
