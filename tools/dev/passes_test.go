package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// AIO-75: a gate that passed on this code doesn't run again, in dev check or
// dev ship, and one that failed is finished rather than repeated.

// checkRepo is a repository whose files stand for the app's, on origin/main
// with green CI.
func checkRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("NUCLEUS_PASSES_DIR", t.TempDir())
	t.Setenv("NUCLEUS_GATES_DIR", t.TempDir())
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", t.TempDir())
	t.Setenv("NUCLEUS_DEV_CONFIG", filepath.Join(t.TempDir(), "none.env"))
	old := toolchain
	toolchain = func(string) (string, error) { return "test", nil }
	t.Cleanup(func() { toolchain = old })
	repo := gitRepo(t)
	for f, body := range map[string]string{
		".gitignore":                             "/test-results/\n",
		"go.mod":                                 "module x\n",
		"README.md":                              "readme\n",
		"tools/dev/ci.go":                        "package main\n",
		"tools/dev/check.go":                     "package main\n",
		"internal/issues/issues.go":              "package issues\n",
		"web/src/ui/icons.tsx":                   "icons\n",
		"web/src/features/audit/AuditScreen.tsx": "audit\n",
		"web/src/features/today/Today.tsx":       "today\n",
	} {
		writeFile(t, filepath.Join(repo, f), body)
	}
	for _, m := range []map[string][]string{featureSpecs, narrowPackages, {"": wholeSuiteSpecs}} {
		for _, specs := range m {
			for _, s := range specs {
				writeFile(t, filepath.Join(repo, "web/e2e", s+".spec.ts"), s+"\n")
			}
		}
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "init")
	setMain(t, repo)
	stubCI(t, "completed", "success")
	return repo
}

func setMain(t *testing.T, repo string) {
	t.Helper()
	git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
}

// A checkRun is what one dev check did, with every gate's tasks replaced.
type checkRun struct {
	plan  checkPlan
	first string // the first line it printed
	out   string
	err   error
}

func (c checkRun) ran(t *testing.T, gates ...string) {
	t.Helper()
	if !slices.Equal(c.plan.gates, gates) {
		t.Errorf("ran %v, want %v\n%s", c.plan.gates, gates, c.out)
	}
}

// specs is what the e2e gate would run: spec names, or "*".
func (c checkRun) specs() []string {
	tasks := c.plan.tasks["e2e"]
	var got []string
	for _, a := range strings.Fields(tasks[len(tasks)-1].label) {
		if s, ok := strings.CutPrefix(a, "e2e/"); ok {
			got = append(got, strings.TrimSuffix(s, ".spec.ts"))
		}
	}
	if got == nil {
		return []string{everything}
	}
	return got
}

// check runs dev check in repo; do gives a gate's result (nil: it passes).
func check(t *testing.T, repo string, o planOptions, do func(gate string) (*summary, error)) checkRun {
	t.Helper()
	var out bytes.Buffer
	p, err := planCheck(repo, o, &out)
	if err != nil {
		t.Fatal(err)
	}
	c := checkRun{plan: p}
	c.plan.tasks = map[string][]task{"e2e": p.tasks["e2e"]}
	fake := map[string][]task{}
	for _, g := range p.gates {
		var s *summary
		var rerr error
		fake[g] = []task{{label: g, run: func(string, io.Writer) error {
			if do != nil {
				s, rerr = do(g)
			}
			return rerr
		}, report: func(string, []byte) (*summary, error) { return s, nil }}}
	}
	p.tasks = fake
	c.err = runPlan(repo, p, checkOptions{tail: 5, command: "test"}, &out)
	c.out = out.String()
	c.first, _, _ = strings.Cut(c.out, "\n")
	return c
}

// failIn makes one gate fail; for e2e, with these specs' tests.
func failIn(gate string, specs ...string) func(string) (*summary, error) {
	return func(g string) (*summary, error) {
		if g != gate {
			return nil, nil
		}
		s := &summary{counts: "failed"}
		for _, sp := range specs {
			f := failure{Title: sp}
			if sp != "" {
				f.spec = sp + ".spec.ts"
			}
			s.failures = append(s.failures, f)
		}
		return s, errors.New("exit status 1")
	}
}

func TestCheckReusesUnchangedCode(t *testing.T) {
	repo := checkRepo(t)
	ui := filepath.Join(repo, "web/src/ui/icons.tsx")
	writeFile(t, ui, "changed\n")

	c := check(t, repo, planOptions{}, nil)
	c.ran(t, "lint", "unit", "build", "e2e")
	if c.first != "gates: lint, unit, build, e2e - web/src/ui/icons.tsx changed" || c.err != nil {
		t.Errorf("first run: %q, %v", c.first, c.err)
	}
	c = check(t, repo, planOptions{}, nil)
	c.ran(t)
	if !strings.HasPrefix(c.first, "gates: none to run - lint, unit, build, e2e already passed on this code (") ||
		!strings.HasSuffix(c.first, "); web/src/ui/icons.tsx changed") || c.err != nil {
		t.Errorf("second run: %q, %v", c.first, c.err)
	}

	// Committing the same code changes nothing, nor does main taking it.
	git(t, repo, "commit", "-qam", "AIO-1: work")
	check(t, repo, planOptions{}, nil).ran(t)
	setMain(t, repo)
	check(t, repo, planOptions{}, nil).ran(t)

	// --all and --only run what they say.
	check(t, repo, planOptions{all: true}, nil).ran(t, "lint", "unit", "build", "e2e")
	c = check(t, repo, planOptions{only: "unit"}, nil)
	c.ran(t, "unit")
	if c.first != "gates: unit - --only: in full, earlier passes not used" {
		t.Errorf("--only: %q", c.first)
	}

	// Another toolchain, or an edit, runs again.
	toolchain = func(string) (string, error) { return "newer", nil }
	check(t, repo, planOptions{}, failIn("lint")).ran(t, "lint", "unit", "build", "e2e")
	toolchain = func(string) (string, error) { return "test", nil }
	writeFile(t, ui, "again\n")
	check(t, repo, planOptions{}, nil).ran(t, "lint", "unit", "build", "e2e")
}

func TestCheckNarrowsFeature(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "web/src/features/audit/AuditScreen.tsx"), "changed\n")
	c := check(t, repo, planOptions{}, nil)
	c.ran(t, "lint", "unit", "build", "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"audit"}) {
		t.Errorf("specs = %v", got)
	}
	if !strings.HasPrefix(c.first, "gates: lint, unit, build, e2e (audit) - only web/src/features/audit changed; origin/main ") {
		t.Errorf("first line: %q", c.first)
	}

	// The narrow pass doesn't satisfy the full run that a red main asks for,
	// while the gates that ran in full stand.
	stubCI(t, "completed", "failure")
	c = check(t, repo, planOptions{}, failIn("e2e", ""))
	c.ran(t, "e2e")
	if got := c.specs(); !slices.Equal(got, []string{everything}) {
		t.Errorf("red main: specs = %v", got)
	}

	// Nor for a branch behind origin/main, though CI there is green.
	stubCI(t, "completed", "success")
	git(t, repo, "stash", "-q")
	commit(t, repo, "web/src/ui/icons.tsx", "theirs\n", "theirs")
	setMain(t, repo)
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	git(t, repo, "stash", "pop", "-q")
	c = check(t, repo, planOptions{}, nil)
	if got := c.specs(); !slices.Equal(got, []string{everything}) || !strings.Contains(c.first, "the branch is 1 commit(s) behind origin/main") {
		t.Errorf("behind: %v, %q", got, c.first)
	}
}

func TestCheckAfterAGateFails(t *testing.T) {
	repo := checkRepo(t)
	ui := filepath.Join(repo, "web/src/ui/icons.tsx")
	writeFile(t, ui, "changed\n")
	c := check(t, repo, planOptions{}, failIn("e2e", "board", "kb"))
	if c.err == nil {
		t.Fatal("want a failure")
	}

	// Nothing changed: only the failed specs run.
	c = check(t, repo, planOptions{}, failIn("e2e", "board", "kb"))
	c.ran(t, "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"board", "kb"}) || !strings.HasSuffix(c.first, "; e2e runs only what failed (board, kb)") {
		t.Errorf("rerun: %v, %q", got, c.first)
	}

	// A fix in one area: the failed specs and that area's. kb still fails.
	writeFile(t, filepath.Join(repo, "web/src/features/audit/AuditScreen.tsx"), "fix\n")
	c = check(t, repo, planOptions{}, failIn("e2e", "kb"))
	c.ran(t, "lint", "unit", "build", "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"audit", "board", "kb"}) || !strings.HasSuffix(c.first, " and what changed since (audit)") {
		t.Errorf("fix: %v, %q", got, c.first)
	}

	// A fix in the spec itself: unit doesn't read it, so its pass stands.
	writeFile(t, filepath.Join(repo, "web/e2e/kb.spec.ts"), "fix\n")
	c = check(t, repo, planOptions{}, nil)
	c.ran(t, "lint", "build", "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"kb"}) || !strings.Contains(c.first, " - unit already passed on this code (") {
		t.Errorf("spec fix: %v, %q", got, c.first)
	}
	// All of the suite has now passed on this code.
	check(t, repo, planOptions{}, nil).ran(t)

	// A fix in shared code runs the whole selection again.
	writeFile(t, ui, "broken\n")
	check(t, repo, planOptions{}, failIn("e2e", "board"))
	writeFile(t, ui, "fixed\n")
	c = check(t, repo, planOptions{}, failIn("e2e", "board", ""))
	if got := c.specs(); !slices.Equal(got, []string{everything}) {
		t.Errorf("shared fix: %v", got)
	}
	// That run broke off (a failure that is no test's): it isn't resumed from.
	writeFile(t, ui, "fixed again\n")
	if got := check(t, repo, planOptions{}, nil).specs(); !slices.Equal(got, []string{everything}) {
		t.Errorf("after a broken run: %v", got)
	}

	// Docs change no gate's input.
	writeFile(t, filepath.Join(repo, "README.md"), "docs\n")
	check(t, repo, planOptions{}, nil).ran(t)

	// A failure in an earlier gate doesn't lose the others.
	writeFile(t, filepath.Join(repo, "internal/issues/issues.go"), "package bad\n")
	check(t, repo, planOptions{}, failIn("unit")).ran(t, "lint", "unit", "build", "e2e")
	c = check(t, repo, planOptions{}, nil)
	c.ran(t, "unit")
}

// A flaky test that isn't quarantined fails e2e, so its spec runs again.
// Quarantining it reruns that spec only; taking an entry off the list later
// makes the pass that relied on it void.
func TestCheckFlakyTest(t *testing.T) {
	repo := checkRepo(t)
	list := filepath.Join(repo, quarantineFile)
	writeFile(t, filepath.Join(repo, "web/src/ui/icons.tsx"), "changed\n")
	flakes := func(gate string) (*summary, error) {
		if gate != "e2e" {
			return nil, nil
		}
		s, err := parsePlaywright([]byte(pwRun("kb.spec.ts", "flaky")), "web/e2e/", "")
		if err == nil {
			s.judge(loadQuarantine(repo), true)
		}
		return s, err
	}
	c := check(t, repo, planOptions{}, flakes)
	if c.err == nil || !strings.Contains(c.out, "FAIL e2e") || !strings.Contains(c.out, "group › moves (flaky: passed on retry, not quarantined)") {
		t.Fatalf("flaky: %v\n%s", c.err, c.out)
	}
	c = check(t, repo, planOptions{}, flakes)
	c.ran(t, "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"kb"}) || c.err == nil {
		t.Errorf("again: %v, %v", got, c.err)
	}

	writeFile(t, list, "FEN-1 web/e2e/kb.spec.ts group › moves\n")
	c = check(t, repo, planOptions{}, flakes)
	c.ran(t, "lint", "unit", "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"kb"}) || c.err != nil {
		t.Errorf("quarantined: %v, %v\n%s", got, c.err, c.out)
	}
	check(t, repo, planOptions{}, nil).ran(t)

	writeFile(t, list, "")
	c = check(t, repo, planOptions{}, nil)
	c.ran(t, "lint", "unit", "e2e")
	if got := c.specs(); !slices.Equal(got, []string{everything}) {
		t.Errorf("entry removed: %v", got)
	}
}

func TestCheckRecordsOnlySteadyCode(t *testing.T) {
	repo := checkRepo(t)
	ui := filepath.Join(repo, "web/src/ui/icons.tsx")
	writeFile(t, ui, "changed\n")
	c := check(t, repo, planOptions{}, func(gate string) (*summary, error) {
		switch gate {
		case "unit":
			writeFile(t, ui, "edited while unit ran\n")
		case "build":
			writeFile(t, filepath.Join(repo, "README.md"), "no gate reads this\n")
		}
		return nil, nil
	})
	if !strings.Contains(c.out, "note: the code changed while unit ran; its result is not recorded\n") || c.err != nil {
		t.Errorf("output: %s", c.out)
	}
	// lint passed on the old code, build on the new; e2e's specs were chosen
	// for the old.
	check(t, repo, planOptions{}, nil).ran(t, "lint", "unit", "e2e")
}

// Finishing a failed run claims the whole suite, so an edit made before e2e
// starts, whose specs it doesn't run, must not be covered by it.
func TestCheckEditedBeforeResumedE2E(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "web/src/ui/icons.tsx"), "changed\n")
	check(t, repo, planOptions{}, failIn("e2e", "board"))
	writeFile(t, filepath.Join(repo, "web/src/features/today/Today.tsx"), "fix\n")
	c := check(t, repo, planOptions{}, func(gate string) (*summary, error) {
		if gate == "lint" {
			writeFile(t, filepath.Join(repo, "web/src/features/audit/AuditScreen.tsx"), "edited\n")
		}
		return nil, nil
	})
	if got := c.specs(); slices.Contains(got, "audit") || slices.Contains(got, everything) {
		t.Fatalf("resumed specs = %v", got)
	}
	c = check(t, repo, planOptions{}, nil)
	if !slices.Contains(c.plan.gates, "e2e") || !slices.Contains(c.specs(), "audit") {
		t.Errorf("next run: %v %v\n%s", c.plan.gates, c.specs(), c.out)
	}
}

// A failure takes back the passes recorded for the same code.
func TestCheckFailureDropsPasses(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "web/src/ui/icons.tsx"), "changed\n")
	check(t, repo, planOptions{}, nil).ran(t, gateNames...)
	check(t, repo, planOptions{all: true}, failIn("e2e", "board"))
	c := check(t, repo, planOptions{}, nil)
	c.ran(t, "e2e")
	if got := c.specs(); !slices.Equal(got, []string{"board"}) {
		t.Errorf("after --all failed: specs = %v", got)
	}
	check(t, repo, planOptions{}, nil).ran(t)
	check(t, repo, planOptions{only: "unit"}, failIn("unit"))
	check(t, repo, planOptions{}, nil).ran(t, "unit")

	// Waiting for the e2e lock was refused: nothing ran, so nothing is lost.
	check(t, repo, planOptions{only: "e2e"}, func(string) (*summary, error) { return nil, errStopped })
	check(t, repo, planOptions{}, nil).ran(t)

	// Also a pass from before a rebase that would still hold.
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "AIO-1: work")
	git(t, repo, "switch", "-q", "-c", "theirs", "origin/main")
	commit(t, repo, "tools/dev/ci.go", "theirs\n", "theirs")
	setMain(t, repo)
	git(t, repo, "switch", "-q", "main")
	git(t, repo, "rebase", "-q", "origin/main")
	check(t, repo, planOptions{only: "unit"}, failIn("unit"))
	check(t, repo, planOptions{}, nil).ran(t, "unit")
}

func TestCheckUnfetchedNeedsEverything(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "web/src/features/audit/AuditScreen.tsx"), "changed\n")
	c := check(t, repo, planOptions{unfetched: true}, nil)
	c.ran(t, gateNames...)
	if got := c.specs(); !slices.Equal(got, []string{everything}) || !strings.Contains(c.first, "origin/main could not be fetched") {
		t.Errorf("%v, %q", got, c.first)
	}
}

// Passes survive a rebase that brings in only docs or dev tool files, with
// green CI on the new origin/main.
func TestCheckAfterRebase(t *testing.T) {
	for _, tc := range []struct {
		name, theirs, ci string
		own              string
		again            []string
	}{
		{name: "docs", theirs: "README.md", ci: "success"},
		{name: "skills", theirs: ".agents/skills/x/SKILL.md", ci: "success"},
		{name: "dev tool", theirs: "tools/dev/ci.go", ci: "success"},
		{name: "Go lint rules", theirs: ".golangci.yml", ci: "success", again: []string{"lint"}},
		{name: "Go lint filter", theirs: "tools/dev/golint.go", ci: "success", again: []string{"lint"}},
		{name: "dev tool, main red", theirs: "tools/dev/ci.go", ci: "failure", again: gateNames},
		{name: "a gate runner", theirs: "tools/dev/check.go", ci: "success", again: gateNames},
		{name: "the quarantine list", theirs: ".flaky-quarantine.txt", ci: "success", again: gateNames},
		{name: "code", theirs: "internal/issues/issues.go", ci: "success", again: gateNames},
		{name: "a spec", theirs: "web/e2e/board.spec.ts", ci: "success", again: gateNames},
		{name: "dev tool on both sides", theirs: "tools/dev/ci.go", own: "tools/dev/merge.go", ci: "success", again: []string{"lint", "unit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := checkRepo(t)
			writeFile(t, filepath.Join(repo, "web/src/ui/icons.tsx"), "mine\n")
			if tc.own != "" {
				writeFile(t, filepath.Join(repo, tc.own), "package main // mine\n")
			}
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-q", "-m", "AIO-1: work")
			check(t, repo, planOptions{}, nil).ran(t, gateNames...)

			git(t, repo, "switch", "-q", "-c", "theirs", "origin/main")
			commit(t, repo, tc.theirs, "theirs\n", "theirs")
			setMain(t, repo)
			git(t, repo, "switch", "-q", "main")
			git(t, repo, "rebase", "-q", "origin/main")
			stubCI(t, "completed", tc.ci)
			check(t, repo, planOptions{}, failIn("lint")).ran(t, tc.again...)
		})
	}
}

func TestCoverage(t *testing.T) {
	all := []string{everything}
	full := coverage{Areas: all, Specs: all, Projects: all}
	narrow := coverage{Areas: all, Specs: []string{"today.spec.ts"}, Projects: narrowProjects}
	windows := fullCoverage("windows", "e2e")
	goTasks := coverage{Areas: []string{"go", "docs"}, Specs: all, Projects: all}
	for _, tc := range []struct {
		name       string
		have, need coverage
		want       bool
	}{
		{"full for full", full, full, true},
		{"full for narrow", full, narrow, true},
		{"narrow for full", narrow, full, false},
		{"narrow for the same", narrow, narrow, true},
		{"narrow for more specs", narrow, coverage{all, []string{"kb.spec.ts", "today.spec.ts"}, narrowProjects}, false},
		{"narrow for more browsers", narrow, coverage{all, []string{"today.spec.ts"}, []string{"desktop", "firefox"}}, false},
		{"Windows' full for its full", windows, windows, true},
		{"Windows' full for every browser", windows, full, false},
		{"Go lint for all of lint", goTasks, full, false},
		{"Go lint for docs lint", goTasks, coverage{[]string{"docs"}, all, all}, true},
		{"a record without a coverage", coverage{}, narrow, false},
		{"an empty need", narrow, coverage{}, false},
	} {
		if got := tc.have.covers(tc.need); got != tc.want {
			t.Errorf("%s = %t", tc.name, got)
		}
	}
}

// A dev tool change passes lint and unit for its own tasks only.
func TestNarrowLintDoesNotCoverWeb(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "tools/dev/ci.go"), "package main // edited\n")
	check(t, repo, planOptions{}, nil).ran(t, "lint", "unit")
	check(t, repo, planOptions{}, nil).ran(t)
	stubCI(t, "completed", "failure")
	check(t, repo, planOptions{}, nil).ran(t, gateNames...)
}

func TestGateInputs(t *testing.T) {
	for _, tc := range []struct {
		path  string
		gates []string
	}{
		{"README.md", nil},
		{".agents/skills/x/SKILL.md", []string{"lint"}},
		{"tools/dev/ci.go", []string{"lint", "unit"}},
		{".golangci.yml", []string{"lint", "unit"}},
		{".flaky-quarantine.txt", []string{"lint", "unit", "e2e"}},
		{"tools/dev/check.go", gateNames},
		{"web/e2e/kb.spec.ts", []string{"lint", "build", "e2e"}},
		{"web/package-lock.json", gateNames},
		{"web/playwright.config.ts", gateNames},
		{"web/.nvmrc", gateNames},
		{"testdata/corpus/a.md", gateNames},
		{"some/new/file.txt", gateNames},
	} {
		for _, g := range gateNames {
			before := gateKey(g, "t", map[string]string{tc.path: "1"})
			changed := gateKey(g, "t", map[string]string{tc.path: "2"}) != before
			if changed != slices.Contains(tc.gates, g) {
				t.Errorf("%s changes %s: %t", tc.path, g, changed)
			}
		}
	}
	// A new or removed spec does concern the unit gate: narrow_test.go lists them.
	if gateKey("unit", "t", nil) == gateKey("unit", "t", map[string]string{"web/e2e/new.spec.ts": "1"}) {
		t.Error("a new spec must change the unit gate's key")
	}
}

func TestPassRecords(t *testing.T) {
	dir := t.TempDir()
	narrow := coverage{Areas: []string{everything}, Specs: []string{"kb.spec.ts"}, Projects: narrowProjects}
	full := fullCoverage(runtime.GOOS, "e2e")
	now := time.Now()
	for i, c := range []coverage{full, narrow} { // the narrow one is newer
		if err := savePass(dir, gatePass{Gate: "e2e", Key: "k", Cover: c, At: now.Add(time.Duration(i) * time.Second)}); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "e2e-bad.json"), "{")
	writeFile(t, filepath.Join(dir, "e2e-old.json"), `{"version":0,"gate":"e2e","key":"k","cover":{"areas":["*"],"specs":["*"],"projects":["*"]}}`)
	got := loadPasses(dir, "e2e")
	if len(got) != 2 || !got[0].Cover.covers(narrow) || got[0].Cover.covers(full) || !got[1].Cover.covers(full) {
		t.Errorf("records = %+v", got)
	}
	if err := prunePasses(dir, now.Add(passMaxAge+time.Hour)); err != nil || len(loadPasses(dir, "e2e")) != 0 {
		t.Errorf("old records kept, %v", err)
	}
}

// dev ship reuses what dev check passed, and keeps the web build that passed
// for the commit it ships, also when only docs were edited after the build.
func TestShipReusesPasses(t *testing.T) {
	repo := checkRepo(t)
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	git(t, repo, "remote", "add", "origin", origin)
	git(t, repo, "push", "-q", "origin", "main")

	writeFile(t, filepath.Join(repo, "web/src/ui/icons.tsx"), "mine\n")
	writeFile(t, filepath.Join(webDist(repo), "index.html"), "built\n")
	writeFile(t, filepath.Join(repo, ".git/info/exclude"), "/internal/adapter/http/dist/\n")
	check(t, repo, planOptions{}, func(gate string) (*summary, error) {
		if gate == "build" {
			tree, err := treeHash(repo)
			if err != nil {
				return nil, err
			}
			return nil, keepTreeWebBuild(repo, tree)
		}
		return nil, nil
	})
	writeFile(t, filepath.Join(repo, "README.md"), "edited after the build\n")

	var out bytes.Buffer
	var plan checkPlan
	err := ship(repo, shipOptions{message: "AIO-1: work\n\nClaude:windows-devbox"}, func() error {
		var err error
		if plan, err = planCheck(repo, planOptions{}, &out); err != nil {
			return err
		}
		if err := runPlan(repo, plan, checkOptions{command: "dev ship"}, &out); err != nil {
			return err
		}
		return keepShippedBuild(repo, plan)
	}, &out)
	if err != nil || len(plan.gates) != 0 {
		t.Fatalf("ship ran %v, %v\n%s", plan.gates, err, out.String())
	}
	head := git(t, repo, "rev-parse", "HEAD")
	if git(t, "", "--git-dir", origin, "rev-parse", "main") != head {
		t.Error("nothing was pushed")
	}
	cache, _ := webCacheDir()
	if _, ok := cachedWebBuild(cache, head); !ok {
		t.Error("the web build was not kept for the commit")
	}

	// A commit made after the gates began is not the code they built.
	commit(t, repo, "README.md", "later\n", "later")
	if err := keepShippedBuild(repo, plan); err != nil {
		t.Error(err)
	}
	if _, ok := cachedWebBuild(cache, git(t, repo, "rev-parse", "HEAD")); ok {
		t.Error("the web build was kept for a commit it was not made from")
	}
}
