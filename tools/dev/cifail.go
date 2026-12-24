package main

import (
	"archive/zip"
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CI failure details (AIO-18): which tests failed in a CI run, each one in
// full, and the trace of a failing e2e test, all through the repo's GitHub
// account, so nobody reads CI with raw gh.

// A jobReport is what a failed job's evidence says: its failing tests (from
// the Playwright JSON report or the go test lines of its log) or, when no
// test failure could be read, the log lines that say what failed.
type jobReport struct {
	job      ciJob
	engine   string // the e2e job's browser engine, "" for other jobs
	noJSON   string // why an e2e job's JSON report gave no failures
	failures []failure
	lines    []string
}

// e2eJob is a CI e2e job's name, "e2e (<engine>)".
var e2eJob = regexp.MustCompile(`^e2e \(([\w-]+)\)$`)

// Artifact names from .github/workflows/ci.yml: the small JSON report and
// the full report with error contexts and traces.
func jsonArtifact(engine string) string   { return "playwright-json-" + engine }
func reportArtifact(engine string) string { return "playwright-report-" + engine }

// runFailures reads the evidence of each failed job of run, in job name
// order (the order dev ci prints them and numbers their failures in).
func runFailures(root string, run ciRun) []jobReport {
	var reports []jobReport
	for _, j := range sortedJobs(run.Jobs) {
		if j.Conclusion != "failure" {
			continue
		}
		r := jobReport{job: j}
		if m := e2eJob.FindStringSubmatch(j.Name); m != nil {
			r.engine = m[1]
			r.failures, r.lines, r.noJSON = e2eFailures(root, run, r.engine)
		}
		if len(r.failures) == 0 {
			if r.noJSON != "" {
				r.lines = append(r.lines, r.noJSON+"; the log's failing lines:")
			}
			if text, err := gh(root, "run", "view", "--job", strconv.FormatInt(j.ID, 10), "--log-failed"); err == nil {
				// An e2e job's log is Playwright's, never go test's.
				if r.engine == "" {
					r.failures = parseGoLog(text)
				}
				if len(r.failures) == 0 {
					r.lines = append(r.lines, failureLines(text, 15)...)
				}
			}
		}
		reports = append(reports, r)
	}
	return reports
}

// e2eFailures reads an e2e job's failing tests, the flaky ones that aren't
// quarantined included, and a line for each quarantined one, from its JSON
// report artifact; when none failed, why says why (no artifact, a corrupt
// report, or a report without failing tests).
func e2eFailures(root string, run ciRun, engine string) (fs []failure, quarantined []string, why string) {
	name := jsonArtifact(engine)
	dir, err := downloadArtifact(root, run, name)
	if err != nil {
		return nil, nil, "JSON report not available (no " + name + " artifact)"
	}
	raw, err := os.ReadFile(filepath.Join(dir, "e2e.json"))
	if err != nil {
		return nil, nil, "JSON report not available (no e2e.json in " + name + ")"
	}
	s, err := parsePlaywright(raw, "web/e2e/", ciReportRoot(raw))
	if err != nil {
		return nil, nil, "JSON report not available (e2e.json unreadable: " + err.Error() + ")"
	}
	if list, ok := quarantineAt(root, run.HeadSHA); ok {
		s.judge(list, true)
	}
	for _, f := range s.flaky {
		if f.Quarantine != "" {
			quarantined = append(quarantined, f.Quarantine+": "+f.Title)
		}
	}
	if len(s.failures) == 0 {
		why = "the JSON report lists no failing test"
		if len(quarantined) > 0 {
			why += " besides the quarantined ones (by this commit's " + quarantineFile + "; a pull request's run uses the one merged with main)"
		}
	}
	return s.failures, quarantined, why
}

func sortedJobs(jobs []ciJob) []ciJob {
	out := append([]ciJob(nil), jobs...)
	sort.SliceStable(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

// ciReportRoot is the runner's checkout, from the JSON report's test folder
// (<checkout>/web/e2e), so attachment paths become repo-relative.
func ciReportRoot(raw []byte) string {
	var r struct {
		Config struct {
			RootDir string `json:"rootDir"`
		} `json:"config"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return ""
	}
	dir := filepath.ToSlash(r.Config.RootDir)
	if root, ok := strings.CutSuffix(dir, "/web/e2e"); ok {
		return root
	}
	return ""
}

// downloadArtifact downloads a run's artifact into
// test-results/ci/<run>/attempt-<n>/<name>/ once; later calls reuse it.
func downloadArtifact(root string, run ciRun, name string) (string, error) {
	dir := filepath.Join(root, "test-results", "ci", strconv.FormatInt(run.ID, 10), fmt.Sprintf("attempt-%d", max(run.Attempt, 1)), name)
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		return dir, nil
	}
	part := dir + ".part"
	_ = os.RemoveAll(part)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	if _, err := gh(root, "run", "download", strconv.FormatInt(run.ID, 10), "--name", name, "--dir", part); err != nil {
		_ = os.RemoveAll(part)
		return "", err
	}
	_ = os.RemoveAll(dir)
	return dir, os.Rename(part, dir)
}

// A ciFailure is one numbered failure of a run.
type ciFailure struct {
	n   int
	job jobReport
	failure
}

func numbered(reports []jobReport) []ciFailure {
	var out []ciFailure
	for _, r := range reports {
		for _, f := range r.failures {
			out = append(out, ciFailure{n: len(out) + 1, job: r, failure: f})
		}
	}
	return out
}

var goAssertion = regexp.MustCompile(`\w+_test\.go:\d+`)

// firstError is the line that says what failed: a Go test's _test.go:line
// assertion, else the first line of the error.
func firstError(f failure) string {
	for _, l := range f.Brief {
		if goAssertion.MatchString(l) {
			return l
		}
	}
	if len(f.Brief) > 0 {
		return f.Brief[0]
	}
	return ""
}

// failureHead is a failure's one-line title, with its attempts when there
// were several.
func failureHead(f failure) string {
	switch {
	case f.attempts > 1:
		return fmt.Sprintf("%s (%d attempts)", f.Title, f.attempts)
	case f.attempts == 1:
		return f.Title + " (1 attempt)"
	}
	return f.Title
}

// --- go test output in a CI log ---

var (
	goFailHead = regexp.MustCompile(`^\s*--- FAIL: (\S+) \(`)
	goFailPkg  = regexp.MustCompile(`^FAIL\s+(\S+)\s`)
	goPanic    = regexp.MustCompile(`^(panic: |fatal error: )`)
	goStackEnd = regexp.MustCompile(`^(FAIL\s|ok\s|exit status |=== |--- )`)
)

// goStackMax caps the stack lines kept after a panic.
const goStackMax = 40

const (
	raceStart  = "WARNING: DATA RACE"
	raceEnd    = "=================="
	raceFailed = "race detected during execution of test"
)

// goLogLines is the log's lines without prefixes and blank lines. The race
// detector prints its report before the test's "--- FAIL" line; it is moved
// under the line that fails the test for it, so it reads as that test's. A
// report no test failed for (the race is outside every test, or a crash came
// first) becomes a failure of its own in its package.
func goLogLines(text string) []string {
	var lines, race []string
	inRace := false
	flush := func(indent string) {
		for _, l := range race[:min(len(race), goStackMax)] {
			lines = append(lines, indent+l)
		}
		race, inRace = nil, false
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(plain(logPrefix.ReplaceAllString(raw, "")), " \t\r")
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case trimmed == raceStart:
			inRace = true
			race = append(race, line)
		case trimmed == raceEnd:
			inRace = false
		case goFailPkg.MatchString(line):
			if len(race) > 0 {
				lines = append(lines, "--- FAIL: data-race (no test failed for it)")
				flush("    ")
			}
			lines = append(lines, line)
		case inRace:
			race = append(race, line)
		case strings.HasSuffix(trimmed, raceFailed):
			lines = append(lines, line)
			flush(line[:len(line)-len(strings.TrimLeft(line, " \t"))])
		default:
			lines = append(lines, line)
		}
	}
	return lines
}

// parseGoLog reads the failing tests from go test's plain output in a
// --log-failed log: each "--- FAIL: Test" block with the lines indented
// under it, and the package from the "FAIL <pkg>" line after it. A parent
// whose only lines are its failing subtests isn't reported on its own; a
// failing test without lines (a bare t.Fail) is. A panic or fatal error
// after a "--- FAIL" line, with its stack, belongs to that test.
func parseGoLog(text string) []failure {
	type block struct {
		indent int
		name   string
		pkg    string
		lines  []string
		own    bool
	}
	var blocks, open []*block
	var panicked *block // the test a panic's stack lines go to
	stack := 0
	for _, line := range goLogLines(text) {
		if panicked != nil {
			if !goStackEnd.MatchString(line) {
				if stack < goStackMax {
					panicked.lines = append(panicked.lines, line)
				}
				stack++
				continue
			}
			panicked = nil
		}
		if goPanic.MatchString(line) && len(blocks) > 0 {
			panicked = blocks[len(blocks)-1]
			if len(open) > 0 {
				panicked = open[len(open)-1]
			}
			panicked.lines, panicked.own, stack = append(panicked.lines, line), true, 0
			open = nil
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		for len(open) > 0 && indent <= open[len(open)-1].indent {
			open = open[:len(open)-1]
		}
		if m := goFailHead.FindStringSubmatch(line); m != nil {
			b := &block{indent: indent, name: m[1], lines: []string{strings.TrimSpace(line)}}
			blocks, open = append(blocks, b), append(open, b)
			continue
		}
		if len(open) > 0 {
			top := open[len(open)-1]
			top.lines, top.own = append(top.lines, strings.TrimSpace(line)), true
			continue
		}
		if m := goFailPkg.FindStringSubmatch(line); m != nil {
			for _, b := range blocks {
				if b.pkg == "" {
					b.pkg = m[1]
				}
			}
		}
	}
	var out []failure
	for i, b := range blocks {
		// A parent: go test prints its failing subtests right after it,
		// indented deeper.
		parent := i+1 < len(blocks) && blocks[i+1].indent > b.indent
		if parent && !b.own {
			continue
		}
		title := b.name
		if b.pkg != "" {
			title = b.pkg + " " + b.name
		}
		detail := strings.Join(b.lines, "\n") + "\n"
		if b.pkg != "" {
			detail += "FAIL " + b.pkg + "\n"
		}
		out = append(out, failure{Title: title, Brief: goBrief(detail), Detail: detail})
	}
	return out
}

// --- dev ci log and dev ci trace ---

func cmdCIFailure(sub string, args []string, out io.Writer) error {
	summary := "ci log [--run ID] [--failure N]"
	if sub == "trace" {
		summary = "ci trace --failure N [--run ID]"
	}
	fs := newFlags("ci "+sub, summary, out)
	id := fs.Int64("run", 0, "the run to read, any branch's (default: HEAD's)")
	n := fs.Int("failure", 0, "the failure's number, as dev ci lists it")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() > 0 {
		return usageError{"unexpected argument " + fs.Arg(0)}
	}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "failure" })
	switch {
	case set && *n < 1:
		return usageError{"--failure must be 1 or more"}
	case sub == "trace" && !set:
		return usageError{"want --failure N"}
	}
	if err := githubAccount(); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	run, err := runFor(root, *id)
	if err != nil {
		return err
	}
	if sub == "trace" {
		return traceFailure(root, run, *n, out)
	}
	return printCIFailures(root, run, *n, out)
}

// runFor is run id, any branch's, or with id 0 the CI run of HEAD.
func runFor(root string, id int64) (ciRun, error) {
	if id != 0 {
		return viewRun(root, id)
	}
	sha, err := output(root, "git", "rev-parse", "HEAD")
	if err != nil {
		return ciRun{}, err
	}
	return findRun(root, sha, false, time.Now(), 0)
}

// pickFailure is failure n of the run, or a usage error naming the range.
func pickFailure(run ciRun, fs []ciFailure, n int) (ciFailure, error) {
	if n < 1 || n > len(fs) {
		if len(fs) == 0 {
			return ciFailure{}, usageError{fmt.Sprintf("run %d has no test failures to show (dev ci lists what failed)", run.ID)}
		}
		return ciFailure{}, usageError{fmt.Sprintf("--failure must be 1 to %d", len(fs))}
	}
	return fs[n-1], nil
}

// printCIFailures lists the run's failures, or prints failure n in full:
// each attempt's error with its expected and received values and call log,
// or a Go test's output with its assertion.
func printCIFailures(root string, run ciRun, n int, out io.Writer) error {
	reports := runFailures(root, run)
	fs := numbered(reports)
	if n != 0 {
		f, err := pickFailure(run, fs, n)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%d. %s\njob: %s, run %d\n%s\n", f.n, failureHead(f.failure), f.job.job.Name, run.ID, strings.TrimRight(f.Detail, "\n"))
		return nil
	}
	if len(reports) == 0 {
		fmt.Fprintf(out, "ci: run %d has no failed jobs (%s)\n", run.ID, runState(run))
		return nil
	}
	i := 0
	for _, r := range reports {
		fmt.Fprintf(out, "%s:\n", r.job.Name)
		for range r.failures {
			f := fs[i]
			i++
			fmt.Fprintf(out, "  %d. %s\n", f.n, failureHead(f.failure))
		}
		for _, l := range r.lines {
			fmt.Fprintln(out, "  | "+l)
		}
	}
	return nil
}

func runState(run ciRun) string {
	if run.Status != "completed" {
		return run.Status
	}
	return run.Conclusion
}

// traceFailure downloads the failing e2e test's error context and traces,
// prints their paths, and prints each trace's failing step with its log.
func traceFailure(root string, run ciRun, n int, out io.Writer) error {
	reports := runFailures(root, run)
	f, err := pickFailure(run, numbered(reports), n)
	if err != nil {
		// An e2e job whose JSON report couldn't be read has no numbered
		// failures, so none of its tests can be traced: say so.
		for _, r := range reports {
			if r.engine != "" && r.noJSON != "" {
				return fmt.Errorf("%v; %s: %s, so its failing tests have no numbers or traces", err, r.job.Name, r.noJSON)
			}
		}
		return err
	}
	if f.job.engine == "" {
		return usageError{fmt.Sprintf("failure %d is not an e2e test; it has no trace (dev ci log --failure %d)", n, n)}
	}
	if len(f.files) == 0 {
		return fmt.Errorf("failure %d has no error context or trace in its report", n)
	}
	dir, err := downloadArtifact(root, run, reportArtifact(f.job.engine))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d. %s\n", f.n, failureHead(f.failure))
	for _, rel := range f.files {
		p := filepath.Join(dir, filepath.FromSlash(artifactPath(rel)))
		if !inside(dir, p) { // the report is CI's: never read outside the artifact
			fmt.Fprintf(out, "outside the artifact, not read: %s\n", rel)
			continue
		}
		shown := filepath.ToSlash(relPath(p, root))
		if _, err := os.Stat(p); err != nil {
			fmt.Fprintf(out, "missing from the artifact: %s\n", artifactPath(rel))
			continue
		}
		if !strings.HasSuffix(p, ".zip") {
			fmt.Fprintf(out, "error context: %s\n", shown)
			continue
		}
		fmt.Fprintf(out, "trace: %s\n", shown)
		step, err := traceStep(p)
		switch {
		case err != nil:
			fmt.Fprintf(out, "  trace not read: %v\n", err)
		case step == nil:
			fmt.Fprintln(out, "  no failing step in the trace")
		default:
			for _, l := range step.lines() {
				fmt.Fprintln(out, "  "+l)
			}
		}
	}
	return nil
}

// inside says whether p is dir or a path under it.
func inside(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// artifactPath is an attachment's path inside the report artifact, which
// holds the checkout's test-results/ folder.
func artifactPath(p string) string {
	p = filepath.ToSlash(p)
	if i := strings.Index(p, "test-results/"); i > 0 {
		return p[i:]
	}
	return p
}

// --- Playwright traces ---

type traceAction struct {
	name    string
	start   float64
	order   int
	logs    []string
	err     string
	done    bool
	logOnly bool // seen only through its log lines
}

// lines is the action, its log as Playwright wrote it while waiting, and
// its error.
func (a *traceAction) lines() []string {
	state := "failing step"
	if !a.done {
		state = "unfinished step"
	}
	out := []string{state + ": " + a.name}
	for _, l := range a.logs {
		out = append(out, "  "+strings.TrimSpace(l))
	}
	for _, l := range brief(a.err, briefLines) {
		out = append(out, "error: "+strings.TrimSpace(l))
	}
	return out
}

// traceStep reads a trace.zip's *.trace files and returns the step that
// failed (failingStep): the last action that ended with an error, else the
// last action that never ended (a test timeout). nil when there is none.
func traceStep(path string) (*traceAction, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var all []*traceAction
	for _, file := range z.File {
		if !strings.HasSuffix(file.Name, ".trace") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		actions, err := readTrace(rc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name, err)
		}
		for _, a := range actions {
			a.order = len(all)
			all = append(all, a)
		}
	}
	return failingStep(all), nil
}

// failingStep picks the step that failed: the errored action that started
// last (an earlier error was caught, or is a step wrapping this one), else
// the unfinished one that started last. Having a log only breaks a tie
// between actions that started together (the runner's step for a browser
// action and the action itself).
func failingStep(all []*traceAction) *traceAction {
	rank := func(a *traceAction) int {
		switch {
		case a.logOnly:
			return -1
		case a.err != "":
			return 2
		case !a.done:
			return 1
		}
		return -1
	}
	later := func(a, b *traceAction) bool {
		switch {
		case a.start != b.start:
			return a.start > b.start
		case (len(a.logs) > 0) != (len(b.logs) > 0):
			return len(a.logs) > 0
		}
		return a.order > b.order
	}
	var best *traceAction
	for _, a := range all {
		if rank(a) < 0 {
			continue
		}
		if best == nil || rank(a) > rank(best) || rank(a) == rank(best) && later(a, best) {
			best = a
		}
	}
	return best
}

// readTrace reads one *.trace file: a JSON event per line. Actions are
// "before" events, their log lines "log" events and their end, with any
// error, an "after" event, all tied by callId.
func readTrace(r io.Reader) ([]*traceAction, error) {
	byID := map[string]*traceAction{}
	var order []*traceAction
	get := func(id string) *traceAction {
		a := byID[id]
		if a == nil {
			a = &traceAction{logOnly: true}
			byID[id] = a
			order = append(order, a)
		}
		return a
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 64*1024*1024)
	for sc.Scan() {
		var e struct {
			Type      string          `json:"type"`
			CallID    string          `json:"callId"`
			StartTime float64         `json:"startTime"`
			APIName   string          `json:"apiName"`
			Title     string          `json:"title"`
			Class     string          `json:"class"`
			Method    string          `json:"method"`
			Params    json.RawMessage `json:"params"`
			Message   string          `json:"message"`
			Error     json.RawMessage `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.CallID == "" {
			continue
		}
		switch e.Type {
		case "before":
			a := get(e.CallID)
			a.logOnly, a.start, a.name = false, e.StartTime, actionName(e.APIName, e.Title, e.Class, e.Method, e.Params)
		case "log":
			a := get(e.CallID)
			a.logs = append(a.logs, e.Message)
		case "after":
			a := get(e.CallID)
			a.done, a.err = true, traceError(e.Error)
		}
	}
	return order, sc.Err()
}

func actionName(api, title, class, method string, params json.RawMessage) string {
	name := api
	if name == "" {
		name = title
	}
	if name == "" {
		name = strings.TrimPrefix(class+"."+method, ".")
	}
	var p struct {
		Selector string `json:"selector"`
	}
	if json.Unmarshal(params, &p) == nil && p.Selector != "" && !strings.Contains(name, p.Selector) {
		name += "(" + p.Selector + ")"
	}
	return name
}

// traceError is an "after" event's error message: {message, name} in
// current traces, {error: {message, name}} in older ones.
func traceError(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	type msg struct {
		Message string `json:"message"`
		Name    string `json:"name"`
	}
	var e struct {
		msg
		Error *msg `json:"error"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return string(raw)
	}
	m := e.msg
	if e.Error != nil {
		m = *e.Error
	}
	text := plain(m.Message)
	if m.Name != "" && !strings.HasPrefix(text, m.Name) {
		text = m.Name + ": " + text
	}
	return text
}
