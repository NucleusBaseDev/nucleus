package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// A summary is what a task's runner reported, reduced to what needs action:
// one counts line, the failures, and warnings (such as flaky tests). Passing
// tests never appear one by one.
type summary struct {
	counts   string
	executed executedSpecs
	failures []failure
	warnings []string
	flaky    []flakyTest
	rerun    []string // the tests dev e2e --failed runs again (quarantine.go)
	notRun   int      // tests the run ended before, or that a serial block left out
	ruling   ruling   // what the flaky rule made of the run (quarantine.go)
}

// A flakyTest failed and then passed on retry, or is quarantined. Its failed attempts'
// evidence (error, trace, screenshots) is copied out of the checkout by
// keepEvidence, because the next run clears test-results/ (AIO-14).
type flakyTest struct {
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`   // the failed attempts' errors
	Attachments []string `json:"-"`        // absolute paths of the failed attempts' files
	Evidence    string   `json:"evidence"` // the folder they were copied to
	// Quarantine is "quarantined (<key>), flaky" or "…, failed"; empty: not quarantined.
	Quarantine string  `json:"quarantine,omitempty"`
	name       string  // project, spec file and line, for the evidence folder
	warning    int     // index of its line in summary.warnings
	timeouts   []span  // when its attempts that timed out ran (load.go)
	run        failure // the same as a failure
}

// A failure is one failing test or problem: a one-line title, a few lines
// of detail for the check output, and the full text for `dev log`.
type failure struct {
	Title    string   `json:"title"`
	Brief    []string `json:"-"`
	Detail   string   `json:"detail"`
	timeouts []span   // when its attempts that timed out ran (load.go)
	attempts int      // a Playwright test's attempts (0: not a Playwright test)
	files    []string // its failed attempts' error contexts and traces (dev ci trace)
	spec     string   // a Playwright test's spec file, relative to the test folder
	project  string   // its Playwright project
	name     string   // its full title, describe blocks first
	slug     string   // its evidence folder's name
	attached []string // absolute paths of its failed attempts' files
}

const briefLines = 5

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return ansi.ReplaceAllString(s, "") }

// brief is the first n non-blank lines of s.
func brief(s string, n int) []string {
	var out []string
	for _, line := range strings.Split(plain(s), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if out = append(out, clip(strings.TrimRight(line, " \t"))); len(out) == n {
			break
		}
	}
	return out
}

// maxLine is the longest line a brief keeps; the rest is in `dev log`.
const maxLine = 200

func clip(s string) string {
	if r := []rune(s); len(r) > maxLine {
		return string(r[:maxLine]) + "…"
	}
	return s
}

// merge folds failures with the same title (a repeated test) into one,
// counting them; the brief is the first one's, the detail all of them.
func merge(fs []failure) []failure {
	var out []failure
	index := map[string]int{}
	count := map[string]int{}
	for _, f := range fs {
		count[f.Title]++
		if i, ok := index[f.Title]; ok {
			out[i].Detail += "\n" + f.Detail
			out[i].timeouts = append(out[i].timeouts, f.timeouts...)
			out[i].attached = append(out[i].attached, f.attached...)
			continue
		}
		index[f.Title] = len(out)
		out = append(out, f)
	}
	for i := range out {
		if n := count[out[i].Title]; n > 1 {
			out[i].Title += fmt.Sprintf(" (failed %d times)", n)
		}
	}
	return out
}

func countLine(name string, parts ...any) string {
	var b strings.Builder
	b.WriteString(name + ":")
	for i := 0; i+1 < len(parts); i += 2 {
		n := parts[i].(int)
		if n == 0 && i > 0 {
			continue
		}
		fmt.Fprintf(&b, " %d %s,", n, parts[i+1])
	}
	return strings.TrimSuffix(b.String(), ",")
}

// --- Playwright (JSON reporter) ---

type pwReport struct {
	Suites []pwSuite `json:"suites"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Stats struct {
		Expected, Unexpected, Flaky, Skipped int
	} `json:"stats"`
}

type pwSuite struct {
	Line   int       `json:"line"`
	Title  string    `json:"title"`
	Specs  []pwSpec  `json:"specs"`
	Suites []pwSuite `json:"suites"`
}

type pwSpec struct {
	Title string   `json:"title"`
	File  string   `json:"file"`
	Line  int      `json:"line"`
	Tests []pwTest `json:"tests"`
}

type pwTest struct {
	ProjectName    string `json:"projectName"`
	Status         string `json:"status"` // expected, unexpected, flaky, skipped
	ExpectedStatus string `json:"expectedStatus"`
	Results        []struct {
		Status    string    `json:"status"`
		StartTime time.Time `json:"startTime"`
		Duration  float64   `json:"duration"` // milliseconds
		Error     *struct {
			Message string `json:"message"`
			Stack   string `json:"stack"`
		} `json:"error"`
		Stdout []struct {
			Text string `json:"text"`
		} `json:"stdout"`
		Attachments []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"attachments"`
	} `json:"results"`
}

// parsePlaywright reads the JSON report. testPrefix is prepended to spec
// files (they are relative to the test folder); root is cut from paths.
func parsePlaywright(raw []byte, testPrefix, root string) (*summary, error) {
	var r pwReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("playwright report: %w", err)
	}
	s := &summary{counts: countLine("e2e", r.Stats.Expected, "passed", r.Stats.Unexpected, "failed", r.Stats.Flaky, "flaky", r.Stats.Skipped, "skipped")}
	for _, e := range r.Errors {
		s.failures = append(s.failures, failure{Title: "run error", Brief: brief(e.Message, briefLines), Detail: plain(e.Message)})
	}
	s.executed = make(executedSpecs)
	var walk func(suite pwSuite, chain []string, groups []int)
	walk = func(suite pwSuite, chain []string, groups []int) {
		groups = append(groups, suite.Line)
		for _, sp := range suite.Specs {
			titles := append(slices.Clone(chain), sp.Title)
			for _, t := range sp.Tests {
				s.executed.record(sp, t, groups)
				if t.Status == "flaky" || t.Status == "unexpected" || t.didNotRun() {
					s.rerun = append(s.rerun, testListLine(t.ProjectName, sp.File, titles))
				}
				if t.didNotRun() {
					s.notRun++
				}
				switch t.Status {
				case "flaky":
					f := t.failure(sp, strings.Join(titles, titleSep), testPrefix, root)
					s.flaky = append(s.flaky, f.asFlaky(len(s.warnings)))
					s.warnings = append(s.warnings, "flaky (passed on retry): "+f.Title)
				case "unexpected":
					s.failures = append(s.failures, t.failure(sp, strings.Join(titles, titleSep), testPrefix, root))
				}
			}
		}
		for _, c := range suite.Suites {
			walk(c, append(slices.Clone(chain), c.Title), groups)
		}
	}
	for _, top := range r.Suites { // the top suite is the file itself
		walk(top, nil, nil)
	}
	s.failures = merge(s.failures)
	return s, nil
}

// titleSep joins a test's describe blocks and title.
const titleSep = " › "

// didNotRun says whether the run ended before the test's turn.
func (t pwTest) didNotRun() bool {
	return t.Status == "skipped" && len(t.Results) == 0 && t.ExpectedStatus != "skipped"
}

// failure is what the test's failed attempts say; name is its full title.
func (t pwTest) failure(sp pwSpec, name, testPrefix, root string) failure {
	f := failure{
		Title:    fmt.Sprintf("[%s] %s%s:%d %s", t.ProjectName, testPrefix, sp.File, sp.Line, name),
		attempts: len(t.Results), spec: sp.File, project: t.ProjectName, name: name,
		slug: fmt.Sprintf("%s-%s-%d", t.ProjectName, sp.File[strings.LastIndex(sp.File, "/")+1:], sp.Line),
	}
	var full strings.Builder
	for i, res := range t.Results {
		if res.Error == nil {
			continue
		}
		msg := res.Error.Message
		if res.Error.Stack != "" {
			msg = res.Error.Stack
		}
		fmt.Fprintf(&full, "--- attempt %d (%s)\n%s\n", i+1, res.Status, plain(msg))
		if timeoutError.MatchString(res.Error.Message) {
			f.timeouts = append(f.timeouts, attemptSpan(res.StartTime, res.Duration))
		}
		for _, o := range res.Stdout {
			full.WriteString(plain(o.Text))
		}
		for _, a := range res.Attachments {
			if a.Path == "" {
				continue
			}
			f.attached = append(f.attached, a.Path)
			if a.Name == "error-context" || a.Name == "trace" {
				f.files = append(f.files, relPath(a.Path, root))
			}
			if a.Name == "error-context" {
				ctx := relPath(a.Path, root)
				fmt.Fprintf(&full, "error context: %s\n", ctx)
				if f.Brief == nil {
					f.Brief = append(brief(res.Error.Message, briefLines), "context: "+ctx)
				}
			}
		}
		if f.Brief == nil {
			f.Brief = brief(res.Error.Message, briefLines)
		}
	}
	f.Detail = full.String()
	return f
}

// asFlaky is the failure as a test to warn about in warning line warning.
func (f failure) asFlaky(warning int) flakyTest {
	return flakyTest{Title: f.Title, Detail: f.Detail, Attachments: f.attached, name: f.slug, warning: warning, timeouts: f.timeouts, run: f}
}

// attemptSpan is when an attempt ran, from Playwright's start and duration.
func attemptSpan(start time.Time, ms float64) span {
	return span{start, start.Add(time.Duration(ms * float64(time.Millisecond)))}
}

func relPath(p, root string) string {
	if root != "" && strings.HasPrefix(p, root) {
		return strings.TrimLeft(strings.TrimPrefix(p, root), `/\`)
	}
	return p
}

// --- go test -json ---

type goEvent struct {
	Action     string `json:"Action"`
	Package    string `json:"Package"`
	ImportPath string `json:"ImportPath"`
	Test       string `json:"Test"`
	Output     string `json:"Output"`
	// FailedBuild names the package whose build failed, on a package's
	// "fail" event; its build output is the real cause.
	FailedBuild string `json:"FailedBuild"`
}

// parseGoTest reads `go test -json` output. Lines that aren't JSON (such as
// "go: downloading") are ignored.
func parseGoTest(raw []byte) (*summary, error) {
	output := map[string]*strings.Builder{} // package/test → its output
	key := func(pkg, test string) string { return pkg + "\x00" + test }
	add := func(k, s string) {
		if output[k] == nil {
			output[k] = &strings.Builder{}
		}
		output[k].WriteString(s)
	}
	var passed, failed, skipped int
	var fails []failure
	failedTests := map[string]bool{} // packages with a failing test
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for sc.Scan() {
		var e goEvent
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		switch e.Action {
		case "build-output":
			add(key("build:"+e.ImportPath, ""), e.Output)
		case "output":
			add(key(e.Package, e.Test), e.Output)
		case "pass":
			if e.Test != "" {
				passed++
			}
		case "skip":
			if e.Test != "" {
				skipped++
			}
		case "fail":
			if e.Test != "" {
				failed++
				failedTests[e.Package] = true
				out := ""
				if b := output[key(e.Package, e.Test)]; b != nil {
					out = b.String()
				}
				fails = append(fails, failure{Title: e.Package + " " + e.Test, Brief: goBrief(out), Detail: out})
				continue
			}
			if failedTests[e.Package] {
				continue // already reported by its tests
			}
			// A package that failed without a failing test: build errors,
			// a panic in init, or a timeout.
			// Build output is keyed by import path, which may carry a
			// " [pkg.test]" suffix for a test build.
			var keys []string
			for k := range output {
				for _, pkg := range []string{e.FailedBuild, e.Package} {
					if pkg != "" && (strings.HasPrefix(k, "build:"+pkg+" ") || k == key("build:"+pkg, "")) {
						keys = append(keys, k)
						break
					}
				}
			}
			slices.Sort(keys)
			keys = append(keys, key(e.Package, ""))
			var out string
			for _, k := range keys {
				if b := output[k]; b != nil {
					out += b.String()
				}
			}
			failed++
			fails = append(fails, failure{Title: e.Package + " (package)", Brief: goBrief(out), Detail: out})
		}
	}
	return &summary{counts: countLine("go", passed, "passed", failed, "failed", skipped, "skipped"), failures: fails}, sc.Err()
}

// goBrief keeps a failing test's own lines, without the RUN/FAIL frames.
func goBrief(out string) []string {
	var keep []string
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "=== ") || strings.HasPrefix(t, "--- FAIL") || t == "FAIL" || strings.HasPrefix(t, "FAIL\t") {
			continue
		}
		keep = append(keep, t)
	}
	if len(keep) > briefLines {
		keep = append(keep[:briefLines], fmt.Sprintf("… %d more lines", len(keep)-briefLines))
	}
	return keep
}

// --- Vitest (JSON reporter) ---

func parseVitest(raw []byte) (*summary, error) {
	var r struct {
		NumPassedTests  int `json:"numPassedTests"`
		NumFailedTests  int `json:"numFailedTests"`
		NumPendingTests int `json:"numPendingTests"`
		NumTodoTests    int `json:"numTodoTests"`
		TestResults     []struct {
			Name             string `json:"name"`
			Status           string `json:"status"`
			Message          string `json:"message"`
			AssertionResults []struct {
				FullName        string   `json:"fullName"`
				Status          string   `json:"status"`
				FailureMessages []string `json:"failureMessages"`
			} `json:"assertionResults"`
		} `json:"testResults"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("vitest report: %w", err)
	}
	s := &summary{counts: countLine("vitest", r.NumPassedTests, "passed", r.NumFailedTests, "failed", r.NumPendingTests+r.NumTodoTests, "skipped")}
	for _, file := range r.TestResults {
		name := file.Name
		if i := strings.Index(name, "/web/"); i >= 0 {
			name = name[i+1:]
		}
		failedTest := false
		for _, a := range file.AssertionResults {
			if a.Status != "failed" {
				continue
			}
			failedTest = true
			msg := strings.Join(a.FailureMessages, "\n")
			s.failures = append(s.failures, failure{Title: name + " › " + a.FullName, Brief: brief(msg, briefLines), Detail: plain(msg)})
		}
		if file.Status == "failed" && !failedTest && file.Message != "" {
			s.failures = append(s.failures, failure{Title: name + " (file)", Brief: brief(file.Message, briefLines), Detail: plain(file.Message)})
		}
	}
	return s, nil
}

// --- linters and compilers: file:line lines ---

var problemLine = regexp.MustCompile(`^\s*([^\s:()]+\.[A-Za-z0-9]+)[:(](\d+)`)

const maxProblems = 20

// parseProblems groups `file:line` problem lines by file, at most
// maxProblems of them. It returns nil when no line looks like a problem,
// so the caller falls back to the output's tail.
func parseProblems(name string, raw []byte) *summary {
	byFile := map[string][]string{}
	total := 0
	for _, line := range strings.Split(plain(string(raw)), "\n") {
		m := problemLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		byFile[m[1]] = append(byFile[m[1]], clip(strings.TrimSpace(line)))
		total++
	}
	if total == 0 {
		return nil
	}
	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	sort.Strings(files)
	s := &summary{counts: fmt.Sprintf("%s: %d problem(s) in %d file(s)", name, total, len(files))}
	shown := 0
	for _, f := range files {
		lines := byFile[f]
		if shown+len(lines) > maxProblems {
			lines = lines[:max(0, maxProblems-shown)]
		}
		shown += len(lines)
		if len(lines) > 0 {
			s.failures = append(s.failures, failure{Title: f, Brief: lines, Detail: strings.Join(byFile[f], "\n")})
		}
	}
	if total > shown {
		s.warnings = append(s.warnings, fmt.Sprintf("+%d more problem(s): see the log", total-shown))
	}
	return s
}
