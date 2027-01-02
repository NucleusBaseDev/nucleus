package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// --- dev e2e: a subset of the browser tests, same summary as check ---

func cmdE2E(args []string, out io.Writer) error {
	fs := newFlags("e2e", "e2e [--project P,Q] [--repeat N] [--retries N] [--failed] [--no-wait] [--at REF] [spec[:line] ...]", out)
	var projects projectNames
	fs.Func("project", "Playwright projects, comma-separated or repeated", projects.add)
	repeat := fs.Int("repeat", 0, "run each test N times")
	retries := fs.Int("retries", 0, "retries for a failing test (0: report every failure)")
	failed := fs.Bool("failed", false, "rerun only the tests that failed or were flaky last time")
	noWait := fs.Bool("no-wait", false, "exit 3 instead of waiting when another full e2e run holds the machine-wide lock")
	at := fs.String("at", "", "run the specs on another commit (main, origin/main, a sha, HEAD~1) in a temporary worktree")
	specs, err := parseMixed(fs, args)
	if err != nil {
		return helpOK(err)
	}
	if *at != "" {
		switch {
		case len(specs) == 0:
			return usageError{"--at needs spec[:line] arguments: whole-suite runs belong to dev check"}
		case *failed:
			return usageError{"--at and --failed don't go together: name the specs"}
		}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	for i, spec := range specs {
		specs[i] = checkoutSpec(root, spec)
	}
	pw := []string{"--retries=" + strconv.Itoa(*retries)}
	named := projectArgs(projects)
	// Naming the tests and the browsers runs them there, tagged or not; so
	// does --failed, whose tests may come from such a run.
	run := e2eRun{
		full:     len(specs) == 0 && !*failed,
		anyTest:  len(specs) > 0 && len(named) > 0 || *failed,
		specs:    specs,
		projects: projects,
	}
	if len(named) == 0 {
		named = projectArgs(defaultProjects(runtime.GOOS))
	}
	pw = append(pw, named...)
	if *repeat > 1 {
		pw = append(pw, "--repeat-each="+strconv.Itoa(*repeat))
	}
	if *failed {
		if info, err := os.Stat(rerunFile(root)); err != nil || info.Size() == 0 {
			return usageError{"--failed: the last e2e run here left no failed or flaky test"}
		}
		pw = append(pw, "--test-list="+rerunFile(root))
	}
	for _, spec := range specs {
		pw = append(pw, strings.TrimPrefix(filepath.ToSlash(spec), "web/"))
	}
	bin := "bin/" + exe("nucleus", runtime.GOOS)
	if *at != "" {
		return e2eAt(root, *at, run, pw, bin, out)
	}
	tasks := map[string][]task{"e2e": {
		{label: "npm ci (when web/package-lock.json changed)", run: webDeps},
		// Tests of a binary older than the code pass or fail for the wrong
		// reason (AIO-72).
		{label: "build " + bin + " (when the app changed)", run: func(root string, w io.Writer) error {
			return freshApp(root, bin, compileApp(bin), w, out)
		}},
		// A run of named specs or of the last failures is small: it doesn't
		// wait for the lock (AIO-16).
		e2eTask(run, pw...),
	}}
	return runCheck(root, tasks, runOptions(checkOptions{gates: []string{"e2e"}, showCounts: true, tail: 30, logDir: filepath.Join(root, "test-results", "dev")}, "dev e2e", *noWait), out)
}

// parseMixed parses flags that come before, between or after the
// positional arguments, which it returns.
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := parse(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// --- dev log: one failure's full detail from the last run ---

func cmdLog(args []string, out io.Writer) error {
	fs := newFlags("log", "log <gate|shots> [--failure N] [--at]", out)
	n := fs.Int("failure", 0, "print failure N in full (default: list them)")
	at := fs.Bool("at", false, "read the last dev e2e --at run's log instead of this checkout's")
	gates, err := parseMixed(fs, args)
	if err != nil {
		return helpOK(err)
	}
	if names := append(slices.Clone(gateNames), "shots"); len(gates) != 1 || !slices.Contains(names, gates[0]) {
		return usageError{"want one gate: " + strings.Join(names, ", ")}
	}
	if *at && gates[0] == "shots" {
		return usageError{"--at is for dev e2e --at runs"}
	}
	if *at {
		dir, err := lastAtLogDir()
		if err != nil {
			return err
		}
		return printFailures(dir, gates[0], *n, out)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return printFailures(filepath.Join(root, "test-results", "dev"), gates[0], *n, out)
}

// printFailures lists a gate's failures from the last run, then its flaky
// tests with where their evidence was kept; with n, it prints failure n in
// full.
func printFailures(logDir, gate string, n int, out io.Writer) error {
	var failures []failure
	found, err := readJSON(filepath.Join(logDir, gate+".failures.json"), &failures)
	if err != nil {
		return err
	}
	if n != 0 {
		if n < 1 || n > len(failures) {
			if len(failures) == 0 {
				return usageError{"no failures recorded for " + gate}
			}
			return usageError{fmt.Sprintf("--failure must be 1 to %d", len(failures))}
		}
		f := failures[n-1]
		fmt.Fprintf(out, "%d. %s\n%s\n", n, f.Title, strings.TrimRight(f.Detail, "\n"))
		return nil
	}
	if !found {
		fmt.Fprintf(out, "no failures recorded for %s (full output: %s)\n", gate, filepath.ToSlash(filepath.Join("test-results", "dev", gate+".log")))
	}
	for i, f := range failures {
		fmt.Fprintf(out, "%d. %s\n", i+1, f.Title)
	}
	var flaky []flakyTest
	if _, err := readJSON(filepath.Join(logDir, gate+".flaky.json"), &flaky); err != nil {
		return err
	}
	for _, f := range flaky {
		label := "flaky"
		if f.Quarantine != "" {
			label = f.Quarantine
		}
		fmt.Fprintf(out, "%s: %s\n", label, f.Title)
		if f.Evidence != "" {
			fmt.Fprintf(out, "  evidence: %s\n", f.Evidence)
		}
	}
	return nil
}

// readJSON reads p into v; a missing file is not an error.
func readJSON(p string, v any) (bool, error) {
	raw, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, v)
}

// --- dev shots: design-pass screenshots without a spec in the repo ---

var (
	//go:embed shots/shots.spec.ts
	shotsSpec string
	//go:embed shots/shots.config.ts
	shotsConfig string
)

var (
	shotScreens   = []string{"home", "today", "list", "board", "issue", "issue-side", "issue-fields", "status-menu", "check", "check-send-back", "check-accepted", "page", "page-side", "page-version", "outline", "copy-heading", "copy-by-hand", "choices", "choices-done", "ai-page", "activity", "activity-filter", "activity-panel", "users", "users-deactivate", "members", "password", "tokens", "accessibility", "appearance", "settings-menu", "account-menu", "add-sheet", "project-sheet", "filter-sheet", "rail", "switcher", "settings", "theme", "projects", "statuses", "statuses-org", "statuses-remove", "project-settings", "organizations", "trash", "workspace-trash", "audit", "retention", "backup", "search", "palette", "shortcuts"}
	shotThemes    = []string{"light", "dark"}
	shotViewports = []string{"desktop", "tablet", "phone"}
)

func cmdShots(args []string, out io.Writer) error {
	opts, err := shotOptions(args, out)
	if err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return takeShots(root, opts, out)
}

func shotOptions(args []string, out io.Writer) (map[string]any, error) {
	fs := newFlags("shots", "shots --screens <names|all> [--themes light,dark] [--viewports desktop,tablet,phone]", out)
	screens := fs.String("screens", "", "screens to capture, or all for the full matrix")
	themes := fs.String("themes", "light", "colour schemes")
	viewports := fs.String("viewports", "desktop", "viewport sizes")
	if err := parse(fs, args); err != nil {
		return nil, err
	}
	if strings.TrimSpace(*screens) == "" {
		return nil, usageError{"--screens is required (choose from " + strings.Join(shotScreens, ", ") + ", or all)"}
	}
	if *screens == "all" {
		*screens = strings.Join(shotScreens, ",")
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if !set["themes"] {
			*themes = strings.Join(shotThemes, ",")
		}
		if !set["viewports"] {
			*viewports = strings.Join(shotViewports, ",")
		}
	}
	pick := func(flag, val string, allowed []string) ([]string, error) {
		var got []string
		for _, v := range strings.Split(val, ",") {
			if v = strings.TrimSpace(v); v == "" {
				continue
			}
			if !slices.Contains(allowed, v) {
				return nil, usageError{fmt.Sprintf("--%s: unknown %q (choose from %s)", flag, v, strings.Join(allowed, ", "))}
			}
			got = append(got, v)
		}
		if len(got) == 0 {
			return nil, usageError{"--" + flag + " is empty"}
		}
		return got, nil
	}
	opts := map[string]any{}
	var err error
	if opts["screens"], err = pick("screens", *screens, shotScreens); err != nil {
		return nil, err
	}
	if opts["themes"], err = pick("themes", *themes, shotThemes); err != nil {
		return nil, err
	}
	if opts["viewports"], err = pick("viewports", *viewports, shotViewports); err != nil {
		return nil, err
	}
	return opts, nil
}

func takeShots(root string, opts map[string]any, out io.Writer) error {
	shotDir := filepath.Join(root, "test-results", "dev", "shots")
	if err := os.RemoveAll(shotDir); err != nil {
		return err
	}
	opts["out"] = filepath.ToSlash(shotDir)
	optJSON, _ := json.Marshal(opts)

	// The spec and config go where Node resolves web/node_modules and the
	// real config's relative paths; both paths are ignored by git.
	web := filepath.Join(root, "web")
	if err := os.MkdirAll(filepath.Join(web, ".dev"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(web, ".dev", "shots.spec.ts"), []byte(shotsSpec), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(web, ".dev-shots.config.ts"), []byte(shotsConfig), 0o644); err != nil {
		return err
	}
	bin := "bin/" + exe("nucleus", runtime.GOOS)
	runDir := ""
	s := step{dir: "web", name: "npx", args: []string{"playwright", "test", "-c", ".dev-shots.config.ts"}, env: []string{"NUCLEUS_SHOTS=" + string(optJSON)}}
	tasks := map[string][]task{"shots": {
		{label: "npm ci (when web/package-lock.json changed)", run: webDeps},
		{label: "build app", run: func(root string, w io.Writer) error {
			return buildApp(root, bin, compileApp(bin), w, out, true)
		}},
		{label: s.String(), run: func(root string, w io.Writer) error {
			port, err := e2ePort(os.Getenv, freePort)
			if err != nil {
				return err
			}
			// Its own Playwright folder, so a shots run never clears the
			// traces or the server data of an e2e run (AIO-22).
			if runDir, err = newRunDir(root, os.Getpid(), time.Now()); err != nil {
				return err
			}
			s.env = append(append(s.env, port...), "NUCLEUS_E2E_OUT="+runDir)
			return s.exec(root, w)
		}, report: func(root string, _ []byte) (*summary, error) {
			raw, err := os.ReadFile(filepath.Join(runDir, "e2e.json"))
			if err != nil {
				return nil, err
			}
			return parsePlaywright(raw, "web/.dev/", root)
		}},
	}}
	res := runGate(root, "shots", tasks["shots"], checkOptions{tail: 30}, out)
	return reportShots(filepath.Join(root, "test-results", "dev"), res, out)
}

// reportShots prints the screenshots taken, also when other screens failed,
// and keeps the log and the failures for dev log shots (AIO-73).
func reportShots(logDir string, res gateResult, out io.Writer) error {
	_ = os.WriteFile(filepath.Join(logDir, "shots.log"), res.log, 0o644)
	if err := saveFailures(logDir, "shots", res.failures); err != nil {
		return err
	}
	n := 0
	for _, line := range strings.Split(string(res.log), "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), "SHOT "); ok {
			fmt.Fprintln(out, filepath.FromSlash(p))
			n++
		}
	}
	if res.err != nil {
		if len(res.failures) > 0 {
			writeFailures(out, "shots", res.failures)
		} else {
			for _, line := range tail(res.lastOutput, 20) {
				fmt.Fprintln(out, "  | "+line)
			}
		}
		return fmt.Errorf("screenshots failed (dev log shots; log: test-results/dev/shots.log): %w", res.err)
	}
	fmt.Fprintf(out, "shots: %d screenshot(s); view only the ones you need\n", n)
	return nil
}
