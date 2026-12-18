package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// AIO-27: --at takes main, origin/main, a sha (full or short) or HEAD~1,
// and labels the result with the ref and the short sha.
func TestAtCommit(t *testing.T) {
	repo, _ := deployRepo(t)
	first := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "a.txt", "two\n", "second")
	second := git(t, repo, "rev-parse", "HEAD")
	for ref, want := range map[string]string{
		"main":        second,
		"HEAD":        second,
		"HEAD~1":      first,
		"origin/main": first, // not pushed yet
		first:         first,
		first[:7]:     first,
	} {
		got, err := atCommit(repo, ref)
		if err != nil || got != want {
			t.Errorf("atCommit(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
	for _, bad := range []string{"", "-x", "nope", "main~9"} {
		var ue usageError
		if _, err := atCommit(repo, bad); !errors.As(err, &ue) {
			t.Errorf("atCommit(%q): err = %v, want a usage error", bad, err)
		}
	}
	if got := refLabel("origin/main", second); got != "origin/main "+second[:7] {
		t.Errorf("refLabel = %q", got)
	}
	if got := refLabel(second[:9], second); got != second[:7] {
		t.Errorf("refLabel of a sha = %q", got)
	}
}

// With --at and no spec, dev e2e refuses before it touches anything: whole
// suites belong to dev check.
func TestE2EAtNeedsSpec(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{"--at", "main"}, {"--at", "main", "--project", "webkit"}, {"--at", "main", "--failed", "a.spec.ts"}} {
		var ue usageError
		if err := cmdE2E(args, &out); !errors.As(err, &ue) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}

func stubAtDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old := e2eAtDir
	e2eAtDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { e2eAtDir = old })
	return dir
}

// The worktree is removed after a success, a failure and a panic (the path
// Ctrl-C takes too: the tool catches the signal, the run fails, the deferred
// removal runs). A worktree a killed run left is removed first; a live
// parallel run's is not. Two runs at once get their own folders, and dev
// parallel never reports these worktrees as another agent's work.
func TestWithAtWorktree(t *testing.T) {
	repo, _ := deployRepo(t)
	sha := git(t, repo, "rev-parse", "HEAD")
	base := stubAtDir(t)
	trees := filepath.Join(base, "trees")

	dead := filepath.Join(trees, "999999999-stale") // no such process
	git(t, repo, "worktree", "add", "-q", "--detach", dead, sha)
	live := filepath.Join(trees, fmt.Sprintf("%d-live", os.Getppid())) // go test's own runner: alive
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}
	if !isE2EAtTree(dead) || isE2EAtTree(filepath.Join(t.TempDir(), "1-x")) {
		t.Error("isE2EAtTree")
	}
	var pout bytes.Buffer
	if err := reportParallel(repo, "me", nil, time.Hour, time.Now(), &pout); err != nil || strings.Contains(pout.String(), "worktree:") {
		t.Errorf("parallel with an --at worktree: %v\n%s", err, pout.String())
	}

	for _, mode := range []string{"ok", "fail", "panic"} {
		var seen, logs string
		func() {
			defer func() {
				if r := recover(); r != nil && mode != "panic" {
					t.Errorf("%s: panic %v", mode, r)
				}
			}()
			err := withAtWorktree(repo, sha, func(wt, logDir string) error {
				seen, logs = wt, logDir
				if b, err := os.ReadFile(filepath.Join(wt, "a.txt")); err != nil || string(b) != "base\n" {
					t.Errorf("worktree a.txt = %q, %v", b, err)
				}
				writeFile(t, filepath.Join(wt, "test-results", "runs", "x", "e2e.json"), "{}")
				writeFile(t, filepath.Join(logDir, "e2e.log"), "log")
				switch mode {
				case "fail":
					return errors.New("tests failed")
				case "panic":
					panic("interrupted")
				}
				return nil
			})
			if (err != nil) != (mode == "fail") {
				t.Errorf("%s: err = %v", mode, err)
			}
		}()
		if _, err := os.Stat(seen); !os.IsNotExist(err) {
			t.Errorf("%s: worktree %s still there", mode, seen)
		}
		if _, err := os.Stat(filepath.Join(logs, "e2e.log")); err != nil {
			t.Errorf("%s: log not kept: %v", mode, err)
		}
		if _, err := os.Stat(dead); !os.IsNotExist(err) {
			t.Errorf("stale worktree %s still there", dead)
		}
		if _, err := os.Stat(live); err != nil {
			t.Errorf("a live run's worktree was removed: %v", err)
		}
		if list := git(t, repo, "worktree", "list"); strings.Count(list, "\n") != 0 {
			t.Errorf("%s: worktree list:\n%s", mode, list)
		}
	}
	if dir, err := lastAtLogDir(); err != nil || filepath.Dir(dir) != filepath.Join(base, "logs") {
		t.Errorf("lastAtLogDir = %q, %v", dir, err)
	}

	// Two runs at once.
	var wg sync.WaitGroup
	started := make(chan string, 2)
	hold := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := withAtWorktree(repo, sha, func(wt, _ string) error {
				started <- wt
				<-hold
				return nil
			}); err != nil {
				t.Errorf("parallel run %d: %v", i, err)
			}
		}()
	}
	a, b := <-started, <-started
	if a == b {
		t.Errorf("both runs got %s", a)
	}
	close(hold)
	wg.Wait()
	if list := git(t, repo, "worktree", "list"); strings.Count(list, "\n") != 0 {
		t.Errorf("after the parallel runs: worktree list:\n%s", list)
	}
}

func TestPruneAtLogs(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"20261201T000000Z-1-a", "20261202T000000Z-1-b", "20261203T000000Z-1-c"} {
		writeFile(t, filepath.Join(dir, n, "e2e.log"), "x")
	}
	if err := pruneAtLogs(dir, 2); err != nil {
		t.Fatal(err)
	}
	names, _ := atLogNames(dir)
	if strings.Join(names, ",") != "20261202T000000Z-1-b,20261203T000000Z-1-c" {
		t.Errorf("kept %v", names)
	}
}
