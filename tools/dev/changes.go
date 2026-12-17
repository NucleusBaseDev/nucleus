package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// A change only needs the gates it can affect (ADR-013): docs need the sync
// check, the dev tool needs Go lint and Go tests, anything else needs every
// gate. The same rule picks the local gates (dev check, dev ship) and the CI
// e2e jobs (dev changes).
type scope int

const (
	scopeDocs scope = iota
	scopeDevTool
	scopeAll
)

var scopeNames = map[scope]string{scopeDocs: "docs", scopeDevTool: "devtool", scopeAll: "all"}

// gateRunnerFiles are the dev tool files that run, read or choose the gates
// themselves: a change to them is only proven by every gate.
var gateRunnerFiles = []string{"check.go", "run.go", "report.go", "evidence.go", "changes.go", "webcache.go"}

// pathScope says what one changed path (slash-separated, from the repo
// root) needs.
func pathScope(p string) scope {
	switch {
	case strings.HasPrefix(p, "tools/dev/"):
		if slices.Contains(gateRunnerFiles, strings.TrimPrefix(p, "tools/dev/")) {
			return scopeAll
		}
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
	return scopeDevTool, "only tools/dev (and docs) changed"
}

// gateSelection is what dev check runs: the gates, and within them the
// task areas (nil runs every task).
type gateSelection struct {
	gates  []string
	areas  []string
	reason string
}

func (s gateSelection) String() string {
	areas := ""
	if s.areas != nil {
		areas = " (" + strings.Join(s.areas, ", ") + " tasks)"
	}
	return "gates: " + strings.Join(s.gates, ", ") + areas + " - " + s.reason
}

// selectGates picks the gates for the change between origin/main and the
// working tree. The narrow choice needs a base whose CI succeeded; without
// one, every gate runs.
func selectGates(root string) gateSelection {
	all := func(why string) gateSelection { return gateSelection{gates: gateNames, reason: why} }
	paths, err := changedPaths(root, "origin/main", true)
	if err != nil {
		return all("change not known: " + err.Error())
	}
	sc, why := changeScope(paths)
	if sc == scopeAll {
		return all(why)
	}
	green, base := baseCI(root, "origin/main")
	if !green {
		return all(why + ", but " + base)
	}
	why += "; " + base
	if sc == scopeDocs {
		return gateSelection{gates: []string{"lint"}, areas: []string{"docs"}, reason: why}
	}
	return gateSelection{gates: []string{"lint", "unit"}, areas: []string{"go", "docs"}, reason: why}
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
// base wasn't green or its change needed them.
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

// cmdChanges prints the scope of the commits since base, for CI: with
// GITHUB_OUTPUT set it also writes scope=<docs|devtool|all> there.
func cmdChanges(args []string, out io.Writer) error {
	fs := newFlags("changes", "changes [--base REF]", out)
	base := fs.String("base", "", "commit to compare HEAD with; empty or all zeros means every gate")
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
	if f := os.Getenv("GITHUB_OUTPUT"); f != "" {
		w, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer w.Close()
		_, err = fmt.Fprintf(w, "scope=%s\n", scopeNames[sc])
		return err
	}
	return nil
}
