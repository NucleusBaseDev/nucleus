package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// gateNames is the fixed order of the gates.
var gateNames = []string{"lint", "unit", "build", "e2e"}

// task is one action of a gate; it writes its output to w.
type task struct {
	label string
	run   func(root string, w io.Writer) error
}

// command is a task that runs a program in dir (relative to the root).
func command(dir, name string, args ...string) task {
	s := step{dir: dir, name: name, args: args}
	return task{label: s.String(), run: s.exec}
}

// gateTasks lists each gate's tasks. They mirror the Makefile targets, so
// `make` and `dev check` stay the same gates; Windows needs no make.
func gateTasks(goos string) map[string][]task {
	deps := task{label: "npm ci (when web/package-lock.json changed)", run: webDeps}
	bin := "bin/" + exe("nucleus", goos)
	return map[string][]task{
		"lint": {
			deps,
			command("", "go", "mod", "tidy", "-diff"),
			command("", "go", "vet", "./..."),
			{label: "gofmt -l cmd internal tools", run: gofmtClean},
			{label: "dev sync-skills --check", run: func(root string, w io.Writer) error { return syncSkills(root, true, w) }},
			command("web", "npx", "oxlint", "--deny-warnings"),
			command("web", "npx", "stylelint", "src/**/*.css"),
			command("web", "npm", "run", "typecheck"),
		},
		"unit": {
			deps,
			command("", "go", "test", "./..."),
			command("web", "npm", "test"),
		},
		"build": {
			deps,
			{label: "npm run build", run: webBuild},
			{label: "go build " + bin, run: func(root string, w io.Writer) error { return goBuild(root, bin, nil, w) }},
		},
		"e2e": {
			deps,
			{label: bin + " exists", run: func(root string, _ io.Writer) error {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(bin))); err != nil {
					return fmt.Errorf("%s missing: run the build gate first", bin)
				}
				return nil
			}},
			command("web", "npx", "playwright", "install", "chromium", "firefox", "webkit"),
			command("web", "npx", "playwright", "test"),
		},
	}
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

type checkOptions struct {
	gates   []string
	tail    int
	verbose bool
	logDir  string
}

func cmdCheck(args []string, out io.Writer) error {
	fs := newFlags("check", "check [--only lint,unit] [--skip e2e] [--tail N] [-v]", out)
	only := fs.String("only", "", "comma-separated gates to run (default: all)")
	skip := fs.String("skip", "", "comma-separated gates to leave out")
	tailN := fs.Int("tail", 30, "lines of a failing gate's output to print")
	verbose := fs.Bool("v", false, "stream every gate's full output")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	gates, err := pickGates(*only, *skip)
	if err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return runCheck(root, gateTasks(runtime.GOOS), checkOptions{
		gates: gates, tail: *tailN, verbose: *verbose,
		logDir: filepath.Join(root, "test-results", "dev"),
	}, out)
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

// runCheck runs the gates in order and prints one line each. A gate stops at
// its first failing task; e2e is skipped when build failed. Every gate's full
// output goes to <logDir>/<gate>.log.
func runCheck(root string, tasks map[string][]task, o checkOptions, out io.Writer) error {
	if err := os.MkdirAll(o.logDir, 0o755); err != nil {
		return err
	}
	var failed []string
	for _, gate := range o.gates {
		if gate == "e2e" && slices.Contains(failed, "build") {
			fmt.Fprintln(out, "SKIP e2e (build failed)")
			failed = append(failed, "e2e")
			continue
		}
		logPath := filepath.Join(o.logDir, gate+".log")
		var buf bytes.Buffer
		var w io.Writer = &buf
		if o.verbose {
			w = io.MultiWriter(&buf, out)
		}
		start := time.Now()
		var err error
		for _, t := range tasks[gate] {
			fmt.Fprintf(w, "$ %s\n", t.label)
			if err = t.run(root, w); err != nil {
				fmt.Fprintf(w, "FAILED: %s: %v\n", t.label, err)
				break
			}
		}
		took := time.Since(start).Round(100 * time.Millisecond)
		if werr := os.WriteFile(logPath, buf.Bytes(), 0o644); werr != nil {
			return werr
		}
		rel, _ := filepath.Rel(root, logPath)
		if err == nil {
			fmt.Fprintf(out, "PASS %s %s\n", gate, took)
			continue
		}
		failed = append(failed, gate)
		fmt.Fprintf(out, "FAIL %s %s  log: %s\n", gate, took, filepath.ToSlash(rel))
		if !o.verbose {
			for _, line := range tail(buf.Bytes(), o.tail) {
				fmt.Fprintln(out, "  | "+line)
			}
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("FAIL (%s)", strings.Join(failed, ", "))
	}
	fmt.Fprintln(out, "check: PASS")
	return nil
}
