package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// deployRepo is a checkout of a bare origin whose main holds "init"; other
// is a second clone that pushes to it.
func deployRepo(t *testing.T) (repo, other string) {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	repo = gitRepo(t)
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")
	other = filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	return repo, other
}

func noRunning(*testing.T) func() (string, error) {
	return func() (string, error) { return "", nil }
}

func short(t *testing.T, dir, ref string) string {
	t.Helper()
	return git(t, dir, "rev-parse", "--short=7", ref)
}

func TestPlanDeployRef(t *testing.T) {
	repo, other := deployRepo(t)
	initSHA := git(t, repo, "rev-parse", "HEAD")
	commit(t, other, "b.txt", "b\n", "AIO-1: pushed elsewhere")
	git(t, other, "push", "-q", "origin", "main")
	want := git(t, other, "rev-parse", "HEAD")

	// R1: a dirty checkout on another branch still plans origin/main.
	git(t, repo, "checkout", "-q", "-b", "feature")
	commit(t, repo, "c.txt", "local\n", "local only")
	writeFile(t, filepath.Join(repo, "a.txt"), "dirty\n")
	var out bytes.Buffer
	p, err := planDeploy(repo, deployOptions{ref: "origin/main", noCI: true}, noRunning(t), &out)
	if err != nil || p.sha != want || !strings.Contains(out.String(), "deploying none.."+want[:7]) {
		t.Fatalf("R1: %+v, %v\n%s", p, err, out.String())
	}

	// R2: an ancestor of origin/main.
	if p, err := planDeploy(repo, deployOptions{ref: initSHA, noCI: true}, noRunning(t), io.Discard); err != nil || p.sha != initSHA {
		t.Errorf("R2: %+v, %v", p, err)
	}

	// R3: a commit only on a local branch.
	_, err = planDeploy(repo, deployOptions{ref: "feature", noCI: true}, noRunning(t), io.Discard)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "not on origin/main") {
		t.Errorf("R3: %v", err)
	}

	// R4: no such ref.
	var ue usageError
	for _, ref := range []string{"nosuch", "--all"} {
		if _, err := planDeploy(repo, deployOptions{ref: ref, noCI: true}, noRunning(t), io.Discard); !errors.As(err, &ue) {
			t.Errorf("R4 %s: %v", ref, err)
		}
	}
}

func TestPlanDeployCI(t *testing.T) {
	repo, _ := deployRepo(t)

	// C1
	stubCI(t, "completed", "success")
	var out bytes.Buffer
	p, err := planDeploy(repo, deployOptions{ref: "origin/main"}, noRunning(t), &out)
	if err != nil || p.ciRun != "5" || !strings.Contains(out.String(), "\n  CI: run 5 success\n") {
		t.Errorf("C1: %+v, %v\n%s", p, err, out.String())
	}

	// C2: stops before the VM is read.
	for _, tc := range []struct{ status, conclusion, why string }{
		{"", "", "GitHub has no CI run"},
		{"in_progress", "", "is in_progress"},
		{"completed", "failure", "ended in failure"},
	} {
		stubCI(t, tc.status, tc.conclusion)
		read := false
		running := func() (string, error) { read = true; return "", nil }
		_, err := planDeploy(repo, deployOptions{ref: "origin/main"}, running, io.Discard)
		if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), tc.why) || read {
			t.Errorf("C2 %s: %v (VM read: %v)", tc.why, err, read)
		}
	}

	// C2: gh itself failing says so, and still stops.
	oldGH := gh
	gh = func(string, ...string) (string, error) { return "", errors.New("HTTP 401: Bad credentials") }
	_, err = planDeploy(repo, deployOptions{ref: "origin/main"}, noRunning(t), io.Discard)
	gh = oldGH
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "gh failed") || !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("C2 gh error: %v", err)
	}

	// C3
	out.Reset()
	p, err = planDeploy(repo, deployOptions{ref: "origin/main", noCI: true}, noRunning(t), &out)
	if err != nil || p.ciRun != "skipped" || !strings.Contains("\n"+out.String(), "\nwarning: CI skipped") {
		t.Errorf("C3: %+v, %v\n%s", p, err, out.String())
	}
}

func TestPlanDeployRunning(t *testing.T) {
	repo, _ := deployRepo(t)
	old := short(t, repo, "HEAD")
	commit(t, repo, "b.txt", "b\n", "AIO-1: first")
	commit(t, repo, "b.txt", "c\n", "BEN-2, AIO-1: second")
	git(t, repo, "push", "-q", "origin", "main")
	now := short(t, repo, "HEAD")
	plan := func(running string, force bool) (string, error) {
		var out bytes.Buffer
		_, err := planDeploy(repo, deployOptions{ref: "origin/main", noCI: true, force: force},
			func() (string, error) { return running, nil }, &out)
		return out.String(), err
	}

	// P1
	got, err := plan(old, false)
	if err != nil || !strings.Contains(got, "deploying "+old+".."+now+": 2 commit(s)\n  issues: AIO-1, BEN-2\n") {
		t.Errorf("P1: %v\n%s", err, got)
	}
	if got, err := plan("v1.0-3-g"+old, false); err != nil || !strings.Contains(got, ": 2 commit(s)") {
		t.Errorf("P1 describe: %v\n%s", err, got)
	}

	// P2
	if _, err := plan(now, false); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "--force") {
		t.Errorf("P2: %v", err)
	}
	if got, err := plan(now, true); err != nil || !strings.Contains(got, ": 0 commit(s)") {
		t.Errorf("P2 --force: %v\n%s", err, got)
	}
	if _, err := plan(now+"-dirty", false); err != nil {
		t.Errorf("P2 dirty: %v", err)
	}

	// A running version that can't be read stops, naming SSH.
	_, err = planDeploy(repo, deployOptions{ref: "origin/main", noCI: true},
		func() (string, error) { return "", errors.New("ssh: connect to host: timed out") }, io.Discard)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "over SSH") {
		t.Errorf("VM read error: %v", err)
	}

	// Downgrade: production runs a commit the target isn't built on.
	downgrade := func(force bool) (string, error) {
		var out bytes.Buffer
		_, err := planDeploy(repo, deployOptions{ref: old, noCI: true, force: force},
			func() (string, error) { return now, nil }, &out)
		return out.String(), err
	}
	if got, err := downgrade(false); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "--force") ||
		!strings.Contains(got, "plan: DOWNGRADE: production runs "+now) || !strings.Contains(got, "drops 2 commit(s)") {
		t.Errorf("downgrade: %v\n%s", err, got)
	}
	if got, err := downgrade(true); err != nil || !strings.Contains(got, "DOWNGRADE") {
		t.Errorf("downgrade --force: %v\n%s", err, got)
	}

	// P3
	for running, want := range map[string]string{
		"":        "deploying none.." + now + "\n",
		"dev":     "deploying dev.." + now + ": commit count unknown\n",
		"deadbee": "deploying deadbee.." + now + ": commit count unknown\n",
		"a;b":     "deploying a;b.." + now + ": commit count unknown\n",
	} {
		if got, err := plan(running, false); err != nil || !strings.Contains(got, want) {
			t.Errorf("P3 %q: %v\n%s", running, err, got)
		}
	}
}

func TestWithWorktree(t *testing.T) {
	repo, _ := deployRepo(t)
	sha := git(t, repo, "rev-parse", "HEAD")
	parent := t.TempDir()
	old := deployBuildDir
	deployBuildDir = func() (string, error) { return parent, nil }
	t.Cleanup(func() { deployBuildDir = old })

	// A worktree a killed run left behind is removed first, and dev
	// parallel never reports a deploy build as another agent's work.
	stale := filepath.Join(parent, "build-stale")
	git(t, repo, "worktree", "add", "-q", "--detach", stale, sha)
	if !isDeployBuild(stale) || isDeployBuild(filepath.Join(t.TempDir(), "build-x")) {
		t.Error("isDeployBuild")
	}
	var pout bytes.Buffer
	if err := reportParallel(repo, "me", nil, time.Hour, time.Now(), &pout); err != nil || strings.Contains(pout.String(), "worktree:") {
		t.Errorf("parallel with a build worktree: %v\n%s", err, pout.String())
	}

	for _, fail := range []bool{false, true} {
		var seen string
		err := withWorktree(repo, sha, func(wt string) error {
			seen = wt
			if b, err := os.ReadFile(filepath.Join(wt, "a.txt")); err != nil || string(b) != "base\n" {
				t.Errorf("worktree a.txt = %q, %v", b, err)
			}
			if fail {
				return errors.New("build failed")
			}
			return nil
		})
		if (err != nil) != fail {
			t.Errorf("fail=%v: err = %v", fail, err)
		}
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Errorf("stale worktree %s still there", stale)
		}
		if _, err := os.Stat(seen); !os.IsNotExist(err) {
			t.Errorf("fail=%v: worktree %s still there", fail, seen)
		}
		if list := git(t, repo, "worktree", "list"); strings.Count(list, "\n") != 0 {
			t.Errorf("fail=%v: worktree list:\n%s", fail, list)
		}
	}
}

// webRepo is a clean repository whose embed folder is ignored, as in Nucleus.
func webRepo(t *testing.T) (repo, head string) {
	repo = gitRepo(t)
	commit(t, repo, ".gitignore", "/internal/adapter/http/dist/*\n", "init")
	return repo, git(t, repo, "rev-parse", "HEAD")
}

func fakeBuild(calls *int) func(string, io.Writer) error {
	return func(root string, w io.Writer) error {
		*calls++
		if err := os.MkdirAll(webDist(root), 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(webDist(root), "index.html"), []byte("built\n"), 0o644)
	}
}

func TestWebBuildFor(t *testing.T) {
	repo, head := webRepo(t)
	other := strings.Repeat("b", 40)
	src := filepath.Join(t.TempDir(), "dist")
	writeFile(t, filepath.Join(src, "index.html"), "kept\n")
	writeFile(t, filepath.Join(src, "assets", "a.js"), "js\n")
	cache := t.TempDir()
	run := func() (string, int) {
		t.Helper()
		_ = os.RemoveAll(webDist(repo))
		calls := 0
		var out bytes.Buffer
		if err := webBuildFor(repo, head, cache, fakeBuild(&calls), io.Discard, &out); err != nil {
			t.Fatal(err)
		}
		return out.String(), calls
	}

	// S2: only another commit is kept: build, then keep it.
	if err := saveWebBuild(cache, other, src, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if out, calls := run(); out != "==> building web\n" || calls != 1 {
		t.Errorf("S2: %q, %d builds", out, calls)
	}
	if _, ok := cachedWebBuild(cache, head); !ok {
		t.Error("S2: the build was not kept")
	}

	// S1: a clean stamp for the commit is reused.
	if err := saveWebBuild(cache, head, src, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if out, calls := run(); out != "==> reusing web build from "+head[:7]+"\n" || calls != 0 {
		t.Errorf("S1: %q, %d builds", out, calls)
	}
	if b, err := os.ReadFile(filepath.Join(webDist(repo), "assets", "a.js")); err != nil || string(b) != "js\n" {
		t.Errorf("S1: copied a.js = %q, %v", b, err)
	}

	// S3: a dirty stamp is rebuilt.
	if err := saveWebBuild(cache, head, src, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if out, calls := run(); out != "==> building web\n" || calls != 1 {
		t.Errorf("S3: %q, %d builds", out, calls)
	}

	// S4: a missing or invalid stamp is rebuilt.
	stamp := filepath.Join(cache, head, "stamp.json")
	for _, body := range []string{"", "{not json"} {
		if body == "" {
			_ = os.Remove(stamp)
		} else {
			writeFile(t, stamp, body)
		}
		if out, calls := run(); out != "==> building web\n" || calls != 1 {
			t.Errorf("S4 %q: %q, %d builds", body, out, calls)
		}
	}

	// A kept build without index.html (an empty dist) is rebuilt.
	empty := filepath.Join(t.TempDir(), "dist")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := saveWebBuild(cache, head, empty, true, time.Now()); err != nil {
		t.Fatal(err)
	}
	if out, calls := run(); out != "==> building web\n" || calls != 1 {
		t.Errorf("empty dist: %q, %d builds", out, calls)
	}

	if _, ok := cachedWebBuild(cache, "../"+head); ok {
		t.Error("a path was taken for a commit")
	}
}

func TestSaveWebBuildKeepsThree(t *testing.T) {
	cache := t.TempDir()
	src := filepath.Join(t.TempDir(), "dist")
	writeFile(t, filepath.Join(src, "index.html"), "x\n")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, c := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		if err := saveWebBuild(cache, strings.Repeat(c, 40), src, true, start.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(cache)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name()[:1])
	}
	if strings.Join(names, "") != "234567" {
		t.Errorf("kept %v", names)
	}
}

func TestKeptWebBuild(t *testing.T) {
	repo, head := webRepo(t)
	cache := t.TempDir()
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", cache)
	calls := 0
	run := keptWebBuild(fakeBuild(&calls))

	// A dirty tree keeps nothing.
	writeFile(t, filepath.Join(repo, "new.txt"), "untracked\n")
	if err := run(repo, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedWebBuild(cache, head); ok {
		t.Error("dirty tree: build kept")
	}

	// A clean tree keeps it for HEAD.
	_ = os.Remove(filepath.Join(repo, "new.txt"))
	if err := run(repo, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, ok := cachedWebBuild(cache, head); !ok || calls != 2 {
		t.Errorf("clean tree: kept %v, %d builds", ok, calls)
	}

	// A failed build fails the task and keeps nothing.
	_ = os.RemoveAll(cache)
	boom := keptWebBuild(func(string, io.Writer) error { return errors.New("boom") })
	if err := boom(repo, io.Discard); err == nil {
		t.Error("failed build: no error")
	}
	if _, ok := cachedWebBuild(cache, head); ok {
		t.Error("failed build: kept")
	}
}
