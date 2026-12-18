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

// worktreeRepo is a checkout of a bare origin with one commit on main, and
// a second clone that plays the other side (GitHub's merges, other agents).
func worktreeRepo(t *testing.T) (repo, origin, other string) {
	t.Helper()
	origin = filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	repo = gitRepo(t)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")
	other = filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	return repo, origin, other
}

// fakePRs answers gh pr list --head <branch> from states: branch -> JSON.
func fakePRs(t *testing.T, states map[string]string) {
	t.Helper()
	old := gh
	gh = func(_ string, args ...string) (string, error) {
		if len(args) > 3 && args[0] == "pr" && args[1] == "list" && args[2] == "--head" {
			if s, ok := states[args[3]]; ok {
				return s, nil
			}
			return "[]", nil
		}
		return "", errors.New("unexpected gh " + strings.Join(args, " "))
	}
	t.Cleanup(func() { gh = old })
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func hasRef(t *testing.T, dir, ref string) bool {
	t.Helper()
	_, err := output(dir, "git", "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

// AIO-28: new makes ../nucleus-<branch> on a new branch from origin/main and
// refuses an existing branch or folder; list shows each worktree's state and
// counts a rebase-merged pull request as merged; done removes a merged
// worktree with its branches and refuses, changing nothing, otherwise.
func TestWorktree(t *testing.T) {
	repo, origin, other := worktreeRepo(t)
	states := map[string]string{}
	fakePRs(t, states)

	// Something lands on origin/main that the local main lacks: the new
	// branch must start from origin/main, not from local main.
	commit(t, other, "o.txt", "other\n", "BEN-1: other")
	git(t, other, "push", "-q", "origin", "main")

	var out bytes.Buffer
	wt, err := newWorktree(repo, "BEN-99-thing", "", &out)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(filepath.Dir(repo), "nucleus-ben-99-thing")
	if !samePath(wt, want) || !exists(filepath.Join(wt, "o.txt")) {
		t.Fatalf("worktree at %s (want %s), o.txt there: %v", wt, want, exists(filepath.Join(wt, "o.txt")))
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != git(t, repo, "rev-parse", "origin/main") {
		t.Errorf("branch starts at %s, not origin/main", got)
	}
	if !strings.Contains(out.String(), "worktree: "+wt) {
		t.Errorf("output = %q", out.String())
	}

	// Refusals: the branch exists, the folder exists, the branch is on origin.
	if _, err := newWorktree(repo, "BEN-99-thing", filepath.Join(t.TempDir(), "x"), io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "exists here") {
		t.Errorf("existing branch: %v", err)
	}
	if _, err := newWorktree(repo, "BEN-98-other", wt, io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "folder") {
		t.Errorf("existing folder: %v", err)
	}
	git(t, other, "push", "-q", "origin", "main:BEN-97-remote")
	if _, err := newWorktree(repo, "BEN-97-remote", "", io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "on origin") {
		t.Errorf("branch on origin: %v", err)
	}

	// Work on the branch, pushed, with an open pull request.
	commit(t, wt, "b.txt", "work\n", "BEN-99: thing")
	git(t, wt, "push", "-q", "-u", "origin", "BEN-99-thing")
	states["BEN-99-thing"] = `[{"number":12,"state":"OPEN"}]`

	out.Reset()
	if err := listWorktrees(repo, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "(main checkout)") ||
		!strings.Contains(lines[1], "BEN-99-thing  clean  ahead 1, behind 0  PR #12 open  not merged") {
		t.Fatalf("list:\n%s", out.String())
	}

	// done refuses an unmerged branch, a dirty tree, the main checkout and a
	// branch in another agent's claim; nothing changes.
	unchanged := func(what string) {
		t.Helper()
		if !exists(wt) || !hasRef(t, repo, "refs/heads/BEN-99-thing") || !hasRef(t, origin, "refs/heads/BEN-99-thing") {
			t.Fatalf("%s: something was removed", what)
		}
	}
	if err := worktreeDone(repo, "BEN-99-thing", "", nil, io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "not merged") {
		t.Errorf("unmerged: %v", err)
	}
	unchanged("unmerged")
	for _, b := range []string{"main", ""} {
		if err := worktreeDone(repo, b, "", nil, io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "main checkout") {
			t.Errorf("main checkout %q: %v", b, err)
		}
	}
	if err := worktreeDone(repo, "nope", "", nil, io.Discard); !errors.Is(err, errStopped) {
		t.Errorf("no such worktree: %v", err)
	}

	// GitHub rebase-merges the pull request: main gets an equal patch with a
	// new hash, after another commit, so the branch is not an ancestor.
	git(t, other, "pull", "-q", "--rebase", "origin", "main")
	commit(t, other, "c.txt", "more\n", "BEN-2: more")
	git(t, other, "fetch", "-q", "origin", "BEN-99-thing")
	git(t, other, "cherry-pick", "FETCH_HEAD")
	git(t, other, "push", "-q", "origin", "main")
	states["BEN-99-thing"] = `[{"number":12,"state":"MERGED","headRefOid":"` + strings.TrimSpace(git(t, repo, "rev-parse", "BEN-99-thing")) + `"}]`

	out.Reset()
	if err := listWorktrees(repo, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "BEN-99-thing  clean  ahead 1, behind 2  PR #12 merged  merged") {
		t.Errorf("list after rebase-merge:\n%s", out.String())
	}

	claims := []claim{{key: "BEN-99", by: "Codex on box, BEN-99-thing, 2026-12-18T00:00Z"}}
	if err := worktreeDone(repo, "BEN-99-thing", "Claude Code on host, main", claims, io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "another agent's claim") {
		t.Errorf("claimed: %v", err)
	}
	unchanged("claimed")
	mine := []claim{{key: "BEN-99", by: "Claude Code on host, BEN-99-thing, 2026-12-18T00:00Z"}}
	if _, ok := claimNaming(mine, "Claude Code on host, main", "BEN-99-thing"); ok {
		t.Error("own claim counted as another agent's")
	}

	writeFile(t, filepath.Join(wt, "scratch.txt"), "untracked")
	if err := worktreeDone(repo, "BEN-99-thing", "", nil, io.Discard); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("dirty: %v", err)
	}
	unchanged("dirty")
	if err := os.Remove(filepath.Join(wt, "scratch.txt")); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := worktreeDone(wt, "", "Claude Code on host, BEN-99-thing", mine, &out); err != nil {
		t.Fatal(err)
	}
	if exists(wt) || hasRef(t, repo, "refs/heads/BEN-99-thing") || hasRef(t, origin, "refs/heads/BEN-99-thing") {
		t.Errorf("not removed: folder %v", exists(wt))
	}
	if !strings.Contains(out.String(), "deleted branch BEN-99-thing on origin") {
		t.Errorf("done output = %q", out.String())
	}
}

// AIO-28: with no pull request, a branch whose every commit is on
// origin/main by patch id is merged; one that never left this machine and
// has no commits is removed too.
func TestWorktreeDoneByPatch(t *testing.T) {
	repo, _, other := worktreeRepo(t)
	fakePRs(t, map[string]string{})
	wt, err := newWorktree(repo, "AIO-5-patch", filepath.Join(t.TempDir(), "wt"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	commit(t, wt, "p.txt", "patch\n", "AIO-5: patch")
	head := git(t, wt, "rev-parse", "HEAD")
	commit(t, other, "q.txt", "q\n", "AIO-6: q")
	git(t, other, "fetch", "-q", wt, "AIO-5-patch")
	git(t, other, "cherry-pick", head)
	git(t, other, "push", "-q", "origin", "main")

	var out bytes.Buffer
	if err := listWorktrees(repo, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "no PR  merged (by patch)") {
		t.Errorf("list:\n%s", out.String())
	}
	if err := worktreeDone(repo, "AIO-5-patch", "", nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if exists(wt) || hasRef(t, repo, "refs/heads/AIO-5-patch") {
		t.Error("not removed")
	}
}

// AIO-28: dev ship on a branch without --pr names the two sanctioned paths.
func TestShipBranchRefusal(t *testing.T) {
	repo, _, _ := worktreeRepo(t)
	git(t, repo, "switch", "-q", "-c", "BEN-1-x")
	err := ship(repo, shipOptions{}, func() error { return nil }, io.Discard)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "--pr") || !strings.Contains(err.Error(), "main checkout") {
		t.Errorf("err = %v", err)
	}
}
