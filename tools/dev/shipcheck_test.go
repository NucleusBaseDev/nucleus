package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// AIO-48, AIO-55 and AIO-56: ship skips gates for tested code, commits and
// waits for CI in one call, and check prints its failures in full.

func TestCheckCommitMessage(t *testing.T) {
	good := "AIO-1, AIO-2: short summary\n\nWhat changed.\n\nClaude:TowerHP"
	if err := checkCommitMessage(good); err != nil {
		t.Errorf("good message: %v", err)
	}
	for name, msg := range map[string]string{
		"empty":          "  \n",
		"no keys":        "short summary\n\nClaude:TowerHP",
		"keys, no colon": "AIO-1 short summary\n\nClaude:TowerHP",
		"no attribution": "AIO-1: short summary\n\nWhat changed.",
		"co-author":      "AIO-1: short summary\n\nCo-Authored-By: Claude <x@y.z>",
		"with an at":     "AIO-1: short summary\n\nClaude:@x",
		"placeholder":    "AIO-1: short summary\n\nClaude:<machine>",
	} {
		if err := checkCommitMessage(msg); !errors.Is(err, errStopped) {
			t.Errorf("%s: want a refusal, got %v", name, err)
		}
	}
}

func TestWriteFailures(t *testing.T) {
	var detail []string
	for i := 1; i <= maxDetailLines+5; i++ {
		detail = append(detail, fmt.Sprintf("line %d", i))
	}
	var many []failure
	for i := 1; i <= maxShown+2; i++ {
		many = append(many, failure{Title: fmt.Sprintf("t%d", i), Detail: strings.Join(detail, "\n")})
	}
	var out bytes.Buffer
	writeFailures(&out, "unit", many)
	got := out.String()
	for _, want := range []string{"  1. t1\n", "  10. t10\n", "  … 2 more: dev log unit\n", "--- 1. t1\nline 1\n",
		fmt.Sprintf("line %d\n", maxDetailLines), "… 5 more lines: dev log unit --failure 1\n", "others: dev log unit --failure N\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, fmt.Sprintf("line %d\n", maxDetailLines+1)) || strings.Contains(got, "t11\n") {
		t.Errorf("output is not bounded:\n%s", got)
	}

	// One failure with only a brief: no "others" line, the brief is the detail.
	out.Reset()
	writeFailures(&out, "lint", []failure{{Title: "a.go:1", Brief: []string{"bad", "worse"}}})
	if out.String() != "  1. a.go:1\n--- 1. a.go:1\nbad\nworse\n" {
		t.Errorf("single failure:\n%s", out.String())
	}
}

func TestCheckPassAndSeveralFailures(t *testing.T) {
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	ok := task{label: "ok", run: func(string, io.Writer) error { return nil },
		report: func(string, []byte) (*summary, error) { return &summary{counts: "5 passed"}, nil }}
	var out bytes.Buffer
	if err := runCheck(root, map[string][]task{"lint": {ok}, "unit": {ok}}, checkOptions{gates: []string{"lint", "unit"}, logDir: logDir}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "check: ok (gates: lint, unit)\n" {
		t.Errorf("pass prints one line, no counts: %q", out.String())
	}
	out.Reset()
	if err := runCheck(root, map[string][]task{"lint": {ok}}, checkOptions{gates: []string{"lint"}, logDir: logDir, verbose: true}, &out); err != nil || !strings.Contains(out.String(), "PASS lint") || !strings.Contains(out.String(), "5 passed") {
		t.Errorf("-v prints counts: %q, %v", out.String(), err)
	}

	bad := func(title string) task {
		return task{label: "x", run: func(string, io.Writer) error { return errors.New("exit status 1") },
			report: func(string, []byte) (*summary, error) {
				return &summary{counts: "1 failed", failures: []failure{{Title: title + " one", Detail: "detail of " + title}, {Title: title + " two", Detail: "second"}}}, nil
			}}
	}
	out.Reset()
	err := runCheck(root, map[string][]task{"lint": {bad("L")}, "unit": {bad("U")}}, checkOptions{gates: []string{"lint", "unit"}, logDir: logDir}, &out)
	if err == nil || err.Error() != "FAIL (lint, unit)" {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"FAIL lint ", "--- 1. L one\ndetail of L\n", "others: dev log lint --failure N", "FAIL unit ", "--- 1. U one\ndetail of U\n", "others: dev log unit --failure N"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "second\n") {
		t.Errorf("only the first failure is printed in full:\n%s", out.String())
	}
}

func TestTreeHash(t *testing.T) {
	repo := gitRepo(t)
	tracked := filepath.Join(repo, "a.txt")
	writeFile(t, tracked, "1\n")
	stamp := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(tracked, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "a.txt")
	git(t, repo, "commit", "-qm", "init")
	clean, err := treeHash(repo)
	if err != nil || clean != git(t, repo, "rev-parse", "HEAD^{tree}") {
		t.Fatalf("clean tree: %q, %v", clean, err)
	}
	writeFile(t, filepath.Join(repo, "new.txt"), "untracked\n")
	withNew, _ := treeHash(repo)
	writeFile(t, tracked, "2\n")
	if err := os.Chtimes(tracked, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	edited, _ := treeHash(repo)
	if withNew == clean || edited == withNew {
		t.Error("an untracked file and an edit must each change the tree")
	}
	// The real index and the worktree are untouched.
	if st := git(t, repo, "diff", "--cached", "--name-only"); st != "" {
		t.Errorf("index changed: %q", st)
	}
	// A commit of everything has exactly that tree.
	now := time.Now()
	if err := os.Chtimes(tracked, now, now); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "all")
	if got := git(t, repo, "rev-parse", "HEAD^{tree}"); got != edited {
		t.Errorf("commit tree %s, hashed %s", got, edited)
	}
}

func TestMarkChecked(t *testing.T) {
	cache := t.TempDir()
	tree := strings.Repeat("a", 40)
	if _, _, ok := checkedGates(cache, tree); ok {
		t.Error("no record yet")
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	// A kept web build survives the record.
	src := filepath.Join(t.TempDir(), "dist")
	writeFile(t, filepath.Join(src, "index.html"), "x\n")
	if err := saveWebBuild(cache, tree, src, true, now); err != nil {
		t.Fatal(err)
	}
	if err := markChecked(cache, tree, []string{"lint", "unit"}, now); err != nil {
		t.Fatal(err)
	}
	gates, at, ok := checkedGates(cache, tree)
	if !ok || strings.Join(gates, ",") != "lint,unit" || !at.Equal(now) {
		t.Errorf("record = %v %v %v", gates, at, ok)
	}
	if _, ok := cachedWebBuild(cache, tree); !ok {
		t.Error("the record dropped the web build")
	}
	if err := markChecked(cache, "../x", nil, now); err == nil {
		t.Error("a path as a tree id was accepted")
	}
}

func TestKeptWebBuildByTreeAndPromote(t *testing.T) {
	repo, _ := webRepo(t)
	cache := t.TempDir()
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", cache)
	calls := 0
	// Dirty tree, as in a fix batch before the commit: kept for its tree.
	writeFile(t, filepath.Join(repo, "feature.txt"), "work\n")
	tree, err := treeHash(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := keptWebBuild(fakeBuild(&calls))(repo, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedWebBuild(cache, tree); !ok {
		t.Fatal("no web build kept for the dirty tree")
	}
	// After the commit, promoting gives deploy the commit's build.
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "AIO-1: work")
	head := git(t, repo, "rev-parse", "HEAD")
	if _, ok := cachedWebBuild(cache, head); ok {
		t.Fatal("the commit had a build before the promotion")
	}
	if err := promoteWebBuild(cache, git(t, repo, "rev-parse", "HEAD^{tree}"), head, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedWebBuild(cache, head); !ok {
		t.Error("promotion kept nothing for the commit")
	}
	// No build for a tree is not an error.
	if err := promoteWebBuild(cache, strings.Repeat("c", 40), head, time.Now()); err != nil {
		t.Errorf("promote without a build: %v", err)
	}
}

// shipRepo is a clone with an origin, one commit behind nothing.
func shipRepo(t *testing.T) (repo, origin, other string) {
	t.Helper()
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", t.TempDir())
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

// testedOptions wires the real record and web cache to ship's options.
func testedOptions(need ...string) (shipOptions, *[]string) {
	var promoted []string
	return shipOptions{
		tested: func(tree string) ([]string, time.Time, bool) {
			cache, _ := webCacheDir()
			return checkedGates(cache, tree)
		},
		need:    func() []string { return need },
		promote: func(tree, commit string) { promoted = append(promoted, tree+" "+commit) },
	}, &promoted
}

func TestShipSkipsGatesForTestedCode(t *testing.T) {
	record := func(t *testing.T, repo string, gates ...string) {
		t.Helper()
		tree, err := treeHash(repo)
		if err != nil {
			t.Fatal(err)
		}
		cache, _ := webCacheDir()
		if err := markChecked(cache, tree, gates, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name  string
		setup func(t *testing.T, repo, other string, o *shipOptions)
		skips bool
		said  string
	}{
		{"same code, gates covered", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
			record(t, repo, "lint", "unit", "build", "e2e")
		}, true, "skipping gates: "},
		{"main moved", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
			record(t, repo, "lint", "unit", "build", "e2e")
			commit(t, other, "c.txt", "theirs\n", "their change")
			git(t, other, "push", "-q", "origin", "main")
		}, false, "==> checking (the rebase brought in new commits from origin/main)"},
		{"edited after the check", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
			record(t, repo, "lint", "unit", "build", "e2e")
			writeFile(t, filepath.Join(repo, "b.txt"), "edited\n")
		}, false, "==> checking (no passed dev check for this code)"},
		{"no record", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
		}, false, "==> checking (no passed dev check for this code)"},
		{"fewer gates than needed", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
			record(t, repo, "lint")
		}, false, "==> checking (dev check did not run unit, build, e2e)"},
		{"--all", func(t *testing.T, repo, other string, o *shipOptions) {
			writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
			record(t, repo, "lint", "unit", "build", "e2e")
			o.all = true
		}, false, "==> checking (--all)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo, origin, other := shipRepo(t)
			o, promoted := testedOptions("lint", "unit", "build", "e2e")
			tc.setup(t, repo, other, &o)
			// Commit everything, as `dev ship -m` does; a fix batch's tree is the same.
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-q", "-m", "AIO-1: work")
			checks := 0
			var out bytes.Buffer
			if err := ship(repo, o, func() error { checks++; return nil }, &out); err != nil {
				t.Fatalf("ship: %v\n%s", err, out.String())
			}
			if (checks == 0) != tc.skips {
				t.Errorf("gates ran %d times, skips = %v\n%s", checks, tc.skips, out.String())
			}
			if !strings.Contains(out.String(), tc.said) {
				t.Errorf("output lacks %q:\n%s", tc.said, out.String())
			}
			if tc.skips != (len(*promoted) == 1) {
				t.Errorf("promoted = %v", *promoted)
			}
			if remote := git(t, "", "--git-dir", origin, "rev-parse", "main"); remote != git(t, repo, "rev-parse", "HEAD") {
				t.Error("nothing was pushed")
			}
		})
	}
}

func TestShipCommitsAndWaitsForCI(t *testing.T) {
	msg := "AIO-9: ship it\n\nBody.\n\nClaude:TowerHP"
	ciGreen := func(sha string) (int64, error) { return 42, nil }

	t.Run("green", func(t *testing.T) {
		repo, origin, _ := shipRepo(t)
		writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
		var out bytes.Buffer
		if err := ship(repo, shipOptions{message: msg, ci: ciGreen}, func() error { return nil }, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
		short := git(t, repo, "rev-parse", "--short", "HEAD")
		if want := "shipped " + short + " on main, CI green (run 42)\n"; !strings.HasSuffix(out.String(), want) {
			t.Errorf("output:\n%s\nwant suffix %q", out.String(), want)
		}
		if got := git(t, "", "--git-dir", origin, "log", "-1", "--format=%B"); !strings.HasPrefix(got, "AIO-9: ship it") || !strings.HasSuffix(got, "Claude:TowerHP") {
			t.Errorf("pushed message = %q", got)
		}
	})

	t.Run("bad message changes nothing", func(t *testing.T) {
		repo, _, _ := shipRepo(t)
		writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
		head := git(t, repo, "rev-parse", "HEAD")
		err := ship(repo, shipOptions{message: "fix things", ci: ciGreen}, func() error { return nil }, io.Discard)
		if !errors.Is(err, errStopped) || git(t, repo, "rev-parse", "HEAD") != head {
			t.Errorf("err = %v", err)
		}
		if st := git(t, repo, "status", "--porcelain"); st == "" {
			t.Error("the changes were committed")
		}
	})

	t.Run("gate failure keeps the commit and pushes nothing", func(t *testing.T) {
		repo, origin, _ := shipRepo(t)
		writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
		before := git(t, "", "--git-dir", origin, "rev-parse", "main")
		err := ship(repo, shipOptions{message: msg, ci: func(string) (int64, error) { t.Error("waited for CI"); return 0, nil }},
			func() error { return errors.New("FAIL (unit)") }, io.Discard)
		if err == nil || errors.Is(err, errStopped) || errors.Is(err, errCIFailed) {
			t.Errorf("a gate failure is a plain error (exit 1): %v", err)
		}
		if git(t, "", "--git-dir", origin, "rev-parse", "main") != before {
			t.Error("pushed after a gate failure")
		}
		if got := git(t, repo, "log", "-1", "--format=%s"); got != "AIO-9: ship it" || git(t, repo, "status", "--porcelain") != "" {
			t.Errorf("the commit was not kept: %q", got)
		}
	})

	t.Run("rebase conflict", func(t *testing.T) {
		repo, _, other := shipRepo(t)
		commit(t, other, "a.txt", "theirs\n", "their change")
		git(t, other, "push", "-q", "origin", "main")
		writeFile(t, filepath.Join(repo, "a.txt"), "mine\n")
		err := ship(repo, shipOptions{message: msg, ci: ciGreen}, func() error { t.Error("ran the gates"); return nil }, io.Discard)
		if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "a.txt") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("CI failed", func(t *testing.T) {
		repo, _, _ := shipRepo(t)
		writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
		err := ship(repo, shipOptions{message: msg, ci: func(string) (int64, error) { return 7, fmt.Errorf("%w: run 7", errCIFailed) }}, func() error { return nil }, io.Discard)
		if !errors.Is(err, errCIFailed) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestShipExitCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
	}{
		{fmt.Errorf("check failed, nothing pushed: %w", errors.New("FAIL (unit)")), 1},
		{fmt.Errorf("%w: rebase conflicts", errStopped), 3},
		{fmt.Errorf("%w: run 7", errCIFailed), 4},
		{fmt.Errorf("%w after a rerun: run 7", errCIStuck), 5},
	} {
		if got := exitCode("ship", tc.err, io.Discard); got != tc.code {
			t.Errorf("%v: exit %d, want %d", tc.err, got, tc.code)
		}
	}
}

// fakeCI is a GitHub that holds one run whose jobs change when it is rerun.
type fakeCI struct {
	first, second string // the "e2e" job's conclusion before and after a rerun
	reruns        int
	stale         int // views after the rerun that still show the old attempt, completed
}

func (f *fakeCI) gh(_ string, args ...string) (string, error) {
	at := func(m int) string { return time.Date(2026, 12, 17, 10, m, 0, 0, time.UTC).Format(time.RFC3339) }
	job := func(conclusion string, minutes int) string {
		return fmt.Sprintf(`{"databaseId":3,"name":"e2e","status":"completed","conclusion":%q,"startedAt":%q,"completedAt":%q}`, conclusion, at(0), at(minutes))
	}
	switch {
	case args[0] == "run" && args[1] == "list" && args[2] == "--commit":
		return `[{"databaseId":7}]`, nil
	case args[0] == "run" && args[1] == "list":
		return `[{"databaseId":1}]`, nil
	case args[0] == "run" && args[1] == "rerun":
		f.reruns++
		return "", nil
	case args[0] == "run" && args[1] == "view" && args[2] == "1":
		return `{"databaseId":1,"attempt":1,"status":"completed","conclusion":"success","jobs":[` + job("success", 7) + `]}`, nil
	case args[0] == "run" && args[1] == "view" && args[2] == "7":
		c, attempt := f.first, 1
		if f.reruns > 0 {
			if f.stale > 0 {
				f.stale-- // GitHub still shows the old attempt
			} else {
				c, attempt = f.second, 2
			}
		}
		run := "success"
		if c != "success" {
			run = c
		}
		return fmt.Sprintf(`{"databaseId":7,"attempt":%d,"status":"completed","conclusion":%q,"jobs":[%s]}`, attempt, run, job(c, 30)), nil
	}
	return "", nil // a job's failure log
}

func TestWaitForCI(t *testing.T) {
	oldGH, oldSleep := gh, sleep
	t.Cleanup(func() { gh, sleep = oldGH, oldSleep })
	sleep = func(time.Duration) {}

	for _, tc := range []struct {
		name          string
		first, second string
		reruns        int
		stale         int
		wantErr       error
	}{
		{"green", "success", "success", 0, 0, nil},
		{"real failure is not rerun", "failure", "success", 0, 0, errCIFailed},
		{"stuck job rerun once, then green", "cancelled", "success", 1, 0, nil},
		{"the old attempt still shows completed after the rerun", "cancelled", "success", 1, 3, nil},
		{"stuck again after the rerun", "cancelled", "cancelled", 1, 0, errCIStuck},
		{"a failure after the rerun is a failure", "cancelled", "failure", 1, 0, errCIFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeCI{first: tc.first, second: tc.second, stale: tc.stale}
			gh = f.gh
			var out bytes.Buffer
			run, err := waitForCI("", strings.Repeat("a", 40), time.Millisecond, time.Minute, &out)
			if !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Errorf("err = %v, want %v\n%s", err, tc.wantErr, out.String())
			}
			if f.reruns != tc.reruns {
				t.Errorf("reruns = %d, want %d", f.reruns, tc.reruns)
			}
			if tc.wantErr == nil && run.ID != 7 {
				t.Errorf("run = %d", run.ID)
			}
			if tc.wantErr != nil && !strings.Contains(out.String(), "e2e") {
				t.Errorf("a failure prints what failed:\n%s", out.String())
			}
		})
	}
}

func TestShipCIWaitErrorSaysPushed(t *testing.T) {
	repo, _, _ := shipRepo(t)
	writeFile(t, filepath.Join(repo, "b.txt"), "new\n")
	err := ship(repo, shipOptions{message: "AIO-9: x\n\nClaude:TowerHP", ci: func(string) (int64, error) { return 0, errors.New("run 7 still in_progress after 45m0s") }},
		func() error { return nil }, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "pushed, but CI could not be waited for") || errors.Is(err, errCIFailed) || errors.Is(err, errStopped) {
		t.Errorf("err = %v", err)
	}
}

func TestMarkCheckedKeepsNewestAndRebuildKeepsRecord(t *testing.T) {
	cache := t.TempDir()
	start := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	tree := func(i int) string { return strings.Repeat(fmt.Sprintf("%x", i), 40) }
	for i := 1; i <= webCacheKeep+1; i++ {
		if err := markChecked(cache, tree(i), []string{"lint"}, start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	// Re-checking the oldest survivor makes it the newest.
	old := tree(2)
	if err := markChecked(cache, old, []string{"lint", "unit"}, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := markChecked(cache, tree(9), []string{"lint"}, start.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := checkedGates(cache, old); !ok {
		t.Error("the re-checked tree was pruned")
	}
	// A rebuild of a tree keeps its record.
	src := filepath.Join(t.TempDir(), "dist")
	writeFile(t, filepath.Join(src, "index.html"), "x\n")
	if err := saveWebBuild(cache, old, src, true, start.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if g, _, ok := checkedGates(cache, old); !ok || strings.Join(g, ",") != "lint,unit" {
		t.Errorf("the rebuild dropped the record: %v %v", g, ok)
	}
}
