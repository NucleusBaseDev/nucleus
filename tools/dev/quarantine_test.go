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

// pwRun is a Playwright report in which "group › moves" (line 7 of spec, in
// firefox) ended with status.
func pwRun(spec, status string) string {
	const failed = `{"status":"failed","startTime":"2026-12-24T10:00:00Z","duration":2000,"error":{"message":"Error: Timeout 15000ms exceeded."},
	 "attachments":[{"name":"trace","path":"/repo/test-results/playwright/x/trace.zip"}]}`
	last, unexpected, flaky := `{"status":"passed"}`, 0, 1
	if status == "unexpected" {
		last, unexpected, flaky = failed, 1, 0
	}
	return fmt.Sprintf(`{"suites":[{"title":%[1]q,"specs":[],"suites":[{"title":"group","specs":[
	 {"title":"moves","file":%[1]q,"line":7,"tests":[{"projectName":"firefox","status":%[2]q,"results":[%[3]s,%[4]s]}]}
	]}]}],"stats":{"expected":3,"unexpected":%[5]d,"flaky":%[6]d}}`, spec, status, failed, last, unexpected, flaky)
}

func TestParseQuarantine(t *testing.T) {
	const good = "web/e2e/a.spec.ts group › moves"
	for _, tc := range []struct{ name, line, problem string }{
		{"every browser", "FEN-220 " + good, ""},
		{"one browser", "BEN-3 [firefox] " + good, ""},
		{"a comment", "# FEN-220", ""},
		{"no key", good, "no issue key"},
		{"no key, one browser", "[firefox] " + good, "no issue key"},
		{"another project's key", "ABC-1 " + good, "no issue key"},
		{"half a key", "FEN- " + good, "no issue key"},
		{"no title", "FEN-1 web/e2e/a.spec.ts", "want KEY [project]"},
		{"no spec", "FEN-1 group › moves", "want KEY [project]"},
		{"a line number", "FEN-1 web/e2e/a.spec.ts:7 group › moves", "leave out the line number (:7)"},
		{"an unknown browser", "FEN-1 [safari] " + good, `no Playwright project "safari"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list, problems := parseQuarantine("# list\n\n" + tc.line + "\n")
			if tc.problem == "" {
				if len(problems) != 0 {
					t.Errorf("problems = %q", problems)
				}
				return
			}
			if len(list) != 0 || len(problems) != 1 || !strings.HasPrefix(problems[0], ".flaky-quarantine.txt:3: "+tc.problem) {
				t.Errorf("list %+v, problems %q", list, problems)
			}
		})
	}
}

// Lint also refuses an entry whose spec or test is gone, and names its line.
func TestLintQuarantine(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	if err := lintQuarantine(root, &out); err != nil {
		t.Errorf("no list: %v", err)
	}
	writeFile(t, filepath.Join(root, "web/e2e/a.spec.ts"), "test.describe('group', () => {\n"+
		"  test('moves', async () => {})\n  test('it\\'s \"quoted\"', async () => {})\n"+
		"  for (const s of x) test(`sign in (${s})`, async () => {})\n})\nfreshTest(\n  'on its own', async () => {})\n")
	for _, tc := range []struct{ entry, problem string }{
		{"FEN-1 web/e2e/a.spec.ts group › moves", ""},
		{`FEN-1 [webkit] web/e2e/a.spec.ts group › it's "quoted"`, ""},
		{"FEN-1 web/e2e/a.spec.ts group › sign in (dark)", ""},
		{"FEN-1 web/e2e/a.spec.ts on its own", ""},
		{"web/e2e/a.spec.ts group › moves", ".flaky-quarantine.txt:1: no issue key"},
		{"FEN-1 web/e2e/a.spec.ts group › move", `.flaky-quarantine.txt:1: web/e2e/a.spec.ts has no test or describe "move"`},
		{"FEN-1 web/e2e/a.spec.ts old › moves", `.flaky-quarantine.txt:1: web/e2e/a.spec.ts has no test or describe "old"`},
		{"FEN-1 web/e2e/gone.spec.ts moves", ".flaky-quarantine.txt:1: no spec web/e2e/gone.spec.ts"},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			writeFile(t, filepath.Join(root, quarantineFile), tc.entry+"\n")
			var out bytes.Buffer
			err := lintQuarantine(root, &out)
			if (err != nil) != (tc.problem != "") || !strings.HasPrefix(out.String(), tc.problem) {
				t.Errorf("%v, %q", err, out.String())
			}
			// The lint gate lists the problem lines.
			if s := parseProblems("flaky quarantine", out.Bytes()); err != nil && (s == nil || len(s.failures) != 1) {
				t.Errorf("not read as a problem: %+v", s)
			}
		})
	}
}

// The repository's own list is valid, and every kind of test title in its
// specs can be listed.
func TestQuarantineReadsOwnSpecs(t *testing.T) {
	root := filepath.Join("..", "..")
	var out bytes.Buffer
	if err := lintQuarantine(root, &out); err != nil {
		t.Errorf("%v\n%s", err, out.String())
	}
	for spec, title := range map[string]string{
		"auth.spec.ts": "sign-in › sign-in → landing → sign-out → sign-in (light)",
		"kb.spec.ts":   "KB folders and pages › renaming to a sibling’s name in any case is refused and the name reverts",
		"tags.spec.ts": "tags and folder purpose › a page is marked AI",
	} {
		src, err := os.ReadFile(filepath.Join(root, "web", "e2e", spec))
		if err != nil {
			t.Fatal(err)
		}
		if part, ok := missingTitle(string(src), title); !ok {
			t.Errorf("%s: %q not found", spec, part)
		}
	}
}

// What the rule makes of each result: ran is Playwright's own.
func TestJudge(t *testing.T) {
	list := quarantine{{key: "FEN-1", project: "firefox", spec: "a.spec.ts", title: "group › moves"}}
	other := quarantine{{key: "FEN-1", project: "webkit", spec: "a.spec.ts", title: "group › moves"}}
	const where = "[firefox] web/e2e/a.spec.ts:7 group › moves"
	for _, tc := range []struct {
		name, status string
		list         quarantine
		gate         bool
		ran          error
		fails        bool
		failure      string
		warning      string
	}{
		{"flaky", "flaky", nil, true, nil, true, where + " (flaky: passed on retry, not quarantined)", "flaky (passed on retry): " + where},
		{"flaky, quarantined", "flaky", list, true, nil, false, "", "quarantined (FEN-1), flaky (passed on retry): " + where},
		{"flaky, quarantined in another browser", "flaky", other, true, nil, true, where + " (flaky: passed on retry, not quarantined)", "flaky (passed on retry): " + where},
		{"failed", "unexpected", nil, true, exitStatus(1), true, where, ""},
		{"failed, quarantined", "unexpected", list, true, exitStatus(1), false, "", "quarantined (FEN-1), failed: " + where},
		{"interrupted", "unexpected", list, true, exitStatus(130), true, "", "quarantined (FEN-1), failed: " + where},
		{"dev e2e, flaky", "flaky", nil, false, nil, true, where + " (flaky: passed on retry)", "flaky (passed on retry): " + where},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := parsePlaywright([]byte(pwRun("a.spec.ts", tc.status)), "web/e2e/", "/repo")
			if err != nil {
				t.Fatal(err)
			}
			s.judge(tc.list, tc.gate)
			if err := s.ruling.verdict(tc.ran); (err != nil) != tc.fails {
				t.Errorf("verdict = %v", err)
			}
			var failure, warning string
			if len(s.failures) > 0 {
				failure = s.failures[0].Title
			}
			if len(s.warnings) > 0 {
				warning = s.warnings[0]
			}
			if failure != tc.failure || warning != tc.warning || len(s.failures) > 1 || len(s.warnings) > 1 {
				t.Errorf("failures %q, warnings %q", failure, warning)
			}
		})
	}

	// A quarantined failure doesn't cover for another one, nor for a broken run.
	for name, extra := range map[string]failure{"another test": {Title: "b", spec: "b.spec.ts"}, "the run": {Title: "run error"}} {
		s, err := parsePlaywright([]byte(pwRun("a.spec.ts", "unexpected")), "web/e2e/", "")
		if err != nil {
			t.Fatal(err)
		}
		s.failures = append(s.failures, extra)
		s.judge(list, true)
		if s.ruling.verdict(exitStatus(1)) == nil {
			t.Errorf("%s failed too: want a failure", name)
		}
	}
	// Nor for the tests a serial block leaves out after it.
	left := strings.Replace(pwRun("a.spec.ts", "unexpected"), `"specs":[]`,
		`"specs":[{"title":"next","file":"a.spec.ts","line":9,"tests":[{"projectName":"firefox","status":"skipped","expectedStatus":"passed","results":[]}]}]`, 1)
	s, err := parsePlaywright([]byte(left), "web/e2e/", "")
	if err != nil {
		t.Fatal(err)
	}
	s.judge(list, true)
	if s.ruling.verdict(exitStatus(1)) == nil || len(s.failures) != 1 || !strings.Contains(s.failures[0].Title, "1 test(s) did not run") {
		t.Errorf("a test did not run: want a failure, got %+v", s.failures)
	}
	if unreadableReport(io.EOF).ruling.verdict(nil) == nil {
		t.Error("an unreadable report of a passing run: want a failure")
	}
}

// Through the check: the flaky test is named with what to do, marked when it
// timed out under load, and keeps its evidence; quarantined, it only warns.
func TestRunCheckFlaky(t *testing.T) {
	root := t.TempDir()
	attempt := filepath.Join(root, "x", "trace.zip")
	writeFile(t, attempt, "trace")
	evidence := t.TempDir()
	at := time.Date(2026, 12, 24, 10, 0, 1, 0, time.UTC)
	run := func(status string, ran error, list quarantine) (string, error) {
		tasks := map[string][]task{"e2e": {{label: "playwright", run: func(string, io.Writer) error { return ran },
			report: func(string, []byte) (*summary, error) {
				s, err := parsePlaywright([]byte(strings.ReplaceAll(pwRun("a.spec.ts", status), "/repo/test-results/playwright/x/trace.zip", filepath.ToSlash(attempt))), "web/e2e/", root)
				if err != nil {
					return nil, err
				}
				s.judge(list, true)
				markLoad(s, []loadSample{{at, 20}}, 8, time.Second)
				return s, keepEvidence(s, evidence, at)
			}}}}
		var out bytes.Buffer
		err := runCheck(root, tasks, checkOptions{gates: []string{"e2e"}, tail: 5, logDir: filepath.Join(root, "logs")}, &out)
		if err := printFailures(filepath.Join(root, "logs"), "e2e", 0, &out); err != nil {
			t.Fatal(err)
		}
		return out.String(), err
	}
	list := quarantine{{key: "FEN-1", spec: "a.spec.ts", title: "group › moves"}}
	const where = "[firefox] web/e2e/a.spec.ts:7 group › moves"

	out, err := run("flaky", nil, nil)
	for _, want := range []string{
		"  1. " + where + " (flaky: passed on retry, not quarantined)" + underLoad + "\n",
		"--- attempt 1 (failed)\nError: Timeout 15000ms exceeded.\n",
		flakyHint + "\n",
		"WARN e2e: flaky (passed on retry): " + where + underLoad + "  evidence: " + evidence,
		"WARN e2e: the machine was loaded",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("flaky lacks %q:\n%s", want, out)
		}
	}
	if err == nil || err.Error() != "FAIL (e2e)" {
		t.Errorf("flaky: %v", err)
	}

	for status, ran := range map[string]error{"flaky": nil, "unexpected": exitStatus(1)} {
		out, err := run(status, ran, list)
		if err != nil || strings.Contains(out, "FAIL") || strings.Contains(out, flakyHint) ||
			!strings.Contains(out, "WARN e2e: quarantined (FEN-1), ") || !strings.Contains(out, "  evidence: "+evidence) ||
			!strings.Contains(out, "warning(s): add a Seen line to each quarantined test's issue\n") ||
			!strings.Contains(out, "\nquarantined (FEN-1), ") {
			t.Errorf("%s, quarantined: %v\n%s", status, err, out)
		}
	}
}

// make e2e, and so CI, judges the same way from the report and exit code.
func TestJudgeReport(t *testing.T) {
	root := t.TempDir()
	report := filepath.Join(root, "e2e.json")
	const where = "[firefox] web/e2e/a.spec.ts:7 group › moves"
	for _, tc := range []struct {
		name, status, list string
		code               int
		fails              bool
		want               string
	}{
		{"flaky", "flaky", "", 0, true, "failed: " + where + " (flaky: passed on retry, not quarantined)\n" + flakyHint + "\n"},
		{"flaky, quarantined", "flaky", "FEN-1 web/e2e/a.spec.ts group › moves", 0, false, "quarantined (FEN-1), flaky: " + where + "\n"},
		{"failed", "unexpected", "", 1, true, "failed: " + where + "\n"},
		{"failed, quarantined", "unexpected", "FEN-1 web/e2e/a.spec.ts group › moves", 1, false, "quarantined (FEN-1), failed: " + where + "\n"},
		{"an entry without a key", "flaky", "web/e2e/a.spec.ts group › moves", 0, true, "failed: " + where + " (flaky: passed on retry, not quarantined)\n" + flakyHint + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, report, pwRun("a.spec.ts", tc.status))
			writeFile(t, filepath.Join(root, quarantineFile), tc.list+"\n")
			var out bytes.Buffer
			err := judgeReport(root, report, tc.code, &out)
			if (err != nil) != tc.fails || out.String() != tc.want {
				t.Errorf("%v\n%s\nwant:\n%s", err, out.String(), tc.want)
			}
		})
	}
	if err := judgeReport(root, filepath.Join(root, "none.json"), 0, io.Discard); err == nil {
		t.Error("no report: want an error")
	}
}

// dev ci names the flaky test that failed a job, by the list of the commit
// the run tested. A run from before the list existed is read as before.
func TestCIReportFlaky(t *testing.T) {
	_, run := stubGH(t)
	root := gitRepo(t)
	commit(t, root, "README.md", "readme\n", "init")
	json := filepath.Join(root, "test-results", "ci", "49007219075", "attempt-1", "playwright-json-chromium", "e2e.json")
	writeFile(t, json, pwRun("a.spec.ts", "flaky"))
	at := func(list string) string {
		if list != "" {
			writeFile(t, filepath.Join(root, quarantineFile), list)
			git(t, root, "add", quarantineFile)
			git(t, root, "commit", "-q", "-m", "list")
		}
		run.HeadSHA = git(t, root, "rev-parse", "HEAD")
		var out strings.Builder
		if err := reportRun(root, run, &out); err == nil {
			t.Error("want the run's failure")
		}
		return out.String()
	}
	if out := at(""); strings.Contains(out, "not quarantined") || !strings.Contains(out, "the JSON report lists no failing test") {
		t.Errorf("before the rule:\n%s", out)
	}
	if out := at("# empty\n"); !strings.Contains(out, "  ✗ e2e (chromium): failure after 16m\n"+
		"    3. [firefox] web/e2e/a.spec.ts:7 group › moves (flaky: passed on retry, not quarantined) (2 attempts)\n"+
		"       Error: Timeout 15000ms exceeded.\n") {
		t.Errorf("flaky:\n%s", out)
	}
	// The local list doesn't change what the run was judged by.
	writeFile(t, filepath.Join(root, quarantineFile), "FEN-1 web/e2e/a.spec.ts group › moves\n")
	var out strings.Builder
	if err := printCIFailures(root, run, 3, &out); err != nil || !strings.Contains(out.String(), "--- attempt 1 (failed)") {
		t.Errorf("dev ci log: %v\n%s", err, out.String())
	}
	if out := at("FEN-1 web/e2e/a.spec.ts group › moves\n# x\n"); !strings.Contains(out, "    | quarantined (FEN-1), flaky: [firefox] web/e2e/a.spec.ts:7") ||
		!strings.Contains(out, "no failing test besides the quarantined ones") {
		t.Errorf("quarantined:\n%s", out)
	}
}

// The tests to run again are known only after a run that left some.
func TestE2EFailedNeedsAFailure(t *testing.T) {
	t.Chdir(gitRepo(t))
	var ue usageError
	if err := cmdE2E([]string{"--failed"}, io.Discard); !errors.As(err, &ue) || !strings.Contains(ue.msg, "no failed or flaky test") {
		t.Errorf("err = %v", err)
	}
}
