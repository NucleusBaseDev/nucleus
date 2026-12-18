package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// historyGH answers gh from testdata/ci/history: four completed runs on main
// as gh run list and gh run view print them, the Playwright JSON report
// artifacts some e2e jobs uploaded, and one failed job's --log-failed log.
//
//	5001: JSON reports for every engine; the test fails in webkit
//	5002: an older run without JSON reports; webkit failed, its log names it
//	5003: a green run; only webkit's JSON report, where the test is flaky
//	5004: a docs change: the e2e jobs were skipped
func historyGH(t *testing.T) *[]string {
	t.Helper()
	var calls []string
	dir := filepath.Join("testdata", "ci", "history")
	old := gh
	gh = func(_ string, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		read := func(name string) (string, error) {
			raw, err := os.ReadFile(filepath.Join(dir, name))
			return string(raw), err
		}
		switch {
		case len(args) > 2 && args[0] == "run" && args[1] == "list":
			return read("runs.json")
		case len(args) == 5 && args[1] == "view" && args[2] == "--job":
			out, err := read("job-" + args[3] + ".log")
			if err != nil {
				return "", errors.New("no log")
			}
			return out, nil
		case len(args) > 2 && args[1] == "view":
			return read(args[2] + ".json")
		case len(args) == 7 && args[1] == "download":
			src := filepath.Join(dir, args[2], args[4])
			if _, err := os.Stat(src); err != nil {
				return "", errors.New("no artifact matches any of the names provided")
			}
			return "", copyTree(src, args[6])
		}
		return "", errors.New("unexpected gh call: " + strings.Join(args, " "))
	}
	t.Cleanup(func() { gh = old })
	return &calls
}

// AIO-27: dev ci history prints per run and project whether the test
// passed, was flaky, failed or did not run, and a summary line of counts.
func TestCIHistory(t *testing.T) {
	calls := historyGH(t)
	root := t.TempDir()
	var out strings.Builder
	if err := ciHistory(root, parseTarget("web/e2e/comments.spec.ts:55"), "main", 4, &out); err != nil {
		t.Fatal(err)
	}
	want := `ci history: web/e2e/comments.spec.ts:55 on main, last 4 completed run(s), newest first
run   commit   date (UTC)        desktop  phone-touch  firefox  webkit
5001  a1b2c3d  2026-12-12 10:03  passed   passed       passed   failed
5002  b2c3d4e  2026-12-11 16:40  passed*  passed*      passed*  failed*
5003  c3d4e5f  2026-12-11 09:12  passed*  passed*      passed*  flaky
5004  d4e5f60  2026-12-10 18:01  not run  not run      not run  not run
* no JSON report: from the job's result or its failed log (flaky shows only in a failed job's log)
summary: failed 2 of 4 runs, flaky 1, not run 1
`
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	if !strings.Contains((*calls)[0], "--branch main --workflow CI --status completed --limit 4") {
		t.Errorf("run list call: %q", (*calls)[0])
	}
	// A green job's log is never read, and a skipped job's artifacts are
	// never asked for.
	for _, c := range *calls {
		if strings.Contains(c, "--job 5003") || strings.Contains(c, "--job 50021") || strings.Contains(c, "download 5004") {
			t.Errorf("unneeded gh call: %q", c)
		}
	}

	// The same test by its title; a second run reads the kept artifacts.
	n := len(*calls)
	var byTitle strings.Builder
	if err := ciHistory(root, parseTarget("Adds a comment"), "main", 4, &byTitle); err != nil {
		t.Fatal(err)
	}
	if got := strings.SplitN(byTitle.String(), "\n", 2)[1]; got != strings.SplitN(want, "\n", 2)[1] {
		t.Errorf("by title:\n%s", byTitle.String())
	}
	for _, c := range (*calls)[n:] {
		if strings.Contains(c, "download 5001") {
			t.Errorf("downloaded again: %q", c)
		}
	}
}

// A test that is flaky in an old run's failed log, and one no report names.
func TestCIHistoryLogAndMissing(t *testing.T) {
	historyGH(t)
	var out strings.Builder
	if err := ciHistory(t.TempDir(), parseTarget("kb.spec.ts:123"), "main", 4, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "5002  b2c3d4e  2026-12-11 16:40  passed*  passed*      passed*  flaky*\n") ||
		!strings.Contains(out.String(), "summary: failed 0 of 4 runs, flaky 1, not run 1\n") {
		t.Errorf("output:\n%s", out.String())
	}

	historyGH(t)
	out.Reset()
	if err := ciHistory(t.TempDir(), parseTarget("web/e2e/nothing.spec.ts"), "main", 1, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "note: none of the 4 JSON report(s) names web/e2e/nothing.spec.ts;") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestParseTarget(t *testing.T) {
	for in, want := range map[string]testTarget{
		"web/e2e/comments.spec.ts:55": {raw: "web/e2e/comments.spec.ts:55", file: "comments.spec.ts", line: 55},
		"e2e/kb.spec.ts":              {raw: "e2e/kb.spec.ts", file: "kb.spec.ts"},
		`web\e2e\sub\a.spec.ts:7`:     {raw: `web\e2e\sub\a.spec.ts:7`, file: "sub/a.spec.ts", line: 7},
		"Adds a Comment":              {raw: "Adds a Comment", title: "adds a comment"},
	} {
		if got := parseTarget(in); got != want {
			t.Errorf("parseTarget(%q) = %+v, want %+v", in, got, want)
		}
	}
}

func TestCIHistoryUsage(t *testing.T) {
	var out strings.Builder
	for _, args := range [][]string{nil, {"a.spec.ts", "b.spec.ts"}, {"a.spec.ts", "--runs", "0"}} {
		var ue usageError
		if err := cmdCI(append([]string{"history"}, args...), &out); !errors.As(err, &ue) {
			t.Errorf("%v: err = %v, want a usage error", args, err)
		}
	}
}
