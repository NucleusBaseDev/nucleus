package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// testdata/playwright.json is a real report: one pass, one failure (with a
// retry), one flaky test and one skipped test.
func TestParsePlaywright(t *testing.T) {
	s, err := parsePlaywright(readTestdata(t, "playwright.json"), "web/e2e/", "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if s.counts != "e2e: 1 passed, 1 failed, 1 flaky, 1 skipped" {
		t.Errorf("counts = %q", s.counts)
	}
	if len(s.failures) != 1 {
		t.Fatalf("failures = %+v", s.failures)
	}
	f := s.failures[0]
	if f.Title != "[desktop] web/e2e/sample.spec.ts:4 group › fails" {
		t.Errorf("title = %q", f.Title)
	}
	brief := strings.Join(f.Brief, "\n")
	if !strings.HasPrefix(brief, "Error: expect(received).toBe(expected)") || strings.Contains(brief, "\x1b[") ||
		!strings.Contains(brief, "context: test-results/playwright/") || len(f.Brief) > briefLines+1 {
		t.Errorf("brief:\n%s", brief)
	}
	if !strings.Contains(f.Detail, "--- attempt 2 (failed)") || strings.Contains(f.Detail, "trace.zip") {
		t.Errorf("detail:\n%s", f.Detail)
	}
	checkFlaky(t, s)
	if _, err := parsePlaywright([]byte("not json"), "", ""); err == nil {
		t.Error("bad report: want an error")
	}
}

// checkFlaky checks the sample report's flaky test.
func checkFlaky(t *testing.T, s *summary) {
	t.Helper()
	if len(s.warnings) != 1 || s.warnings[0] != "flaky (passed on retry): [desktop] web/e2e/sample.spec.ts:5 group › flaky" {
		t.Errorf("warnings = %q", s.warnings)
	}
	if len(s.flaky) != 1 || s.flaky[0].Title != "[desktop] web/e2e/sample.spec.ts:5 group › flaky" ||
		s.flaky[0].run.spec != "sample.spec.ts" || s.flaky[0].run.project != "desktop" || s.flaky[0].run.name != "group › flaky" ||
		!strings.Contains(s.flaky[0].Detail, "--- attempt 1 (failed)") || s.flaky[0].name != "desktop-sample.spec.ts-5" ||
		!slices.Equal(s.flaky[0].Attachments, []string{
			"/repo/test-results/playwright/sample-group-flaky-desktop/error-context.md",
			"/repo/test-results/playwright/sample-group-flaky-desktop/trace.zip"}) {
		t.Errorf("flaky = %+v", s.flaky)
	}
}

// testdata/gotest.json is real `go test -json` output: a passing, a failing
// and a skipped test, and a package that doesn't build.
func TestParseGoTest(t *testing.T) {
	s, err := parseGoTest(readTestdata(t, "gotest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.counts != "go: 1 passed, 2 failed, 1 skipped" {
		t.Errorf("counts = %q", s.counts)
	}
	if len(s.failures) != 2 {
		t.Fatalf("failures = %+v", s.failures)
	}
	var titles, briefs []string
	for _, f := range s.failures {
		titles = append(titles, f.Title)
		briefs = append(briefs, strings.Join(f.Brief, "|"))
	}
	if titles[0] != "example.com/gofail/broken (package)" || briefs[0] != "# example.com/gofail/broken [example.com/gofail/broken.test]|broken/b.go:3:12: undefined: undefined" {
		t.Errorf("build failure: %q %q", titles[0], briefs[0])
	}
	if titles[1] != "example.com/gofail TestBad" || briefs[1] != "a_test.go:8: context line|a_test.go:9: got 1, want 2" {
		t.Errorf("test failure: %q %q", titles[1], briefs[1])
	}
}

func TestParseVitest(t *testing.T) {
	raw := []byte(`{"numPassedTests":3,"numFailedTests":1,"numPendingTests":1,"numTodoTests":0,"testResults":[
	 {"name":"/x/web/src/a.test.ts","status":"failed","message":"","assertionResults":[
	  {"fullName":"a works","status":"passed","failureMessages":[]},
	  {"fullName":"a breaks","status":"failed","failureMessages":["AssertionError: expected 1 to be 2\n    at a.test.ts:5:3"]}]},
	 {"name":"/x/web/src/b.test.ts","status":"failed","message":"Failed to load ./missing","assertionResults":[]}]}`)
	s, err := parseVitest(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.counts != "vitest: 3 passed, 1 failed, 1 skipped" || len(s.failures) != 2 {
		t.Fatalf("summary = %+v", s)
	}
	if s.failures[0].Title != "web/src/a.test.ts › a breaks" || s.failures[0].Brief[0] != "AssertionError: expected 1 to be 2" {
		t.Errorf("assertion failure = %+v", s.failures[0])
	}
	if s.failures[1].Title != "web/src/b.test.ts (file)" {
		t.Errorf("file failure = %+v", s.failures[1])
	}
}

func TestParseProblems(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("src/a.ts(3,1): error TS2304: Cannot find name 'x'.\nsrc/b.css:2:1: Unexpected empty block [block-no-empty]\n\n2 problems\n")
	for i := 0; i < 25; i++ {
		raw.WriteString("src/c.tsx:9:1: `debugger` statement is not allowed [Error/eslint(no-debugger)]\n")
	}
	s := parseProblems("lint", []byte(raw.String()))
	if s.counts != "lint: 27 problem(s) in 3 file(s)" {
		t.Errorf("counts = %q", s.counts)
	}
	shown := 0
	for _, f := range s.failures {
		shown += len(f.Brief)
	}
	if shown != maxProblems || s.failures[0].Title != "src/a.ts" || len(s.warnings) != 1 || s.warnings[0] != "+7 more problem(s): see the log" {
		t.Errorf("summary = %+v", s)
	}
	if parseProblems("lint", []byte("go: updates to go.mod needed\n")) != nil {
		t.Error("no file:line lines: want nil, so the tail is shown")
	}
}

func TestUseAccount(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	setenv := func(k, v string) error { env[k] = v; return nil }
	asked := ""
	token := func(u string) (string, error) {
		asked = u
		if u == "me" {
			return "tok", nil
		}
		return "", errors.New("no token")
	}
	if err := useAccount("", getenv, setenv, token); err != nil || asked != "" || env["GH_TOKEN"] != "" {
		t.Errorf("unset: asked %q, env %v, err %v", asked, env, err)
	}
	if err := useAccount("me", getenv, setenv, token); err != nil || env["GH_TOKEN"] != "tok" {
		t.Errorf("set: env %v, err %v", env, err)
	}
	asked = ""
	if err := useAccount("me", getenv, setenv, token); err != nil || asked != "" {
		t.Errorf("GH_TOKEN already set: asked %q, err %v", asked, err)
	}
	delete(env, "GH_TOKEN")
	err := useAccount("other", getenv, setenv, token)
	var usage usageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), "gh auth login") || env["GH_TOKEN"] != "" {
		t.Errorf("not signed in: %v, env %v", err, env)
	}
}

func TestParseMixed(t *testing.T) {
	fs := newFlags("e2e", "", io.Discard)
	project := fs.String("project", "", "")
	repeat := fs.Int("repeat", 0, "")
	specs, err := parseMixed(fs, []string{"a.spec.ts:4", "--project", "firefox", "b.spec.ts", "--repeat", "3"})
	if err != nil || strings.Join(specs, ",") != "a.spec.ts:4,b.spec.ts" || *project != "firefox" || *repeat != 3 {
		t.Errorf("specs %q project %q repeat %d err %v", specs, *project, *repeat, err)
	}
}

func TestMergeAndClip(t *testing.T) {
	got := merge([]failure{{Title: "a", Detail: "1"}, {Title: "b"}, {Title: "a", Detail: "2"}})
	if len(got) != 2 || got[0].Title != "a (failed 2 times)" || got[0].Detail != "1\n2" {
		t.Errorf("merge = %+v", got)
	}
	if c := clip(strings.Repeat("x", 300)); len([]rune(c)) != maxLine+1 {
		t.Errorf("clip length = %d", len([]rune(c)))
	}
}

func TestRunCheckSummaries(t *testing.T) {
	root := t.TempDir()
	report := func(s *summary) func(string, []byte) (*summary, error) {
		return func(string, []byte) (*summary, error) { return s, nil }
	}
	tasks := map[string][]task{
		"unit": {{label: "go test", run: func(string, io.Writer) error { return nil },
			report: report(&summary{counts: "go: 5 passed"})}},
		"e2e": {{label: "playwright", run: func(_ string, w io.Writer) error { io.WriteString(w, "noise\n"); return errors.New("exit status 1") },
			report: report(&summary{counts: "e2e: 3 passed, 1 failed", warnings: []string{"flaky (passed on retry): [webkit] x"},
				failures: []failure{{Title: "[firefox] web/e2e/a.spec.ts:4 t", Brief: []string{"Error: boom"}, Detail: "full boom"}}})}},
	}
	var out bytes.Buffer
	logDir := filepath.Join(root, "logs")
	err := runCheck(root, tasks, checkOptions{gates: []string{"unit", "e2e"}, tail: 5, logDir: logDir}, &out)
	if err == nil {
		t.Fatal("want a failure")
	}
	want := []string{
		"FAIL e2e ",
		"  1. [firefox] web/e2e/a.spec.ts:4 t",
		"--- 1. [firefox] web/e2e/a.spec.ts:4 t",
		"full boom",
		"WARN e2e: flaky (passed on retry): [webkit] x",
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != len(want) {
		t.Fatalf("output:\n%s", out.String())
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w) {
			t.Errorf("line %d = %q, want prefix %q", i, lines[i], w)
		}
	}
	if !strings.Contains(lines[0], "e2e: 3 passed, 1 failed  log: logs/e2e.log") || strings.Contains(out.String(), "noise") || strings.Contains(out.String(), "PASS unit") {
		t.Errorf("output:\n%s", out.String())
	}

	var logOut bytes.Buffer
	if err := printFailures(logDir, "e2e", 1, &logOut); err != nil || logOut.String() != "1. [firefox] web/e2e/a.spec.ts:4 t\nfull boom\n" {
		t.Errorf("dev log --failure 1 = %q, %v", logOut.String(), err)
	}
	if err := printFailures(logDir, "e2e", 2, &logOut); err == nil {
		t.Error("--failure 2 of 1: want an error")
	}

	// Warnings only: the gate passes with them, and the old failures go.
	tasks["e2e"][0].run = func(string, io.Writer) error { return nil }
	out.Reset()
	if err := runCheck(root, tasks, checkOptions{gates: []string{"e2e"}, tail: 5, logDir: logDir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "check: ok (gates: e2e) with 1 warning(s)\n") {
		t.Errorf("output:\n%s", out.String())
	}
	logOut.Reset()
	if err := printFailures(logDir, "e2e", 0, &logOut); err != nil || !strings.HasPrefix(logOut.String(), "no failures recorded for e2e") {
		t.Errorf("after a pass: %q, %v", logOut.String(), err)
	}
}

func TestDescribeRun(t *testing.T) {
	at := func(m int) time.Time { return time.Date(2026, 12, 8, 15, m, 0, 0, time.UTC) }
	run := ciRun{ID: 7, HeadSHA: "8bcb7e8aa", Status: "completed", Conclusion: "failure", Jobs: []ciJob{
		{ID: 1, Name: "check", Status: "completed", Conclusion: "success", StartedAt: at(0), CompletedAt: at(1)},
		{ID: 2, Name: "e2e (webkit)", Status: "completed", Conclusion: "cancelled", StartedAt: at(0), CompletedAt: at(30)},
		{ID: 3, Name: "e2e (firefox)", Status: "completed", Conclusion: "failure", StartedAt: at(0), CompletedAt: at(6)},
	}}
	got := describeRun(run, map[string]int{"e2e (webkit)": 7}, map[int64]jobReport{3: {lines: []string{"1 failed"}}})
	want := []string{
		"ci: failure, run 7: 1 of 3 jobs passed",
		"  ✗ e2e (firefox): failure after 6m",
		"    | 1 failed",
		"  ✗ e2e (webkit): cancelled after 30m (usually 7m: likely a stuck runner; dev ci --commit 8bcb7e8 --rerun-failed)",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFailureLines(t *testing.T) {
	log := "e2e (firefox)\tPlaywright\t2026-12-08T15:40:00.1Z Running 788 tests\n" +
		"e2e (firefox)\tPlaywright\t2026-12-08T15:45:00.1Z   1) [firefox] › a.spec.ts:4 › t\n" +
		"e2e (firefox)\tPlaywright\t2026-12-08T15:45:00.2Z     Error: expect(received).toBe(expected)\n" +
		"e2e (firefox)\tPlaywright\t2026-12-08T15:45:01.0Z   1 failed\n" +
		"e2e (firefox)\tPlaywright\t2026-12-08T15:45:01.1Z ##[error]Process completed with exit code 1.\n"
	got := failureLines(log, 2)
	if strings.Join(got, "|") != "1 failed|##[error]Process completed with exit code 1." {
		t.Errorf("failureLines = %q", got)
	}
}

// What the coverage, vulnerability and race checks print when they refuse.
func TestFailureLinesOfCIChecks(t *testing.T) {
	log := "govulncheck\tKnown vulnerabilities\t2026-12-24T01:00:00.1Z Vulnerability #1: GO-2026-7051\n" +
		"govulncheck\tKnown vulnerabilities\t2026-12-24T01:00:00.1Z     A summary of it\n" +
		"govulncheck\tKnown vulnerabilities\t2026-12-24T01:00:00.1Z     Fixed in: golang.org/x/net@v0.64.0\n" +
		"check\tTests\t2026-12-24T01:00:00.1Z dev coverage: go coverage 80.0% is below the recorded 86.7% (tolerance 0.2)\n" +
		"race detector\tTests\t2026-12-24T01:00:00.1Z WARNING: DATA RACE\n"
	want := "Vulnerability #1: GO-2026-7051|Fixed in: golang.org/x/net@v0.64.0|" +
		"dev coverage: go coverage 80.0% is below the recorded 86.7% (tolerance 0.2)|WARNING: DATA RACE"
	if got := strings.Join(failureLines(log, 15), "|"); got != want {
		t.Errorf("failureLines = %q", got)
	}
}

func TestE2EPort(t *testing.T) {
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }
	free := func() (int, error) { return 7345, nil }
	if got, err := e2ePort(getenv, free); err != nil || !slices.Equal(got, []string{"NUCLEUS_E2E_PORT=7345"}) {
		t.Errorf("unset: %v %v", got, err)
	}
	env["NUCLEUS_E2E_PORT"] = "7072"
	if got, err := e2ePort(getenv, free); err != nil || got != nil {
		t.Errorf("set by caller: %v %v", got, err)
	}
	delete(env, "NUCLEUS_E2E_PORT")
	if _, err := e2ePort(getenv, func() (int, error) { return 0, errors.New("no ports") }); err == nil {
		t.Error("a failed lookup was not reported")
	}
	p, err := freePort()
	if err != nil || p <= 0 {
		t.Errorf("freePort = %d %v", p, err)
	}
}

// A package whose dependency didn't build reports that dependency's build
// error, as go test -json gives it (FailedBuild on the package's fail event).
func TestGoSetupFailureShowsBuildError(t *testing.T) {
	raw := `{"ImportPath":"example.com/m/internal/mcp","Action":"build-output","Output":"cmd/main.go:26:2: open /cache/ac/x-d: operation not permitted\n"}
{"ImportPath":"example.com/m/internal/mcp","Action":"build-fail"}
{"Action":"start","Package":"example.com/m/cmd"}
{"Action":"output","Package":"example.com/m/cmd","Output":"FAIL\texample.com/m/cmd [setup failed]\n"}
{"Action":"fail","Package":"example.com/m/cmd","FailedBuild":"example.com/m/internal/mcp"}
{"ImportPath":"example.com/m/internal/kb [example.com/m/internal/kb.test]","Action":"build-output","Output":"kb_test.go:3:1: undefined: nope\n"}
{"Action":"fail","Package":"example.com/m/internal/kb","FailedBuild":"example.com/m/internal/kb [example.com/m/internal/kb.test]"}
`
	s, err := parseGoTest([]byte(raw))
	if err != nil || len(s.failures) != 2 {
		t.Fatalf("failures = %+v, %v", s, err)
	}
	if f := s.failures[0]; f.Title != "example.com/m/cmd (package)" || !strings.Contains(f.Detail, "operation not permitted") || !slices.Contains(f.Brief, "cmd/main.go:26:2: open /cache/ac/x-d: operation not permitted") {
		t.Errorf("setup failure = %+v", f)
	}
	if f := s.failures[1]; !strings.Contains(f.Detail, "undefined: nope") {
		t.Errorf("test build failure = %+v", f)
	}
}

func TestLogTakesFlagsAfterTheGate(t *testing.T) {
	for _, args := range [][]string{{"unit", "--failure", "1"}, {"--failure", "1", "unit"}} {
		fs := newFlags("log", "log", io.Discard)
		n := fs.Int("failure", 0, "")
		gates, err := parseMixed(fs, args)
		if err != nil || !slices.Equal(gates, []string{"unit"}) || *n != 1 {
			t.Errorf("%v: gates %v, failure %d, %v", args, gates, *n, err)
		}
	}
}

// A flaky test's evidence is copied out of test-results/ with its error,
// the warning and dev log point at it, and old sets are pruned (AIO-14).
func TestKeepEvidence(t *testing.T) {
	root := t.TempDir()
	attempt := filepath.Join(root, "test-results", "playwright", "a-flaky-webkit")
	writeFile(t, filepath.Join(attempt, "trace.zip"), "trace")
	writeFile(t, filepath.Join(attempt, "test-failed-1.png"), "png")
	dir := filepath.Join(t.TempDir(), "flaky")
	now := time.Date(2026, 12, 9, 1, 2, 3, 0, time.UTC)

	// Old sets: one past the age limit, and enough young ones to pass the cap.
	writeFile(t, filepath.Join(dir, "20261120T000000Z-old", "error.txt"), "old")
	for i := range evidenceMaxSets {
		writeFile(t, filepath.Join(dir, fmt.Sprintf("20261208T%06dZ-young", i), "error.txt"), "young")
	}
	writeFile(t, filepath.Join(dir, "notes", "keep.txt"), "not ours")

	title := "[webkit] web/e2e/a.spec.ts:12 group › flaky"
	s := &summary{warnings: []string{"flaky (passed on retry): " + title}, flaky: []flakyTest{{
		Title: title, Detail: "--- attempt 1 (failed)\nError: boom\n", warning: 0, name: "webkit-a.spec.ts-12",
		Attachments: []string{filepath.Join(attempt, "trace.zip"), filepath.Join(attempt, "test-failed-1.png"), filepath.Join(attempt, "gone.md")},
	}}}
	if err := keepEvidence(s, dir, now); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "20261209T010203Z-webkit-a.spec.ts-12")
	if s.flaky[0].Evidence != want || !strings.HasSuffix(s.warnings[0], "  evidence: "+want) {
		t.Errorf("evidence = %q, warning = %q", s.flaky[0].Evidence, s.warnings[0])
	}
	for name, body := range map[string]string{"a-flaky-webkit-trace.zip": "trace", "a-flaky-webkit-test-failed-1.png": "png"} {
		if raw, err := os.ReadFile(filepath.Join(want, name)); err != nil || string(raw) != body {
			t.Errorf("%s = %q, %v", name, raw, err)
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(want, "error.txt")); !strings.Contains(string(raw), "Error: boom") || !strings.HasPrefix(string(raw), title) {
		t.Errorf("error.txt = %q", raw)
	}

	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != evidenceMaxSets+1 || slices.Contains(names, "20261120T000000Z-old") ||
		slices.Contains(names, "20261208T000000Z-young") || !slices.Contains(names, "notes") || !slices.Contains(names, filepath.Base(want)) {
		t.Errorf("after pruning: %d sets %v", len(names), names)
	}

	// The check saves the flaky tests; dev log lists them with the evidence.
	logDir := filepath.Join(root, "logs")
	tasks := map[string][]task{"e2e": {{label: "playwright", run: func(string, io.Writer) error { return nil },
		report: func(string, []byte) (*summary, error) { return s, nil }}}}
	var out bytes.Buffer
	if err := runCheck(root, tasks, checkOptions{gates: []string{"e2e"}, logDir: logDir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "WARN e2e: flaky (passed on retry): "+title+"  evidence: "+want) {
		t.Errorf("check output:\n%s", out.String())
	}
	out.Reset()
	if err := printFailures(logDir, "e2e", 0, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "flaky: "+title+"\n  evidence: "+want+"\n") {
		t.Errorf("dev log:\n%s", out.String())
	}
}
