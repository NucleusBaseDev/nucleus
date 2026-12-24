package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH answers gh from testdata/ci: a failed run (49007219075) with a
// failing Go job and a failing e2e job, recorded in the shape gh prints
// them (the job logs, the run's JSON and the artifacts' files; runner paths
// only, no local ones).
type fakeGH struct {
	t         *testing.T
	calls     []string
	downloads int
}

func (f *fakeGH) gh(_ string, args ...string) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	read := func(name string) string {
		raw, err := os.ReadFile(filepath.Join("testdata", "ci", name))
		if err != nil {
			f.t.Fatal(err)
		}
		return string(raw)
	}
	switch {
	case len(args) >= 3 && args[0] == "run" && args[1] == "list":
		return `[{"databaseId":49007219075}]`, nil
	case len(args) >= 3 && args[1] == "view" && args[2] == "49007219075":
		return read("run.json"), nil
	case len(args) >= 4 && args[1] == "view" && args[3] == "103":
		return read("dev-tool.log"), nil
	case len(args) >= 4 && args[1] == "view" && args[3] == "104":
		return "e2e (chromium)\tPlaywright\t2026-12-12T10:21:00.0Z   1 failed\n", nil
	case len(args) == 7 && args[1] == "download":
		f.downloads++
		src := filepath.Join("testdata", "ci", args[4])
		if _, err := os.Stat(src); err != nil {
			return "", errors.New("no artifact matches any of the names provided")
		}
		return "", copyTree(src, args[6])
	}
	return "", errors.New("unexpected gh call: " + strings.Join(args, " "))
}

func stubGH(t *testing.T) (*fakeGH, ciRun) {
	f := &fakeGH{t: t}
	old := gh
	gh = f.gh
	t.Cleanup(func() { gh = old })
	var run ciRun
	raw, _ := os.ReadFile(filepath.Join("testdata", "ci", "run.json"))
	if err := json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	return f, run
}

// AIO-18: dev ci lists each failing test, numbered across the run: the e2e
// test from the JSON report artifact (project, spec:line, title, attempts,
// first error) and the Go tests from the job's log with their assertions.
func TestCIReportFailingTests(t *testing.T) {
	f, run := stubGH(t)
	var out strings.Builder
	err := reportRun(t.TempDir(), run, &out)
	if err == nil || err.Error() != "CI failure" {
		t.Errorf("err = %v", err)
	}
	want := `ci: failure, run 49007219075: 3 of 5 jobs passed
  ✗ dev tool (ubuntu-latest): failure after 2m
    1. github.com/NucleusBaseDev/nucleus/tools/dev TestParallel
       dev_test.go:260: parallel output:
    2. github.com/NucleusBaseDev/nucleus/tools/dev TestUseAccount/explicit_token
       config_test.go:41: GH_TOKEN = "x", want unchanged
  ✗ e2e (chromium): failure after 16m
    3. [desktop] web/e2e/trash.spec.ts:62 restores an item (2 attempts)
       Error: locator.click: Timeout 15000ms exceeded.
  in full: dev ci log --run 49007219075 --failure N; e2e traces: dev ci trace --run 49007219075 --failure N
`
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "--job 104") {
			t.Errorf("read the e2e job's log although its JSON report was there: %q", c)
		}
	}
}

// Without the JSON report (a job that failed before the tests ran), a job
// falls back to the log lines that say what failed.
func TestCIReportWithoutArtifact(t *testing.T) {
	_, run := stubGH(t)
	run.Jobs[3].Name = "e2e (webkit)" // no playwright-json-webkit artifact
	var out strings.Builder
	_ = reportRun(t.TempDir(), run, &out)
	if !strings.Contains(out.String(), "  ✗ e2e (webkit): failure after 16m\n"+
		"    | JSON report not available (no playwright-json-webkit artifact); the log's failing lines:\n"+
		"    | 1 failed\n") {
		t.Errorf("output:\n%s", out.String())
	}
}

// A corrupt e2e.json is reported as such, the job's log is read for its
// failing lines (never as go test output), and dev ci trace says why it has
// nothing to trace.
func TestCIReportCorruptJSON(t *testing.T) {
	_, run := stubGH(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "test-results", "ci", "49007219075", "attempt-1", "playwright-json-chromium", "e2e.json"), "{not json")
	var out strings.Builder
	_ = reportRun(root, run, &out)
	if !strings.Contains(out.String(), "  ✗ e2e (chromium): failure after 16m\n"+
		"    | JSON report not available (e2e.json unreadable: playwright report: ") ||
		!strings.Contains(out.String(), "    | 1 failed\n") {
		t.Errorf("output:\n%s", out.String())
	}
	err := traceFailure(root, run, 3, &out)
	if err == nil || !strings.Contains(err.Error(), "e2e (chromium): JSON report not available") {
		t.Errorf("trace: %v", err)
	}
}

// --failure takes 1 or more.
func TestCIFailureFlag(t *testing.T) {
	for _, args := range [][]string{{"--failure", "0"}, {"--failure", "-2"}} {
		var ue usageError
		if err := cmdCIFailure("log", args, io.Discard); !errors.As(err, &ue) || ue.msg != "--failure must be 1 or more" {
			t.Errorf("%q: %v", args, err)
		}
	}
	var ue usageError
	if err := cmdCIFailure("trace", nil, io.Discard); !errors.As(err, &ue) || ue.msg != "want --failure N" {
		t.Errorf("trace without --failure: %v", err)
	}
}

// go test's output: a parent with only failing subtests is left out, a
// bare t.Fail() leaf (no lines of its own) is kept, and a panic with its
// stack goes to the test that panicked.
func TestParseGoLogBlocks(t *testing.T) {
	log := "--- FAIL: TestParent (0.00s)\n" +
		"    --- FAIL: TestParent/bare (0.00s)\n" +
		"    --- FAIL: TestParent/said (0.00s)\n" +
		"        x_test.go:9: wrong\n" +
		"--- FAIL: TestLeaf (0.00s)\n" +
		"--- FAIL: TestBoom (0.00s)\n" +
		"panic: runtime error: index out of range [recovered]\n" +
		"\tpanic: runtime error: index out of range\n" +
		"goroutine 7 [running]:\n" +
		"example.com/p.TestBoom(0xc000)\n" +
		"\t/w/p/x_test.go:20 +0x1d\n" +
		"FAIL\texample.com/p\t0.01s\n"
	fs := parseGoLog(log)
	var titles []string
	for _, f := range fs {
		titles = append(titles, f.Title)
	}
	want := "example.com/p TestParent/bare|example.com/p TestParent/said|example.com/p TestLeaf|example.com/p TestBoom"
	if strings.Join(titles, "|") != want {
		t.Fatalf("titles = %q", titles)
	}
	boom := fs[3].Detail
	for _, s := range []string{"panic: runtime error: index out of range [recovered]", "goroutine 7 [running]:", "/w/p/x_test.go:20", "FAIL example.com/p"} {
		if !strings.Contains(boom, s) {
			t.Errorf("TestBoom lacks %q:\n%s", s, boom)
		}
	}
	if strings.Contains(fs[2].Detail, "panic") {
		t.Errorf("TestLeaf got the panic:\n%s", fs[2].Detail)
	}
}

// A race report is printed before the test it fails, and ends up in it.
func TestParseGoLogRace(t *testing.T) {
	log := "==================\n" +
		"WARNING: DATA RACE\n" +
		"Write at 0x00c000 by goroutine 8:\n" +
		"  example.com/p.bump()\n" +
		"      /w/p/x.go:12 +0x1d\n" +
		"==================\n" +
		"--- FAIL: TestOther (0.00s)\n" +
		"    x_test.go:9: wrong\n" +
		"--- FAIL: TestRacy (0.00s)\n" +
		"    testing.go:1490: race detected during execution of test\n" +
		"FAIL\n" +
		"FAIL\texample.com/p\t0.01s\n"
	fs := parseGoLog(log)
	if len(fs) != 2 || fs[1].Title != "example.com/p TestRacy" {
		t.Fatalf("failures = %+v", fs)
	}
	if !strings.Contains(fs[1].Detail, "WARNING: DATA RACE") || !strings.Contains(fs[1].Detail, "/w/p/x.go:12") {
		t.Errorf("TestRacy lacks its race:\n%s", fs[1].Detail)
	}
	if strings.Contains(fs[0].Detail, "DATA RACE") {
		t.Errorf("TestOther got the race:\n%s", fs[0].Detail)
	}
}

// A race that no test failed for is a failure of its own package, and isn't
// given to the next package's test.
func TestParseGoLogRaceOutsideTests(t *testing.T) {
	race := func(file string) string {
		return "==================\nWARNING: DATA RACE\n      /w/" + file + ":12 +0x1d\n==================\n"
	}
	log := "--- FAIL: TestOther (0.00s)\n" +
		"    x_test.go:9: wrong\n" +
		race("p/x.go") +
		"testing: race detected outside of test execution\n" +
		"FAIL\n" +
		"FAIL\texample.com/p\t0.01s\n" +
		race("q/y.go") +
		"--- FAIL: TestRacy (0.00s)\n" +
		"    testing.go:1490: race detected during execution of test\n" +
		"FAIL\n" +
		"FAIL\texample.com/q\t0.01s\n"
	fs := parseGoLog(log)
	if len(fs) != 3 || fs[1].Title != "example.com/p data-race" || fs[2].Title != "example.com/q TestRacy" {
		t.Fatalf("failures = %+v", fs)
	}
	if !strings.Contains(fs[1].Detail, "/w/p/x.go:12") {
		t.Errorf("the race outside a test is lost:\n%s", fs[1].Detail)
	}
	if strings.Contains(fs[2].Detail, "/w/p/x.go:12") || !strings.Contains(fs[2].Detail, "/w/q/y.go:12") {
		t.Errorf("TestRacy has the wrong race:\n%s", fs[2].Detail)
	}
}

// The failing step is the errored action that started last; a log only
// breaks a tie between actions that started together.
func TestFailingStep(t *testing.T) {
	early := &traceAction{name: "locator.click", start: 1, logs: []string{"waiting"}, err: "caught", done: true, order: 0}
	late := &traceAction{name: "expect.toHaveText", start: 5, err: "Error: wrong text", done: true, order: 1}
	unfinished := &traceAction{name: "page.goto", start: 9, order: 2}
	if got := failingStep([]*traceAction{early, late, unfinished}); got != late {
		t.Errorf("got %s, want the last errored action", got.name)
	}
	runner := &traceAction{name: "Click", start: 5, err: "Error: x", done: true, order: 3}
	browser := &traceAction{name: "locator.click", start: 5, logs: []string{"waiting"}, err: "Error: x", done: true, order: 2}
	if got := failingStep([]*traceAction{browser, runner}); got != browser {
		t.Errorf("tie: got %s, want the action with a log", got.name)
	}
	if got := failingStep([]*traceAction{unfinished}); got != unfinished {
		t.Errorf("no error: got %v, want the unfinished action", got)
	}
}

func TestInside(t *testing.T) {
	dir := filepath.Join("a", "b")
	for p, want := range map[string]bool{
		filepath.Join(dir, "c", "d"):          true,
		filepath.Join(dir, "..", "x"):         false,
		filepath.Join(dir, "..", "..", "..x"): false,
		filepath.Join(dir, "..x"):             true,
	} {
		if inside(dir, p) != want {
			t.Errorf("inside(%s, %s) != %v", dir, p, want)
		}
	}
}

// A passing run prints its one line, as before.
func TestCIReportPassing(t *testing.T) {
	f, run := stubGH(t)
	run.Conclusion = "success"
	for i := range run.Jobs {
		run.Jobs[i].Conclusion = "success"
	}
	var out strings.Builder
	if err := reportRun(t.TempDir(), run, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "ci: success, run 49007219075: 5 of 5 jobs passed\n" || len(f.calls) != 0 {
		t.Errorf("output %q, gh calls %q", out.String(), f.calls)
	}
}

// dev ci --commit names a commit other than HEAD, from a dirty checkout that
// is behind it (AIO-68).
func TestCICommit(t *testing.T) {
	remote := gitRepo(t)
	commit(t, remote, "base", "base", "Base")
	local := filepath.Join(t.TempDir(), "local")
	git(t, "", "clone", "-q", remote, local)
	old := git(t, local, "rev-parse", "HEAD")
	commit(t, remote, "next", "next", "Next")
	target := git(t, remote, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(local, "base"), "dirty")
	for ref, want := range map[string]string{"": old, "origin/main": target, target[:7]: target} {
		if ref == target[:7] {
			git(t, local, "fetch", "-q", "origin")
		}
		if got, err := ciCommit(local, ref, io.Discard); err != nil || got != want {
			t.Errorf("--commit %q = %s, %v; want %s", ref, got, err, want)
		}
	}
	var usage usageError
	if _, err := ciCommit(local, "nosuch", io.Discard); !errors.As(err, &usage) || !strings.Contains(err.Error(), "--commit nosuch") {
		t.Errorf("unknown commit: %v", err)
	}
}

// dev ci log lists the failures and prints one in full: a Go test's output
// with its assertion, or each attempt's error and call log.
func TestCILog(t *testing.T) {
	f, run := stubGH(t)
	root := t.TempDir()
	var out strings.Builder
	if err := printCIFailures(root, run, 0, &out); err != nil {
		t.Fatal(err)
	}
	want := "dev tool (ubuntu-latest):\n" +
		"  1. github.com/NucleusBaseDev/nucleus/tools/dev TestParallel\n" +
		"  2. github.com/NucleusBaseDev/nucleus/tools/dev TestUseAccount/explicit_token\n" +
		"e2e (chromium):\n" +
		"  3. [desktop] web/e2e/trash.spec.ts:62 restores an item (2 attempts)\n"
	if out.String() != want {
		t.Errorf("list:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()
	if err := printCIFailures(root, run, 1, &out); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"job: dev tool (ubuntu-latest), run 49007219075", "--- FAIL: TestParallel (0.04s)", "dev_test.go:260: parallel output:", `want "gate runs: none"`, "FAIL github.com/NucleusBaseDev/nucleus/tools/dev"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("failure 1 lacks %q:\n%s", s, out.String())
		}
	}
	if strings.Contains(out.String(), "config_test.go") {
		t.Errorf("failure 1 holds another test's lines:\n%s", out.String())
	}

	out.Reset()
	if err := printCIFailures(root, run, 3, &out); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"--- attempt 1 (failed)", "--- attempt 2 (failed)", "Call log:", "element is not stable",
		"error context: test-results/playwright/trash-restores-an-item-desktop-retry1/error-context.md"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("failure 3 lacks %q:\n%s", s, out.String())
		}
	}
	if f.downloads != 1 {
		t.Errorf("JSON report downloaded %d times, want once (then reused)", f.downloads)
	}

	var ue usageError
	if err := printCIFailures(root, run, 4, &out); !errors.As(err, &ue) || ue.msg != "--failure must be 1 to 3" {
		t.Errorf("--failure 4: %v", err)
	}
}

// --run reads any run, another branch's included; without it, HEAD's.
func TestCIRunFor(t *testing.T) {
	f, _ := stubGH(t)
	run, err := runFor("", 49007219075)
	if err != nil || run.ID != 49007219075 || len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], "run view 49007219075 ") {
		t.Errorf("run %d, err %v, calls %q", run.ID, err, f.calls)
	}
}

// dev ci trace saves the failing test's error contexts and trace under
// test-results/ci/<run>/ and prints the failing step's action log.
func TestCITrace(t *testing.T) {
	_, run := stubGH(t)
	root := t.TempDir()
	var out strings.Builder
	if err := traceFailure(root, run, 3, &out); err != nil {
		t.Fatal(err)
	}
	dir := "test-results/ci/49007219075/attempt-1/playwright-report-chromium/test-results/playwright/"
	want := "3. [desktop] web/e2e/trash.spec.ts:62 restores an item (2 attempts)\n" +
		"error context: " + dir + "trash-restores-an-item-desktop/error-context.md\n" +
		"trace: " + dir + "trash-restores-an-item-desktop-retry1/trace.zip\n" +
		"  failing step: locator.click(internal:role=button[name=\"Restore\"i])\n" +
		"    waiting for getByRole('button', { name: 'Restore' })\n" +
		"    locator resolved to <button class=\"restore\">Restore</button>\n" +
		"    attempting click action\n" +
		"    element is not stable\n" +
		"    element was detached from the DOM, retrying\n" +
		"  error: TimeoutError: Timeout 15000ms exceeded.\n" +
		"error context: " + dir + "trash-restores-an-item-desktop-retry1/error-context.md\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir), "trash-restores-an-item-desktop-retry1", "trace.zip")); err != nil {
		t.Error(err)
	}
	var ue usageError
	if err := traceFailure(root, run, 1, &out); !errors.As(err, &ue) || !strings.Contains(ue.msg, "not an e2e test") {
		t.Errorf("trace of a Go failure: %v", err)
	}
}

// A test that timed out mid-action has no error on the action: the trace's
// unfinished step is the one shown.
func TestTraceUnfinishedStep(t *testing.T) {
	actions, err := readTrace(strings.NewReader(
		`{"type":"before","callId":"call@1","startTime":1,"apiName":"page.goto","params":{"url":"/"}}` + "\n" +
			`{"type":"after","callId":"call@1","endTime":2}` + "\n" +
			`{"type":"before","callId":"call@2","startTime":3,"class":"Frame","method":"fill","params":{"selector":"#title"}}` + "\n" +
			`{"type":"log","callId":"call@2","time":4,"message":"waiting for locator('#title')"}` + "\n"))
	if err != nil || len(actions) != 2 {
		t.Fatalf("actions %v, err %v", actions, err)
	}
	if got := strings.Join(actions[1].lines(), "|"); got != "unfinished step: Frame.fill(#title)|  waiting for locator('#title')" {
		t.Errorf("lines = %q", got)
	}
}
