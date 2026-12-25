package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A change only needs the gates it can affect (ADR-013): docs need the sync
// check, the dev tool needs Go lint and Go tests, anything else needs every
// gate. The same rule picks the local gates (dev check, dev ship) and the CI
// e2e jobs (dev changes). Locally, a change inside one area of the app runs
// every gate but only that area's browser specs (narrow.go).
type scope int

const (
	scopeDocs scope = iota
	scopeDevTool
	scopeAll
)

var scopeNames = map[scope]string{scopeDocs: "docs", scopeDevTool: "devtool", scopeAll: "all"}

// gateRunnerFiles are the dev tool files that run, read or choose the gates
// themselves: a change to them is only proven by every gate.
var gateRunnerFiles = []string{"check.go", "run.go", "report.go", "evidence.go", "changes.go", "webcache.go", "narrow.go", "passes.go", "cireuse.go", "quarantine.go"}

// pathScope says what one changed path (slash-separated, from the repo
// root) needs.
func pathScope(p string) scope {
	switch {
	case strings.HasPrefix(p, "tools/dev/"):
		if slices.Contains(gateRunnerFiles, strings.TrimPrefix(p, "tools/dev/")) {
			return scopeAll
		}
		return scopeDevTool
	case p == ".golangci.yml", p == lintFullFile, // read only by Go lint
		p == coverageFile,   // read only by dev coverage and its tests
		p == quarantineFile: // read by lint, and by e2e only to judge flaky tests
		return scopeDevTool
	case strings.HasPrefix(p, ".agents/"), strings.HasPrefix(p, ".claude/"), strings.HasPrefix(p, ".codex/"):
		return scopeDocs
	case strings.HasSuffix(p, ".md"):
		// Code and test data can read Markdown (the Go tests read
		// testdata/corpus/*.md).
		for _, code := range []string{"internal/", "cmd/", "web/", "testdata/"} {
			if strings.HasPrefix(p, code) {
				return scopeAll
			}
		}
		return scopeDocs
	}
	return scopeAll
}

// changeScope is the widest scope of the paths, with the reason in words.
// No paths needs every gate: there is nothing to narrow to.
func changeScope(paths []string) (scope, string) {
	if len(paths) == 0 {
		return scopeAll, "no change against origin/main"
	}
	widest := scopeDocs
	for _, p := range paths {
		if s := pathScope(p); s == scopeAll {
			return scopeAll, p + " changed"
		} else if s > widest {
			widest = s
		}
	}
	if widest == scopeDocs {
		return scopeDocs, "only docs changed"
	}
	return scopeDevTool, "only tools/dev, Go lint, coverage and quarantine settings (and docs) changed"
}

// gateSelection is what the change needs: the gates, and within them the task
// areas (nil: every task) and the browser specs (nil: every spec, in every
// project this platform runs).
type gateSelection struct {
	gates     []string
	areas     []string
	specs     []string
	reason    string
	own       []string // the changed paths
	behind    bool     // the branch lacks commits of origin/main
	checkLock bool     // validate the npm manifests even when node_modules is fresh
}

// cover is what of gate the change needs.
func (s gateSelection) cover(goos, gate string) coverage {
	c := fullCoverage(goos, gate)
	if s.areas != nil {
		c.Areas = s.areas
	}
	if gate == "e2e" && s.specs != nil {
		c.Specs, c.Projects = s.specs, narrowProjects
	}
	return c
}

// selectGates picks the gates for the change between origin/main and the
// working tree. The narrow choice needs a branch that contains origin/main
// and a base whose CI succeeded; without both, every gate runs in full.
func selectGates(root string, o planOptions) gateSelection {
	sel := gateSelection{gates: gateNames, behind: o.unfetched}
	all := func(why string) gateSelection { sel.reason = why; return sel }
	paths, err := changedPaths(root, "origin/main", true)
	if err != nil {
		sel.checkLock = true // no reliable comparison, so run all of lint
		return all("change not known: " + err.Error())
	}
	sel.checkLock = slices.Contains(paths, "web/package-lock.json") || slices.Contains(paths, "web/package.json")
	if o.all || o.only != "" {
		return sel // forced gates still need the manifest comparison
	}
	if o.unfetched {
		return all("origin/main could not be fetched, so the branch may be behind it")
	}
	sel.own = paths
	behind, err := output(root, "git", "rev-list", "--count", "HEAD..origin/main")
	if err != nil {
		sel.behind = true
		return all("change not known: " + err.Error())
	}
	if behind != "0" {
		sel.behind = true
		return all("the branch is " + behind + " commit(s) behind origin/main (dev update rebases it)")
	}
	sc, why := changeScope(paths)
	var specs []string
	if sc == scopeAll {
		var areas []string
		var whole string
		specs, areas, whole = changeSpecs(root, paths)
		if whole != "" {
			return all(whole + " changed")
		}
		if len(specs) == 0 {
			return all(why)
		}
		why = "only " + strings.Join(areas, ", ") + " changed"
	}
	green, base := baseCI(root, "origin/main")
	if !green {
		return all(why + ", but " + base)
	}
	sel.reason = why + "; " + base
	switch sc {
	case scopeDocs:
		sel.gates, sel.areas = []string{"lint"}, []string{"docs"}
	case scopeDevTool:
		sel.gates, sel.areas = []string{"lint", "unit"}, []string{"go", "docs"}
	default:
		sel.specs = specs
	}
	return sel
}

// changedPaths lists the paths changed since the merge base with base,
// and, with worktree, the uncommitted and untracked ones too. Renames are
// listed as both paths, so code moved into a docs path still counts.
func changedPaths(root, base string, worktree bool) ([]string, error) {
	lists := [][]string{{"diff", "--name-only", "--no-renames", base + "...HEAD"}}
	if worktree {
		lists = append(lists, []string{"diff", "--name-only", "--no-renames", "HEAD"}, []string{"ls-files", "--others", "--exclude-standard"})
	}
	var paths []string
	for _, args := range lists {
		out, err := output(root, "git", args...)
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(out, "\n") {
			if p = strings.TrimSpace(p); p != "" && !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	return paths, nil
}

// baseCI reports whether CI succeeded on ref's commit, and says so in words.
// A run that skipped e2e (a docs or dev tool commit) counts as success: that
// commit was only shipped after every gate passed locally, because its own
// base wasn't green or its change needed them. So does a run that reused its
// pull request's (cireuse.go).
func baseCI(root, ref string) (bool, string) {
	sha, err := output(root, "git", "rev-parse", ref)
	if err != nil {
		return false, ref + " not found"
	}
	short := ref + " " + sha[:min(7, len(sha))]
	run, err := findRun(root, sha, false, time.Now(), time.Second)
	if err != nil {
		return false, short + " CI not known"
	}
	if run.Status != "completed" {
		return false, short + " CI " + run.Status
	}
	return run.Conclusion == "success", short + " CI " + run.Conclusion
}

// narrowTasks keeps the tasks of the selected areas; nil areas keep all.
func narrowTasks(tasks map[string][]task, areas []string) map[string][]task {
	if areas == nil {
		return tasks
	}
	kept := map[string][]task{}
	for gate, list := range tasks {
		for _, t := range list {
			if slices.Contains(areas, t.area) {
				kept[gate] = append(kept[gate], t)
			}
		}
	}
	return kept
}

// cmdChanges prints the scope of the commits since base, for CI, and with
// --reuse whether the pull request's run already tested this code
// (cireuse.go). With GITHUB_OUTPUT set it also writes there
// scope=<docs|devtool|all>, reuse=<true|false> and marker=<artifact name>.
func cmdChanges(args []string, out io.Writer) error {
	fs := newFlags("changes", "changes [--base REF] [--reuse]", out)
	base := fs.String("base", "", "commit to compare HEAD with; empty or all zeros means every gate")
	reuse := fs.Bool("reuse", false, "in CI on main: reuse the pull request's run when it tested this exact code")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	sc, why := scopeAll, "no base to compare with"
	if strings.Trim(*base, "0") != "" {
		if paths, err := changedPaths(root, *base, false); err != nil {
			why = "change not known: " + err.Error()
		} else {
			sc, why = changeScope(paths)
		}
	}
	fmt.Fprintf(out, "scope: %s - %s\n", scopeNames[sc], why)
	marker, reused := "", false
	if tree, err := output(root, "git", "rev-parse", "HEAD^{tree}"); err == nil {
		marker = testedMarker + tree
		if *reuse {
			run, why := ciReuse(root, tree, sc)
			if reused = run != 0; reused {
				marker = reusedMarker + strconv.FormatInt(run, 10)
			}
			fmt.Fprintf(out, "reuse: %t - %s\n", reused, why)
		}
	}
	if f := os.Getenv("GITHUB_OUTPUT"); f != "" {
		w, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer w.Close()
		_, err = fmt.Fprintf(w, "scope=%s\nreuse=%t\nmarker=%s\n", scopeNames[sc], reused, marker)
		return err
	}
	return nil
}
