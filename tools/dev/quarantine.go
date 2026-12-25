package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Flaky tests. A browser test that passes only on retry fails the
// e2e gate and the CI job, unless .flaky-quarantine.txt lists it with its
// issue. A quarantined test still runs and is reported, but fails nothing.
// dev check, dev ship, make e2e (CI) and dev ci all judge a run here.

// quarantineFile lists the quarantined tests.
const quarantineFile = ".flaky-quarantine.txt"

// A quarantined test is one line of the list:
// KEY [project] web/e2e/<spec>.spec.ts <full title>.
type quarantined struct {
	line    int
	key     string
	project string // "": every project
	spec    string // relative to web/e2e
	title   string // describe blocks first, joined with titleSep
}

type quarantine []quarantined

// find is the entry for a failure's test.
func (q quarantine) find(f failure) (quarantined, bool) {
	i := slices.IndexFunc(q, func(e quarantined) bool {
		return e.spec == normSpec(f.spec) && e.title == f.name && (e.project == "" || e.project == f.project)
	})
	if i < 0 {
		return quarantined{}, false
	}
	return q[i], true
}

var (
	quarantineKey  = regexp.MustCompile(`^(?:` + strings.Join(projects, "|") + `)-[1-9]\d*$`)
	quarantineTest = regexp.MustCompile(`^(?:\[([^\]]*)\]\s+)?(web/e2e/\S+\.spec\.ts)(:\d+)?\s+(\S.*)$`)
)

// parseQuarantine reads the list. Lines it can't use quarantine nothing and
// are named in problems, as file:line messages.
func parseQuarantine(raw string) (list quarantine, problems []string) {
	for i, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(why string) { problems = append(problems, fmt.Sprintf("%s:%d: %s", quarantineFile, i+1, why)) }
		key, rest, _ := strings.Cut(line, " ")
		m := quarantineTest.FindStringSubmatch(strings.TrimSpace(rest))
		switch {
		case !quarantineKey.MatchString(key):
			bad("no issue key: start the line with the flaky test's issue, such as FEN-220")
		case m == nil:
			bad("want KEY [project] web/e2e/<spec>.spec.ts <full title>")
		case m[3] != "":
			bad("leave out the line number (" + m[3] + "): lines move")
		case m[1] != "" && !slices.Contains(projectOrder, m[1]):
			bad(fmt.Sprintf("no Playwright project %q (%s)", m[1], strings.Join(projectOrder, ", ")))
		default:
			list = append(list, quarantined{line: i + 1, key: key, project: m[1], spec: normSpec(m[2]), title: m[4]})
		}
	}
	return list, problems
}

// loadQuarantine is the checkout's list; without the file nothing is
// quarantined.
func loadQuarantine(root string) quarantine {
	raw, err := os.ReadFile(filepath.Join(root, quarantineFile))
	if err != nil {
		return nil
	}
	list, _ := parseQuarantine(string(raw))
	return list
}

// quarantineAt is the list of the commit a CI run tested, or the checkout's
// when that commit isn't here. ok is false when there is no list: the run is
// from before the rule.
func quarantineAt(root, sha string) (list quarantine, ok bool) {
	if fullSHA.MatchString(sha) {
		if _, err := output(root, "git", "cat-file", "-e", sha+"^{commit}"); err == nil {
			raw, err := output(root, "git", "show", sha+":"+quarantineFile)
			if err != nil {
				return nil, false
			}
			list, _ = parseQuarantine(raw)
			return list, true
		}
	}
	if _, err := os.Stat(filepath.Join(root, quarantineFile)); err != nil {
		return nil, false
	}
	return loadQuarantine(root), true
}

// lintQuarantine fails on an entry without an issue key, in another form, or
// for a test that is gone.
func lintQuarantine(root string, w io.Writer) error {
	raw, err := os.ReadFile(filepath.Join(root, quarantineFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	list, problems := parseQuarantine(string(raw))
	for _, e := range list {
		src, err := os.ReadFile(filepath.Join(root, "web", "e2e", filepath.FromSlash(e.spec)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s:%d: no spec web/e2e/%s", quarantineFile, e.line, e.spec))
			continue
		}
		if part, ok := missingTitle(string(src), e.title); !ok {
			problems = append(problems, fmt.Sprintf("%s:%d: web/e2e/%s has no test or describe %q", quarantineFile, e.line, e.spec, part))
		}
	}
	if len(problems) == 0 {
		return nil
	}
	fmt.Fprintln(w, strings.Join(problems, "\n"))
	return fmt.Errorf("%d bad line(s) in %s", len(problems), quarantineFile)
}

var (
	// test and its aliases: freshTest, workerTest, fresh.
	testCall     = regexp.MustCompile(`(?i)\b(?:\w*test|fresh)(?:\.\w+)*\(\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"|` + "`((?:[^`\\\\]|\\\\.)*)`" + `)`)
	jsEscape     = regexp.MustCompile(`\\(.)`)
	templatePart = regexp.MustCompile(`\$\{[^}]*\}`)
)

// missingTitle looks for each part of a full title among the tests and
// describe blocks the spec's source names, and returns the first one that
// isn't there. A template literal's ${…} stands for any text.
func missingTitle(src, title string) (part string, ok bool) {
	var names []*regexp.Regexp
	for _, m := range testCall.FindAllStringSubmatch(src, -1) {
		var pattern strings.Builder
		for i, fixed := range templatePart.Split(m[3], -1) {
			if i > 0 {
				pattern.WriteString(".*")
			}
			pattern.WriteString(regexp.QuoteMeta(jsEscape.ReplaceAllString(fixed, "$1")))
		}
		if m[3] == "" {
			pattern.WriteString(regexp.QuoteMeta(jsEscape.ReplaceAllString(m[1]+m[2], "$1")))
		}
		names = append(names, regexp.MustCompile("^"+pattern.String()+"$"))
	}
	for _, p := range strings.Split(title, titleSep) {
		if !slices.ContainsFunc(names, func(n *regexp.Regexp) bool { return n.MatchString(p) }) {
			return p, false
		}
	}
	return "", true
}

// --- judging a run ---

const flakyHint = "a flaky test fails the gate: fix it. Only when main is flaky there too (dev ci history), list it in " +
	quarantineFile + ` with its issue (README, "Flaky tests")`

// A ruling is what judge decided about a run.
type ruling struct {
	incomplete bool   // a named spec never ran
	blocking   int    // failures made of flaky tests
	forgiven   int    // failed tests that are quarantined
	hint       string // what to do about the blocking ones
}

// judge applies the flaky rule to a run's summary: a flaky test becomes a
// failure and, for a gate, a quarantined test only a warning, also when every
// attempt failed. dev e2e is no gate: it is how one looks into a quarantined
// test, so there the list doesn't count.
func (s *summary) judge(list quarantine, gate bool) {
	note := " (flaky: passed on retry)"
	if gate {
		note = " (flaky: passed on retry, not quarantined)"
	}
	var failures []failure
	for _, f := range s.failures {
		e, ok := list.find(f)
		if !ok {
			failures = append(failures, f)
			continue
		}
		ft := f.asFlaky(len(s.warnings))
		ft.Quarantine = "quarantined (" + e.key + "), failed"
		s.flaky = append(s.flaky, ft)
		s.warnings = append(s.warnings, ft.Quarantine+": "+f.Title)
		s.ruling.forgiven++
	}
	var unlisted []failure
	for i := range s.flaky {
		ft := &s.flaky[i]
		if ft.Quarantine != "" {
			continue
		}
		if e, ok := list.find(ft.run); ok {
			ft.Quarantine = "quarantined (" + e.key + "), flaky"
			s.warnings[ft.warning] = ft.Quarantine + " (passed on retry): " + ft.Title
			continue
		}
		f := ft.run
		f.Title += note
		unlisted = append(unlisted, f)
		s.ruling.blocking++
	}
	s.failures = append(failures, merge(unlisted)...)
	// In a serial block, a failed test keeps the ones after it from running.
	if s.ruling.forgiven > 0 && s.notRun > 0 {
		s.failures = append(s.failures, failure{Title: fmt.Sprintf("run error: a quarantined test failed and %d test(s) did not run", s.notRun)})
	}
	if gate && s.ruling.blocking > 0 {
		s.ruling.hint = flakyHint
	}
	// Anything else that failed, such as the run itself, isn't forgiven.
	if len(s.failures) > 0 {
		s.ruling.forgiven = 0
	}
}

var errFlaky = errors.New("flaky tests")

// verdict is a run's result after the rule, from Playwright's own: a passing
// run with a blocking flaky test fails, and one whose only failures are
// quarantined tests passes. Playwright exits with 1 for failed tests; any
// other code (an interrupt, a crash) stays a failure.
func (r ruling) verdict(ran error) error {
	if ran == nil {
		if r.incomplete {
			return errors.New("incomplete test selection")
		}
		if r.blocking > 0 {
			return errFlaky
		}
		return nil
	}
	var code interface{ ExitCode() int }
	if r.forgiven > 0 && errors.As(ran, &code) && code.ExitCode() == 1 {
		return nil
	}
	return ran
}

// unreadableReport fails a run that passed but whose report can't be read.
func unreadableReport(err error) *summary {
	return &summary{
		counts:   "e2e: no report",
		failures: []failure{{Title: "run error: the JSON report can't be read, so flaky tests are not known", Detail: err.Error()}},
		ruling:   ruling{blocking: 1},
	}
}

func readPlaywright(path, root string) (*summary, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parsePlaywright(raw, "web/e2e/", root)
}

// --- dev e2e --failed ---

// rerunFile lists the tests that failed, were flaky or didn't get their turn
// in the checkout's last e2e run, as a Playwright test list. Playwright's own
// --last-failed leaves out the flaky ones.
func rerunFile(root string) string {
	return filepath.Join(root, "test-results", "dev", "e2e-failed-tests.txt")
}

func testListLine(project, spec string, titles []string) string {
	return "[" + project + "]" + titleSep + spec + titleSep + strings.Join(titles, titleSep) + "\n"
}

func saveRerun(root string, tests []string) error {
	if err := os.MkdirAll(filepath.Dir(rerunFile(root)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(rerunFile(root), []byte(strings.Join(tests, "")), 0o644)
}

// --- dev quarantine ---

// exitStatus is an exit code given on the command line.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }
func (e exitStatus) ExitCode() int { return int(e) }

// cmdQuarantine checks the list (make lint) or, with --report, judges a
// Playwright run by it (make e2e, which CI runs).
func cmdQuarantine(args []string, out io.Writer) error {
	fs := newFlags("quarantine", "quarantine [--report FILE [--exit N]]", out)
	report := fs.String("report", "", "a Playwright JSON report: fail when the run did, its quarantined tests aside, or a test not in the list was flaky")
	code := fs.Int("exit", 0, "with --report: the exit code Playwright ended with")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() > 0 {
		return usageError{"unexpected argument " + fs.Arg(0)}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if *report == "" {
		return lintQuarantine(root, out)
	}
	return judgeReport(root, *report, *code, out)
}

func judgeReport(root, report string, code int, out io.Writer) error {
	var ran error
	if code != 0 {
		ran = exitStatus(code)
	}
	s, err := readPlaywright(report, root)
	if err != nil {
		return errors.Join(ran, fmt.Errorf("the JSON report can't be read: %w", err))
	}
	s.judge(loadQuarantine(root), true)
	for _, f := range s.flaky {
		if f.Quarantine != "" {
			fmt.Fprintf(out, "%s: %s\n", f.Quarantine, f.Title)
		}
	}
	for _, f := range s.failures {
		fmt.Fprintln(out, "failed: "+f.Title)
	}
	if s.ruling.hint != "" {
		fmt.Fprintln(out, s.ruling.hint)
	}
	return s.ruling.verdict(ran)
}
