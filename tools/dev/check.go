package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// gateNames is the fixed order of the gates.
var gateNames = []string{"lint", "unit", "build", "e2e"}

// task is one action of a gate; it writes its output to w. report, when
// set, reduces what the runner reported to a summary (counts, failures,
// warnings); without it a failure shows the tail of the output. area
// (go, web, docs) lets a narrow change run only its tasks (changes.go).
type task struct {
	label  string
	run    func(root string, w io.Writer) error
	report func(root string, raw []byte) (*summary, error)
	area   string
	lock   bool // holds the machine-wide e2e lock while it runs (gaterun.go)
}

// in sets the task's area.
func (t task) in(area string) task {
	t.area = area
	return t
}

// problems summarises a linter or compiler that prints file:line lines.
func (t task) problems(name string) task {
	t.report = func(_ string, raw []byte) (*summary, error) { return parseProblems(name, raw), nil }
	return t
}

// reportFile reads a runner's JSON report from test-results/dev/<name>.
func reportFile(name string, parse func(raw []byte, root string) (*summary, error)) func(string, []byte) (*summary, error) {
	return func(root string, _ []byte) (*summary, error) {
		raw, err := os.ReadFile(filepath.Join(root, "test-results", "dev", name))
		if err != nil {
			return nil, err
		}
		return parse(raw, root)
	}
}

// An e2eRun is how one Playwright run behaves besides its arguments.
type e2eRun struct {
	full bool // takes the machine-wide lock
	gate bool // the quarantine list applies (quarantine.go)
	// anyTest lets the Firefox and WebKit projects run a test that isn't
	// tagged for them (web/playwright.config.ts).
	anyTest         bool
	specs, projects []string // explicit dev e2e selections, before platform defaults
}

// e2eTask runs Playwright with the JSON reporter and judges its flaky tests
// (quarantine.go). A full run holds the machine-wide e2e lock while it runs (AIO-16);
// a small one doesn't wait for it, but uses fewer workers while another run
// holds it. Each run writes to its own folder (newRunDir, AIO-22), and the
// load is sampled while it runs.
func e2eTask(r e2eRun, args ...string) task {
	s := step{dir: "web", name: "npx", args: append([]string{"playwright", "test", "--reporter=json"}, args...)}
	var (
		runDir  string
		samples []loadSample
		ran     error
	)
	return task{
		label: s.String(),
		lock:  r.full,
		run: func(root string, w io.Writer) error {
			port, err := e2ePort(os.Getenv, freePort)
			if err != nil {
				return err
			}
			if runDir, err = newRunDir(root, os.Getpid(), time.Now()); err != nil {
				return err
			}
			crowded := false
			if dir, err := gatesDir(); err == nil && !r.full {
				if held, ok := e2eLockHolder(dir, time.Now()); ok && held.PID != os.Getpid() {
					crowded = true
					fmt.Fprintf(w, "e2e: a full run holds the e2e lock (%s); using fewer workers\n", held)
				}
			}
			load, haveLoad := readLoad()
			c := s
			c.args = append(slices.Clone(s.args), fmt.Sprintf("--workers=%d", e2eWorkers(runtime.GOOS, runtime.NumCPU(), load, haveLoad, crowded)))
			c.env = append(port, e2eRunEnv(runDir)...)
			if r.anyTest {
				c.env = append(c.env, "NUCLEUS_E2E_ANY_TEST=1")
			}
			fmt.Fprintf(w, "e2e: %s, output in %s\n", c.args[len(c.args)-1], filepath.ToSlash(relPath(runDir, root)))
			sampler := sampleLoad(readLoad, loadEvery)
			ran = c.exec(root, w)
			samples = sampler.stop()
			return ran
		},
		report: func(root string, _ []byte) (*summary, error) {
			if runDir == "" { // the run stopped before it made its folder
				return nil, nil
			}
			s, err := readPlaywright(filepath.Join(runDir, "e2e.json"), root)
			if err != nil {
				_ = os.Remove(rerunFile(root)) // it lists an older run's tests; missing is fine
				if ran == nil {                // nobody could tell which tests were flaky
					return unreadableReport(err), nil
				}
				return nil, err
			}
			if err := saveRerun(root, s.rerun); err != nil {
				s.warnings = append(s.warnings, "dev e2e --failed can't rerun this run's tests: "+err.Error())
			}
			r.judgeReport(s, root)
			markLoad(s, samples, runtime.NumCPU(), loadEvery)
			if len(s.flaky) == 0 {
				return s, nil
			}
			dir, err := evidenceDir()
			if err == nil {
				err = keepEvidence(s, dir, time.Now())
			}
			if err != nil {
				s.warnings = append(s.warnings, "flaky test evidence not kept: "+err.Error())
			}
			return s, nil
		},
	}
}

func (r e2eRun) judgeReport(s *summary, root string) {
	if r.gate {
		s.judge(loadQuarantine(root), true) // lint names the lines it can't read
		return
	}
	s.judge(nil, false)
	s.checkSelection(r)
}

// e2eRunEnv keeps reports, traces and server data in each run's directory.
func e2eRunEnv(runDir string) []string {
	return []string{
		"NUCLEUS_E2E_OUT=" + runDir,
		"PLAYWRIGHT_JSON_OUTPUT_NAME=" + filepath.Join(runDir, "e2e.json"),
	}
}

// command is a task that runs a program in dir (relative to the root).
func command(dir, name string, args ...string) task {
	s := step{dir: dir, name: name, args: args}
	return task{label: s.String(), run: s.exec}
}

// gateTasks lists each gate's tasks. They mirror the Makefile targets, so
// `make` and `dev check` stay the same gates; Windows needs no make.
func gateTasks(goos string, out io.Writer) map[string][]task {
	deps := task{label: "npm ci (when web/package-lock.json changed)", run: webDeps, area: "web"}
	bin := "bin/" + exe("nucleus", goos)
	return map[string][]task{
		"lint": {
			deps,
			command("", "go", "mod", "tidy", "-diff").in("go"),
			command("", "go", "vet", "./...").problems("go vet").in("go"),
			(task{label: "dev go-lint", run: goLint}).problems("golangci-lint").in("go"),
			(task{label: "dev quarantine", run: lintQuarantine}).problems("flaky quarantine").in("go"),
			{label: "gofmt -l cmd internal tools", run: gofmtClean, area: "go"},
			{label: "dev sync-skills --check", run: func(root string, w io.Writer) error { return syncSkills(root, true, w) }, area: "docs"},
			{label: "dev api-types --check", run: func(root string, w io.Writer) error { return apiTypes(root, true, w) }, area: "go"},
			{label: "dev licences --check", run: func(root string, w io.Writer) error { return licenceNotices(root, true, w) }, area: "web"},
			{label: "dev private-details", run: privateDetails, area: "docs"},
			command("web", "npx", "oxlint", "--deny-warnings", "--format=unix").problems("oxlint").in("web"),
			command("web", "npx", "stylelint", "--formatter=unix", "src/**/*.css").problems("stylelint").in("web"),
			command("web", "node", "scripts/check-stories.ts").problems("stories").in("web"),
			command("web", "npx", "tsc", "--noEmit", "--pretty", "false", "-p", "tsconfig.app.json").problems("typecheck").in("web"),
			command("web", "npx", "tsc", "--noEmit", "--pretty", "false", "-p", "tsconfig.node.json").problems("typecheck").in("web"),
		},
		"unit": {
			deps,
			{label: "go test -json ./...", run: step{name: "go", args: []string{"test", "-json", "./..."}}.exec,
				report: func(_ string, raw []byte) (*summary, error) { return parseGoTest(raw) }, area: "go"},
			{label: "playwright install chromium (for the stories)", run: storyBrowser, area: "web"},
			{label: "vitest run", run: func(root string, w io.Writer) error {
				out := filepath.Join(root, "test-results", "dev", "vitest.json")
				_ = os.Remove(out)
				return step{dir: "web", name: "npx", args: []string{"vitest", "run", "--reporter=json", "--outputFile=" + out}}.exec(root, w)
			}, report: reportFile("vitest.json", func(raw []byte, _ string) (*summary, error) { return parseVitest(raw) }), area: "web"},
		},
		"build": {
			deps,
			command("web", "npm", "run", "build-storybook"),
			{label: "build " + bin, run: func(root string, w io.Writer) error {
				return buildApp(root, bin, compileApp(bin), w, out, false)
			}},
		},
		"e2e": e2eTasks(goos, out, fullCoverage(goos, "e2e")),
	}
}

// lockSpecs is how many spec files a narrowed e2e gate runs without taking
// the machine-wide lock.
const lockSpecs = 10

// e2eTasks is the e2e gate for the specs and projects of c. The app is built
// first unless the binary is of this code: the build gate may not have run
// here, when its pass was reused.
func e2eTasks(goos string, out io.Writer, c coverage) []task {
	bin := "bin/" + exe("nucleus", goos)
	args := []string{"--retries=1"}
	if !slices.Contains(c.Projects, everything) {
		args = append(args, projectArgs(c.Projects)...)
	}
	full := slices.Contains(c.Specs, everything)
	if !full {
		for _, s := range c.Specs {
			args = append(args, "e2e/"+s)
		}
	}
	return []task{
		{label: "npm ci (when web/package-lock.json changed)", run: webDeps, area: "web"},
		{label: "build " + bin + " (when the app changed)", run: func(root string, w io.Writer) error {
			return freshApp(root, bin, compileApp(bin), w, out)
		}},
		command("web", "npx", "playwright", "install", "chromium", "firefox", "webkit"),
		e2eTask(e2eRun{full: full || len(c.Specs) > lockSpecs, gate: true}, args...),
	}
}

// defaultProjects is which Playwright projects run when none is named: all
// of them (nil), except on Windows. Playwright's WebKit there is its own
// Windows port, not Safari: it reports SameSite cookies as None, has no
// scrollbar-color, and times out under the full parallel run (BEN-77).
// CI runs WebKit on Linux; `dev e2e --project webkit` still runs it here.
func defaultProjects(goos string) []string {
	if goos == "windows" {
		return []string{"desktop", "phone-touch", "firefox"}
	}
	return nil
}

// projectsNote says which Playwright projects e2e leaves out on this
// platform, when it runs; empty when it runs them all.
func projectsNote(goos string, gates []string) string {
	p := defaultProjects(goos)
	if p == nil || !slices.Contains(gates, "e2e") {
		return ""
	}
	return "e2e on " + goos + ": " + strings.Join(p, ", ") + " (WebKit runs in CI; dev e2e --project webkit runs it here)"
}

// windowsWorkers caps Playwright on Windows (e2eWorkers). Its default (half
// the logical cores) runs a dozen browsers against one server on a large
// machine, and Firefox then misses its timeouts (BEN-77). Every test still
// runs.
const windowsWorkers = 6

// projectArgs turns project names into Playwright --project flags.
func projectArgs(projects []string) []string {
	var args []string
	for _, p := range projects {
		if p = strings.TrimSpace(p); p != "" {
			args = append(args, "--project="+p)
		}
	}
	return args
}

// e2ePort gives the Playwright test server a free port, so checkouts that run
// e2e at the same time don't collide on the config's default (7071). A
// NUCLEUS_E2E_PORT the caller set wins.
func e2ePort(getenv func(string) string, free func() (int, error)) ([]string, error) {
	if getenv("NUCLEUS_E2E_PORT") != "" {
		return nil, nil
	}
	port, err := free()
	if err != nil {
		return nil, fmt.Errorf("finding a free port for the e2e server: %w", err)
	}
	return []string{fmt.Sprintf("NUCLEUS_E2E_PORT=%d", port)}, nil
}

// freePort asks the OS for an unused loopback port.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// webDeps runs npm ci when web/node_modules is older than the lock file,
// like the Makefile's web/node_modules/.package-lock.json rule.
func webDeps(root string, w io.Writer) error {
	lock, err := os.Stat(filepath.Join(root, "web", "package-lock.json"))
	if err != nil {
		return err
	}
	stamp, err := os.Stat(filepath.Join(root, "web", "node_modules", ".package-lock.json"))
	if err == nil && !stamp.ModTime().Before(lock.ModTime()) {
		return nil
	}
	return step{dir: "web", name: "npm", args: []string{"ci"}}.exec(root, w)
}

// storyBrowser installs the browser in which vitest opens the stories
// (web/vitest.config.ts). CI also asks for its system libraries.
func storyBrowser(root string, w io.Writer) error {
	args := append([]string{"playwright", "install"}, strings.Fields(os.Getenv("PLAYWRIGHT_INSTALL_FLAGS"))...)
	return step{dir: "web", name: "npx", args: append(args, "chromium")}.exec(root, w)
}

// webBuild builds the app into the embed folder. Vite empties that folder,
// so the tracked .gitkeep is put back, as the Makefile does.
func webBuild(root string, w io.Writer) error {
	if err := (step{dir: "web", name: "npm", args: []string{"run", "build"}}).exec(root, w); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(root, "internal", "adapter", "http", "dist", ".gitkeep"), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

func gofmtClean(root string, w io.Writer) error {
	out, err := output(root, "gofmt", "-l", "cmd", "internal", "tools")
	if err != nil {
		return err
	}
	if out != "" {
		fmt.Fprintln(w, "gofmt needed:\n"+out)
		return errors.New("gofmt needed")
	}
	return nil
}

// goBuild stamps the version the way the Makefile does.
func goBuild(root, bin string, env []string, w io.Writer) error {
	version, err := output(root, "git", "describe", "--tags", "--always", "--dirty")
	if err != nil {
		version = "dev"
	}
	s := step{name: "go", args: []string{"build", "-trimpath", "-ldflags", "-s -w -X main.version=" + version, "-o", bin, "./cmd/nucleus"},
		env: append([]string{"CGO_ENABLED=0", "GOTOOLCHAIN=auto"}, env...)}
	return s.exec(root, w)
}

func compileApp(bin string) func(string, io.Writer) error {
	web := keptWebBuild(webBuild)
	return func(root string, w io.Writer) error {
		if err := web(root, w); err != nil {
			return err
		}
		return goBuild(root, bin, nil, w)
	}
}

type checkOptions struct {
	gates      []string
	tail       int
	verbose    bool
	showCounts bool // include the passing summary without streaming the log
	logDir     string
	// logFlag is what `dev log <gate>` needs to read logDir (" --at" for
	// dev e2e --at); the failure hints include it.
	logFlag string
	// lockDir holds the gate-run files and the e2e lock (gaterun.go); empty:
	// neither. command names this run there; noWait stops instead of
	// waiting for the lock.
	lockDir string
	command string
	noWait  bool
	// after, when set, is told each gate's result as it ends (passes.go).
	after func(gate string, res gateResult)
}

func cmdCheck(args []string, out io.Writer) error {
	fs := newFlags("check", "check [--all] [--only lint,unit] [--skip e2e] [--no-wait] [--tail N] [-v]", out)
	noWait := fs.Bool("no-wait", false, "exit 3 instead of waiting when another full e2e run holds the machine-wide lock")
	all := fs.Bool("all", false, "run every gate in full, whatever changed or already passed")
	only := fs.String("only", "", "comma-separated gates to run in full, also when they already passed (default: the gates the change needs and that have not passed on this code)")
	skip := fs.String("skip", "", "comma-separated gates to leave out")
	tailN := fs.Int("tail", 30, "lines of a failing gate's output to print")
	verbose := fs.Bool("v", false, "stream every gate's full output")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	o := planOptions{all: *all, only: *only, skip: *skip}
	if !*all && *only == "" {
		if err := fetchMain(root); err != nil {
			o.unfetched = true
			fmt.Fprintf(out, "note: could not fetch origin/main: %v\n", err)
		}
	}
	plan, err := planCheck(root, o, out)
	if err != nil {
		return err
	}
	return runPlan(root, plan, checkOptions{tail: *tailN, verbose: *verbose, command: "dev check", noWait: *noWait}, out)
}

// fetchMain updates origin/main, so a branch that is behind it is seen. It
// never asks for a password and gives up after 20 seconds.
func fetchMain(root string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "fetch", "--quiet", "origin", "main")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, clip(strings.TrimSpace(string(out))))
	}
	return nil
}

type planOptions struct {
	all  bool // every gate in full, no pass reused
	only string
	skip string

	// origin/main could not be fetched: the branch may be behind it, so the
	// change needs every gate in full.
	unfetched bool
}

// A checkPlan is what one run does: the gates to run with their tasks, what
// each covers when it passes, and the recorded passes that stand for the
// other gates the change needs.
type checkPlan struct {
	gates   []string
	tasks   map[string][]task
	covers  map[string]coverage
	reused  map[string]gatePass
	code    codeState
	codeErr error // the code could not be read: nothing is reused or recorded
}

// planCheck decides what to run and prints it, with the reason, as the first
// line. Without --all or --only it is what the change needs, less the gates
// that already passed on this code (passes.go); --skip applies on top.
func planCheck(root string, o planOptions, out io.Writer) (checkPlan, error) {
	gates, err := pickGates(o.only, o.skip)
	if err != nil {
		return checkPlan{}, err
	}
	p := checkPlan{tasks: gateTasks(runtime.GOOS, out), covers: map[string]coverage{}, reused: map[string]gatePass{}}
	p.code, p.codeErr = readCode(root)
	sel := selectGates(root, o)
	if sel.checkLock {
		// npm install can update the dependency stamp even when npm ci
		// would reject the lock. Check before touching node_modules.
		p.tasks["lint"] = slices.Insert(p.tasks["lint"], 0, command("web", "npm", "ci", "--dry-run").in("web"))
	}
	if o.all || o.only != "" {
		p.gates = gates
		for _, g := range gates {
			p.covers[g] = fullCoverage(runtime.GOOS, g)
		}
		why := "--all"
		if o.only != "" {
			why = "--only"
		}
		fmt.Fprintf(out, "gates: %s - %s: in full, earlier passes not used\n", strings.Join(gates, ", "), why)
		p.notes(out)
		return p, nil
	}

	r := &reuser{root: root, code: p.code, own: sel.own, behind: sel.behind, green: sync.OnceValue(func() bool {
		ok, _ := baseCI(root, "origin/main")
		return ok
	})}
	dir, dirErr := passesDir()
	r.dir = dir
	reuse := p.codeErr == nil && dirErr == nil
	var run, reused []string
	var at time.Time
	resumed := ""
	for _, g := range gates {
		if !slices.Contains(sel.gates, g) {
			continue
		}
		need := sel.cover(runtime.GOOS, g)
		p.covers[g] = need
		if reuse {
			if pass, ok := r.find(g, need); ok {
				p.reused[g] = pass
				reused = append(reused, g)
				if pass.At.After(at) {
					at = pass.At
				}
				continue
			}
		}
		p.gates = append(p.gates, g)
		name := g
		if g == "e2e" {
			doing := need
			if reuse {
				if res, ok := r.resume(need); ok {
					doing.Specs, doing.Projects, p.covers[g] = res.specs, res.cover.Projects, res.cover
					resumed = "; e2e runs only what failed (" + specList(res.failed) + ")"
					if len(res.fix) > 0 {
						resumed += " and what changed since (" + specList(res.fix) + ")"
					}
				}
			}
			p.tasks[g] = e2eTasks(runtime.GOOS, out, doing)
			if !slices.Contains(doing.Specs, everything) {
				name += " (" + specList(doing.Specs) + ")"
			}
		}
		run = append(run, name)
	}
	if len(p.covers) == 0 {
		return checkPlan{}, usageError{fmt.Sprintf("no gates left to run: the change needs only %s, and --skip %s", strings.Join(sel.gates, ", "), o.skip)}
	}
	areas := ""
	if sel.areas != nil {
		areas = " (" + strings.Join(sel.areas, ", ") + " tasks)"
		p.tasks = narrowTasks(p.tasks, sel.areas)
	}
	line := "gates: " + strings.Join(run, ", ") + areas + " - "
	if len(run) == 0 {
		line = "gates: none to run - "
	}
	if len(reused) > 0 {
		line += strings.Join(reused, ", ") + " already passed on this code (" + passTime(at, time.Now()) + "); "
	}
	fmt.Fprintln(out, line+sel.reason+resumed)
	p.notes(out)
	return p, nil
}

// notes says which browsers a run of every project leaves out here, and why
// nothing can be reused when the code can't be read.
func (p checkPlan) notes(out io.Writer) {
	if c := p.covers["e2e"]; slices.Equal(c.Projects, defaultProjects(runtime.GOOS)) {
		if n := projectsNote(runtime.GOOS, p.gates); n != "" {
			fmt.Fprintln(out, n)
		}
	}
	if p.codeErr != nil {
		fmt.Fprintf(out, "note: earlier passes can't be looked up: %v\n", p.codeErr)
	}
}

// specList names spec files briefly: all of a few, else their number.
func specList(files []string) string {
	if len(files) > 6 {
		return fmt.Sprintf("%d specs", len(files))
	}
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(f, ".spec.ts"))
	}
	return strings.Join(names, ", ")
}

func passTime(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	if at.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return at.Format("15:04")
	}
	return at.Format("2006-01-02 15:04")
}

// runPlan runs the plan's gates and records each result as it ends, so a
// later dev check or dev ship doesn't repeat what passed.
func runPlan(root string, p checkPlan, o checkOptions, out io.Writer) error {
	// Lint covers this, but its pass can be reused after a docs edit, and the
	// local production values aren't in its key.
	if !slices.Contains(p.gates, "lint") {
		if err := privateDetails(root, out); err != nil {
			return err
		}
	}
	if len(p.gates) == 0 {
		fmt.Fprintln(out, "check: ok (nothing to run; dev check --all runs every gate)")
		return nil
	}
	o.gates, o.logDir = p.gates, filepath.Join(root, "test-results", "dev")
	o = runOptions(o, o.command, o.noWait)
	if dir, err := passesDir(); err != nil {
		fmt.Fprintf(out, "note: the results are not recorded: %v\n", err)
	} else {
		rec := &recorder{root: root, dir: dir, covers: p.covers, plan: p.code, before: p.code, err: p.codeErr, out: out}
		o.after = rec.after
	}
	return runCheck(root, p.tasks, o, out)
}

// helpOK turns a -h request into success.
func helpOK(err error) error {
	if errors.Is(err, errHelp) {
		return nil
	}
	return err
}

func pickGates(only, skip string) ([]string, error) {
	split := func(s string) ([]string, error) {
		var names []string
		for _, n := range strings.Split(s, ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			}
			if !slices.Contains(gateNames, n) {
				return nil, usageError{fmt.Sprintf("unknown gate %q (gates: %s)", n, strings.Join(gateNames, ", "))}
			}
			names = append(names, n)
		}
		return names, nil
	}
	want, err := split(only)
	if err != nil {
		return nil, err
	}
	drop, err := split(skip)
	if err != nil {
		return nil, err
	}
	var gates []string
	for _, g := range gateNames {
		if (len(want) == 0 || slices.Contains(want, g)) && !slices.Contains(drop, g) {
			gates = append(gates, g)
		}
	}
	if len(gates) == 0 {
		return nil, usageError{"no gates left to run"}
	}
	return gates, nil
}

// maxShown is how many failures of one gate are printed; the rest are
// listed by `dev log`.
const maxShown = 10

// runCheck runs the gates in order and prints one line each: counts, never
// passing tests one by one. A failing gate lists its failures briefly (or
// the tail of the output when the runner has no report). Warnings, such as
// quarantined tests, don't fail a gate but are listed at the end. A gate stops
// at its first failing task; e2e is skipped when build failed. Every gate's
// full output goes to <logDir>/<gate>.log, its failures to
// <logDir>/<gate>.failures.json for `dev log`.
func runCheck(root string, tasks map[string][]task, o checkOptions, out io.Writer) error {
	if err := os.MkdirAll(o.logDir, 0o755); err != nil {
		return err
	}
	if o.lockDir != "" {
		done, err := registerRun(o.lockDir, gateRun{Path: root, Command: o.command, PID: os.Getpid(), Since: time.Now()})
		if err != nil {
			fmt.Fprintf(out, "note: this run is not listed for dev parallel: %v\n", err)
		} else {
			defer done()
		}
	}
	var failed, warnings []string
	quarantined := false
	var stopped error
	for _, gate := range o.gates {
		if gate == "e2e" && slices.Contains(failed, "build") {
			fmt.Fprintln(out, "SKIP e2e (build failed)")
			failed = append(failed, "e2e")
			continue
		}
		res := runGate(root, gate, tasks[gate], o, out)
		if err := os.WriteFile(filepath.Join(o.logDir, gate+".log"), res.log, 0o644); err != nil {
			return err
		}
		if err := saveFailures(o.logDir, gate, res.failures); err != nil {
			return err
		}
		if err := saveFlaky(o.logDir, gate, res.flaky); err != nil {
			return err
		}
		if o.after != nil {
			o.after(gate, res)
		}
		quarantined = quarantined || slices.ContainsFunc(res.flaky, func(f flakyTest) bool { return f.Quarantine != "" })
		for _, w := range res.warnings {
			warnings = append(warnings, gate+": "+w)
		}
		if errors.Is(res.err, errStopped) { // --no-wait met the e2e lock
			stopped = res.err
			continue
		}
		if res.err != nil {
			failed = append(failed, gate)
		}
		printGate(root, gate, res, o, out)
	}
	for _, w := range warnings {
		fmt.Fprintln(out, "WARN "+w)
	}
	if len(failed) > 0 {
		return fmt.Errorf("FAIL (%s)", strings.Join(failed, ", "))
	}
	if stopped != nil {
		return stopped
	}
	if len(warnings) > 0 {
		line := fmt.Sprintf("check: ok (gates: %s) with %d warning(s)", strings.Join(o.gates, ", "), len(warnings))
		if quarantined {
			line += ": add a Seen line to each quarantined test's issue"
		}
		fmt.Fprintln(out, line)
		return nil
	}
	fmt.Fprintf(out, "check: ok (gates: %s)\n", strings.Join(o.gates, ", "))
	return nil
}

// printGate prints a finished gate: an optional summary when it passed,
// or its counts, its failures and what to do about them.
func printGate(root, gate string, res gateResult, o checkOptions, out io.Writer) {
	counts := ""
	if len(res.counts) > 0 {
		counts = "  " + strings.Join(res.counts, "; ")
	}
	if res.err == nil {
		if o.verbose || o.showCounts {
			fmt.Fprintf(out, "PASS %s %s%s\n", gate, res.took, counts)
		}
		return
	}
	fmt.Fprintf(out, "FAIL %s %s%s  log: %s\n", gate, res.took, counts, filepath.ToSlash(relPath(filepath.Join(o.logDir, gate+".log"), root)))
	if o.verbose {
		return
	}
	if len(res.failures) == 0 {
		for _, line := range tail(res.lastOutput, o.tail) {
			fmt.Fprintln(out, "  | "+line)
		}
		return
	}
	writeFailures(out, gate+o.logFlag, res.failures)
	if res.hint != "" {
		fmt.Fprintln(out, res.hint)
	}
}

// maxDetailLines caps the first failure printed in full; `dev log <gate>
// --failure N` prints a failure whole.
const maxDetailLines = 60

// writeFailures prints a failing gate's failures: the list (as `dev log
// <gate>` prints it, capped at maxShown) and the first one in full (as
// `--failure 1` prints it, capped at maxDetailLines), so most fixes need no
// further call.
func writeFailures(out io.Writer, gate string, failures []failure) {
	for i, f := range failures {
		if i == maxShown {
			fmt.Fprintf(out, "  … %d more: dev log %s\n", len(failures)-maxShown, gate)
			break
		}
		fmt.Fprintf(out, "  %d. %s\n", i+1, f.Title)
	}
	detail := failures[0].Detail
	if detail == "" {
		detail = strings.Join(failures[0].Brief, "\n")
	}
	lines := strings.Split(strings.TrimRight(detail, "\n"), "\n")
	if len(lines) > maxDetailLines {
		lines = append(lines[:maxDetailLines], fmt.Sprintf("… %d more lines: dev log %s --failure 1", len(lines)-maxDetailLines, gate))
	}
	fmt.Fprintf(out, "--- 1. %s\n%s\n", failures[0].Title, strings.Join(lines, "\n"))
	if len(failures) > 1 {
		fmt.Fprintf(out, "others: dev log %s --failure N\n", gate)
	}
}

type gateResult struct {
	took       time.Duration
	err        error
	log        []byte
	lastOutput []byte // the output of the last task run, for a tail
	counts     []string
	failures   []failure
	warnings   []string
	flaky      []flakyTest
	hint       string // what to do about the failures
}

func runGate(root, gate string, tasks []task, o checkOptions, out io.Writer) gateResult {
	var res gateResult
	var buf bytes.Buffer
	start := time.Now()
	for _, t := range tasks {
		var own bytes.Buffer
		var w io.Writer = io.MultiWriter(&buf, &own)
		if o.verbose {
			w = io.MultiWriter(&buf, &own, out)
		}
		fmt.Fprintf(&buf, "$ %s\n", t.label)
		release := func() {}
		if t.lock && o.lockDir != "" {
			me := gateRun{Path: root, Command: o.command, PID: os.Getpid(), Since: time.Now()}
			if release, res.err = takeE2ELock(o.lockDir, me, o.noWait, lockPoll, out); res.err != nil {
				fmt.Fprintf(&buf, "FAILED: %s: %v\n", t.label, res.err)
				res.lastOutput = []byte(res.err.Error() + "\n")
				break
			}
		}
		res.err = func() error {
			defer release() // a panicking task doesn't keep the machine-wide lock
			return t.run(root, w)
		}()
		res.lastOutput = own.Bytes()
		if t.report != nil {
			if s, rerr := t.report(root, own.Bytes()); rerr == nil && s != nil {
				res.counts = append(res.counts, s.counts)
				res.warnings = append(res.warnings, s.warnings...)
				res.flaky = append(res.flaky, s.flaky...)
				res.err, res.hint = s.ruling.verdict(res.err), s.ruling.hint
				if res.err != nil {
					res.failures = append(res.failures, s.failures...)
				}
			} else if rerr != nil {
				fmt.Fprintf(&buf, "(no summary: %v)\n", rerr)
			}
		}
		if res.err != nil {
			fmt.Fprintf(&buf, "FAILED: %s: %v\n", t.label, res.err)
			if len(res.failures) == 0 {
				res.lastOutput = append(res.lastOutput, []byte(fmt.Sprintf("FAILED: %s: %v\n", t.label, res.err))...)
			}
			break
		}
	}
	res.took = time.Since(start).Round(100 * time.Millisecond)
	res.log = buf.Bytes()
	return res
}

// saveFailures writes a gate's failures for `dev log`; a passing gate
// clears the file.
func saveFailures(logDir, gate string, failures []failure) error {
	return saveJSON(filepath.Join(logDir, gate+".failures.json"), failures, len(failures) == 0)
}

// saveFlaky writes a gate's flaky tests and their evidence for `dev log`.
func saveFlaky(logDir, gate string, flaky []flakyTest) error {
	return saveJSON(filepath.Join(logDir, gate+".flaky.json"), flaky, len(flaky) == 0)
}

// saveJSON writes v to p, or removes p when empty.
func saveJSON(p string, v any, empty bool) error {
	if empty {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o644)
}
