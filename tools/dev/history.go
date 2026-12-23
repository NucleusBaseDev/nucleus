package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// dev ci history (AIO-27): how one e2e test did in a branch's last CI runs,
// per run and Playwright project, so an agent can tell whether a failure is
// its batch's or was there before. It reads each e2e job's Playwright JSON
// report artifact (AIO-18) and, for runs without one, the job's result or
// its failed log. A run on main that reused its pull request's (cireuse.go)
// shows that run's results.

// outcome is a test's result in one project of one run; a larger value is
// worse, so several matching tests fold into the worst of them.
type outcome int

const (
	notRun  outcome = iota // the job was skipped, or the test isn't in the run
	unknown                // the job was cancelled, or its log couldn't be read
	passed
	flaky // passed on retry
	failed
)

func (o outcome) String() string {
	return [...]string{"not run", "?", "passed", "flaky", "failed"}[o]
}

// A cell is one project's outcome in one run; guessed says it came from the
// job's result or log rather than a JSON report.
type cell struct {
	o       outcome
	guessed bool
}

func (c cell) String() string {
	if c.guessed && c.o != notRun {
		return c.o.String() + "*"
	}
	return c.o.String()
}

// engineProjects is which Playwright projects each CI e2e job runs, as in
// .github/workflows/ci.yml: used only for a run without a JSON report.
var engineProjects = map[string][]string{
	"chromium": {"desktop", "phone-touch"},
	"firefox":  {"firefox"},
	"webkit":   {"webkit"},
}

// projectOrder is the column order; other projects follow, sorted.
var projectOrder = []string{"desktop", "phone-touch", "firefox", "webkit"}

// A testTarget is what dev ci history looks for: a spec file, with or
// without a test's line, or a test title (any part of it, case ignored).
type testTarget struct {
	raw   string
	file  string // relative to web/e2e
	line  int    // 0: any test of the file
	title string // lower case
}

var specArg = regexp.MustCompile(`^(.+\.(?:spec|test)\.[cm]?[jt]sx?)(?::(\d+))?$`)

func parseTarget(s string) testTarget {
	s = strings.TrimSpace(s)
	if m := specArg.FindStringSubmatch(s); m != nil {
		line, _ := strconv.Atoi(m[2])
		return testTarget{raw: s, file: normSpec(m[1]), line: line}
	}
	return testTarget{raw: s, title: strings.ToLower(s)}
}

// normSpec is a spec path relative to the test folder (web/e2e).
func normSpec(p string) string {
	p = strings.TrimPrefix(strings.ReplaceAll(filepath.ToSlash(p), `\`, "/"), "./")
	p = strings.TrimPrefix(p, "web/")
	return strings.TrimPrefix(p, "e2e/")
}

func (t testTarget) match(file string, line int, title string) bool {
	if t.title != "" {
		return strings.Contains(strings.ToLower(title), t.title)
	}
	return normSpec(file) == t.file && (t.line == 0 || line == t.line)
}

// reportOutcomes reads a Playwright JSON report: every project in it (not
// run unless a matching test ran there) and the matching tests' outcomes;
// found says whether any test matched.
func reportOutcomes(raw []byte, t testTarget) (got map[string]outcome, found bool, err error) {
	var r pwReport
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, false, fmt.Errorf("playwright report: %w", err)
	}
	got = map[string]outcome{}
	var walk func(s pwSuite, chain []string)
	walk = func(s pwSuite, chain []string) {
		for _, sp := range s.Specs {
			title := strings.Join(append(slices.Clone(chain), sp.Title), " › ")
			hit := t.match(sp.File, sp.Line, title)
			found = found || hit
			for _, test := range sp.Tests {
				o := notRun
				if hit {
					switch test.Status {
					case "expected":
						o = passed
					case "flaky":
						o = flaky
					case "unexpected":
						o = failed
					}
				}
				got[test.ProjectName] = max(got[test.ProjectName], o)
			}
		}
		for _, c := range s.Suites {
			walk(c, append(slices.Clone(chain), c.Title))
		}
	}
	for _, top := range r.Suites { // the top suite is the file itself
		walk(top, nil)
	}
	return got, found, nil
}

var (
	// "  2 failed", "  1 flaky", "  40 passed (2.1m)": a section of
	// Playwright's closing summary.
	summaryHead = regexp.MustCompile(`^\s*\d+ (failed|flaky|passed|skipped|interrupted|did not run)\b`)
	// "    [webkit] › comments.spec.ts:55:3 › comments › adds a comment ───"
	summaryTest = regexp.MustCompile(`^\s*\[([\w-]+)\] › (\S+?):(\d+):\d+ › (.+?)[\s─]*$`)
)

// logOutcomes reads the tests named in the failed and flaky sections of
// the closing summary in a job's --log-failed output.
func logOutcomes(text string, t testTarget) map[string]outcome {
	got := map[string]outcome{}
	section := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(plain(logPrefix.ReplaceAllString(raw, "")), " \r")
		if m := summaryHead.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		m := summaryTest.FindStringSubmatch(line)
		if m == nil {
			section = ""
			continue
		}
		n, _ := strconv.Atoi(m[3])
		if !t.match(m[2], n, m[4]) {
			continue
		}
		switch section {
		case "failed":
			got[m[1]] = max(got[m[1]], failed)
		case "flaky":
			got[m[1]] = max(got[m[1]], flaky)
		}
	}
	return got
}

// runCells is each project's cell in one run, from its e2e jobs; reports
// counts the JSON reports read and found says whether one named the test.
func runCells(root string, run ciRun, t testTarget) (cells map[string]cell, reports int, found bool) {
	cells = map[string]cell{}
	set := func(p string, c cell) {
		if old, ok := cells[p]; !ok || c.o > old.o {
			cells[p] = c
		}
	}
	for _, j := range sortedJobs(run.Jobs) {
		m := e2eJob.FindStringSubmatch(j.Name)
		if m == nil {
			continue
		}
		engine := m[1]
		projects := engineProjects[engine]
		if projects == nil {
			projects = []string{engine}
		}
		if j.Conclusion == "skipped" {
			for _, p := range projects {
				set(p, cell{o: notRun})
			}
			continue
		}
		if dir, err := downloadArtifact(root, run, jsonArtifact(engine)); err == nil {
			if raw, err := os.ReadFile(filepath.Join(dir, "e2e.json")); err == nil {
				if got, hit, err := reportOutcomes(raw, t); err == nil {
					reports++
					found = found || hit
					for p, o := range got {
						set(p, cell{o: o})
					}
					continue
				}
			}
		}
		// No JSON report: the job's result, or for a failed job its log.
		base := unknown
		var named map[string]outcome
		switch j.Conclusion {
		case "success":
			base = passed
		case "failure":
			if text, err := gh(root, "run", "view", "--job", strconv.FormatInt(j.ID, 10), "--log-failed"); err == nil {
				base, named = passed, logOutcomes(text, t)
			}
		}
		for _, p := range projects {
			set(p, cell{o: max(base, named[p]), guessed: true})
		}
		for p, o := range named {
			set(p, cell{o: o, guessed: true})
		}
	}
	return cells, reports, found
}

// historyRun is a run as gh run list reports it.
type historyRun struct {
	ID        int64     `json:"databaseId"`
	HeadSHA   string    `json:"headSha"`
	CreatedAt time.Time `json:"createdAt"`
}

func cmdCIHistory(args []string, out io.Writer) error {
	fs := newFlags("ci history", "ci history <spec[:line] | test title> [--branch main] [--runs 10]", out)
	branch := fs.String("branch", "main", "the branch whose CI runs to read")
	runs := fs.Int("runs", 10, "how many of its last completed runs")
	rest, err := parseMixed(fs, args)
	if err != nil {
		return helpOK(err)
	}
	if len(rest) != 1 || strings.TrimSpace(rest[0]) == "" {
		return usageError{"want one test: a spec[:line] such as web/e2e/comments.spec.ts:55, or part of its title in quotes"}
	}
	if *runs < 1 {
		return usageError{"--runs must be 1 or more"}
	}
	if err := githubAccount(); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return ciHistory(root, parseTarget(rest[0]), *branch, *runs, out)
}

// ciHistory prints one row per completed run of branch, newest first, with
// the test's outcome in each project, and a summary line of counts.
func ciHistory(root string, t testTarget, branch string, n int, out io.Writer) error {
	list, err := gh(root, "run", "list", "--branch", branch, "--workflow", "CI", "--status", "completed",
		"--limit", strconv.Itoa(n), "--json", "databaseId,headSha,createdAt")
	if err != nil {
		return err
	}
	var hist []historyRun
	if err := json.Unmarshal([]byte(list), &hist); err != nil {
		return fmt.Errorf("gh run list: %w", err)
	}
	if len(hist) == 0 {
		fmt.Fprintf(out, "ci history: no completed CI runs on %s\n", branch)
		return nil
	}
	rows := make([]map[string]cell, len(hist))
	seen := map[string]bool{}
	reports, found := 0, false
	source := make([]int64, len(hist)) // the pull request run a run reused
	for i, h := range hist {
		run, err := viewRun(root, h.ID)
		if err != nil {
			return err
		}
		if id := reusedRunID(root, run); id != 0 {
			if run, err = viewRun(root, id); err != nil {
				return err
			}
			source[i] = id
		}
		var nrep int
		var hit bool
		rows[i], nrep, hit = runCells(root, run, t)
		reports, found = reports+nrep, found || hit
		for p := range rows[i] {
			seen[p] = true
		}
	}
	var cols []string
	for _, p := range projectOrder {
		if seen[p] {
			cols = append(cols, p)
		}
	}
	var others []string
	for p := range seen {
		if !slices.Contains(projectOrder, p) {
			others = append(others, p)
		}
	}
	slices.Sort(others)
	cols = append(cols, others...)

	fmt.Fprintf(out, "ci history: %s on %s, last %d completed run(s), newest first\n", t.raw, branch, len(hist))
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprint(tw, "run\tcommit\tdate (UTC)")
	for _, c := range cols {
		fmt.Fprint(tw, "\t"+c)
	}
	fmt.Fprintln(tw)
	var nFailed, nFlaky, nNotRun, nUnknown int
	guessed, reused := false, false
	for i, h := range hist {
		sha := h.HeadSHA
		if len(sha) > 7 {
			sha = sha[:7]
		}
		id := strconv.FormatInt(h.ID, 10)
		if source[i] != 0 {
			id, reused = fmt.Sprintf("%d=%d", h.ID, source[i]), true
		}
		fmt.Fprintf(tw, "%s\t%s\t%s", id, sha, h.CreatedAt.UTC().Format("2006-01-02 15:04"))
		worst := notRun
		for _, c := range cols {
			cl, ok := rows[i][c]
			if !ok {
				cl = cell{o: notRun}
			}
			worst = max(worst, cl.o)
			guessed = guessed || cl.guessed && cl.o != notRun
			fmt.Fprint(tw, "\t"+cl.String())
		}
		fmt.Fprintln(tw)
		switch worst {
		case failed:
			nFailed++
		case flaky:
			nFlaky++
		case notRun:
			nNotRun++
		case unknown:
			nUnknown++
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if guessed {
		fmt.Fprintln(out, "* no JSON report: from the job's result or its failed log (flaky shows only in a failed job's log)")
	}
	if reused {
		fmt.Fprintln(out, "A=B: run A reused run B, the pull request's run of the same code")
	}
	if reports > 0 && !found {
		fmt.Fprintf(out, "note: none of the %d JSON report(s) names %s; check the spec path, line or title\n", reports, t.raw)
	}
	line := fmt.Sprintf("summary: failed %d of %d runs, flaky %d", nFailed, len(hist), nFlaky)
	if nNotRun > 0 {
		line += fmt.Sprintf(", not run %d", nNotRun)
	}
	if nUnknown > 0 {
		line += fmt.Sprintf(", unknown %d", nUnknown)
	}
	fmt.Fprintln(out, line)
	return nil
}
