package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPathScope(t *testing.T) {
	for p, want := range map[string]scope{
		"README.md":                           scopeDocs,
		"AGENTS.md":                           scopeDocs,
		"_bmad-output/plan.md":                scopeDocs,
		".agents/skills/nucleus-fix/SKILL.md": scopeDocs,
		".agents/agents/nucleus-scout.md":     scopeDocs,
		".claude/agents/nucleus-scout.md":     scopeDocs,
		".codex/agents/nucleus-scout.toml":    scopeDocs,
		"tools/dev/ci.go":                     scopeDevTool,
		".golangci.yml":                       scopeDevTool,
		".golangci-full.txt":                  scopeDevTool,
		".coverage.json":                      scopeDevTool,
		".flaky-quarantine.txt":               scopeDevTool,
		"tools/dev/agents_test.go":            scopeDevTool,
		"tools/dev/testdata/x.json":           scopeDevTool,
		"tools/dev/check.go":                  scopeAll, // runs the gates
		"tools/dev/changes.go":                scopeAll, // chooses them
		"tools/dev/narrow.go":                 scopeAll,
		"tools/dev/passes.go":                 scopeAll,
		"tools/dev/cireuse.go":                scopeAll,
		"tools/dev/quarantine.go":             scopeAll,
		"internal/issues/README.md":           scopeAll,
		"testdata/corpus/heading.md":          scopeAll, // Go tests read it
		"web/src/a.md":                        scopeAll,
		"_bmad-output/mockups/logo.html":      scopeAll, // e2e reads it
		"internal/issues/today.go":            scopeAll,
		"go.mod":                              scopeAll,
		"Makefile":                            scopeAll,
		".github/workflows/ci.yml":            scopeAll,
		"scripts/dev.sh":                      scopeAll,
	} {
		if got := pathScope(p); got != want {
			t.Errorf("pathScope(%s) = %s, want %s", p, scopeNames[got], scopeNames[want])
		}
	}
}

func TestChangeScope(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		want  scope
		why   string
	}{
		{nil, scopeAll, "no change against origin/main"},
		{[]string{"README.md", ".agents/skills/x/SKILL.md"}, scopeDocs, "only docs changed"},
		{[]string{"README.md", "tools/dev/ci.go"}, scopeDevTool, "only tools/dev, Go lint, coverage and quarantine settings (and docs) changed"},
		{[]string{"tools/dev/ci.go", "web/src/App.tsx", "go.mod"}, scopeAll, "web/src/App.tsx changed"},
	} {
		if got, why := changeScope(tc.paths); got != tc.want || why != tc.why {
			t.Errorf("changeScope(%v) = %s, %q", tc.paths, scopeNames[got], why)
		}
	}
}

func TestNarrowTasks(t *testing.T) {
	tasks := gateTasks("linux", io.Discard)
	labels := func(m map[string][]task) map[string][]string {
		got := map[string][]string{}
		for g, list := range m {
			for _, t := range list {
				got[g] = append(got[g], t.label)
			}
		}
		return got
	}
	docs := labels(narrowTasks(tasks, []string{"docs"}))
	if len(docs) != 1 || !slices.Equal(docs["lint"], []string{"dev sync-skills --check", "dev private-details"}) {
		t.Errorf("docs tasks = %v", docs)
	}
	dev := labels(narrowTasks(tasks, []string{"go", "docs"}))
	if len(dev["lint"]) != 8 || !slices.Equal(dev["unit"], []string{"go test -json ./..."}) {
		t.Errorf("dev tool tasks = %v", dev)
	}
	for _, list := range dev {
		for _, l := range list {
			if strings.Contains(l, "npx") || strings.Contains(l, "npm") {
				t.Errorf("dev tool runs a web task: %s", l)
			}
		}
	}
	web := labels(narrowTasks(tasks, []string{"web"}))
	if !slices.Contains(web["lint"], "node scripts/check-stories.ts") {
		t.Errorf("lint doesn't look for components without a story: %v", web["lint"])
	}
	if !slices.Equal(labels(narrowTasks(tasks, nil))["e2e"], labels(tasks)["e2e"]) {
		t.Error("nil areas dropped tasks")
	}
	// Every lint and unit task has an area, so none is lost by accident.
	for _, g := range []string{"lint", "unit"} {
		for _, t2 := range tasks[g] {
			if t2.area == "" {
				t.Errorf("%s task %q has no area", g, t2.label)
			}
		}
	}
}

// stubCI answers dev's CI lookups with one run of the given state.
func stubCI(t *testing.T, status, conclusion string) {
	t.Helper()
	old := gh
	gh = func(_ string, args ...string) (string, error) {
		if args[1] == "list" {
			if status == "" {
				return `[]`, nil
			}
			return `[{"databaseId":5}]`, nil
		}
		return `{"databaseId":5,"status":"` + status + `","conclusion":"` + conclusion + `","jobs":[]}`, nil
	}
	t.Cleanup(func() { gh = old })
}

func TestSelectGates(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "go.mod", "module x\n", "init")
	git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	commit(t, repo, "tools/dev/ci.go", "package main\n", "dev tool")
	writeFile(t, filepath.Join(repo, "README.md"), "uncommitted\n")

	stubCI(t, "completed", "success")
	sel := selectGates(repo)
	if !slices.Equal(sel.gates, []string{"lint", "unit"}) || !slices.Equal(sel.areas, []string{"go", "docs"}) ||
		!strings.HasPrefix(sel.reason, "only tools/dev, Go lint, coverage and quarantine settings (and docs) changed; origin/main ") ||
		!strings.HasSuffix(sel.reason, " CI success") {
		t.Errorf("dev tool change: %+v", sel)
	}

	for _, tc := range []struct{ status, conclusion, why string }{
		{"completed", "failure", "CI failure"},
		{"in_progress", "", "CI in_progress"},
		{"", "", "CI not known"},
	} {
		stubCI(t, tc.status, tc.conclusion)
		if sel := selectGates(repo); !slices.Equal(sel.gates, gateNames) || sel.areas != nil || !strings.HasSuffix(sel.reason, tc.why) {
			t.Errorf("base %s: %+v", tc.why, sel)
		}
	}

	stubCI(t, "completed", "success")
	// Code renamed into a docs path still counts as code.
	commit(t, repo, "web/src/old.ts", "export {}\n", "code")
	git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	git(t, repo, "mv", "web/src/old.ts", "notes.md")
	git(t, repo, "commit", "-q", "-m", "move to docs")
	if sel := selectGates(repo); !slices.Equal(sel.gates, gateNames) || sel.reason != "web/src/old.ts changed" {
		t.Errorf("rename to docs: %+v", sel)
	}
	git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")

	writeFile(t, filepath.Join(repo, "web/src/new.ts"), "untracked\n")
	if sel := selectGates(repo); !slices.Equal(sel.gates, gateNames) || sel.reason != "web/src/new.ts changed" {
		t.Errorf("untracked web file: %+v", sel)
	}
}

func TestPlanCheck(t *testing.T) {
	repo := checkRepo(t)
	commit(t, repo, "AGENTS.md", "rules\n", "docs")

	var out bytes.Buffer
	p, err := planCheck(repo, planOptions{}, &out)
	if err != nil || !slices.Equal(p.gates, []string{"lint"}) || len(p.tasks["lint"]) != 2 ||
		!strings.HasPrefix(out.String(), "gates: lint (docs tasks) - only docs changed;") {
		t.Errorf("docs: %v, %d tasks, %v, %q", p.gates, len(p.tasks["lint"]), err, out.String())
	}
	out.Reset()
	if p, err := planCheck(repo, planOptions{all: true, skip: "e2e"}, &out); err != nil ||
		!slices.Equal(p.gates, []string{"lint", "unit", "build"}) || len(p.tasks["lint"]) < 6 ||
		out.String() != "gates: lint, unit, build - --all: in full, earlier passes not used\n" {
		t.Errorf("--all --skip e2e: %v, %v, %q", p.gates, err, out.String())
	}
	if _, err := planCheck(repo, planOptions{skip: "lint"}, &out); err == nil {
		t.Error("docs change with lint skipped: want no gates left")
	}
}

func TestCmdChanges(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "go.mod", "module x\n", "init")
	base := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "tools/dev/ci.go", "package main\n", "dev tool")
	t.Chdir(repo)
	ghOut := filepath.Join(t.TempDir(), "github_output")
	t.Setenv("GITHUB_OUTPUT", ghOut)

	for _, tc := range []struct{ base, want string }{
		{base, "scope: devtool - only tools/dev, Go lint, coverage and quarantine settings (and docs) changed\n"},
		{"", "scope: all - no base to compare with\n"},
		{"0000000000000000000000000000000000000000", "scope: all - no base to compare with\n"},
	} {
		var out bytes.Buffer
		if err := cmdChanges([]string{"--base", tc.base}, &out); err != nil || out.String() != tc.want {
			t.Errorf("base %q: %q, %v", tc.base, out.String(), err)
		}
	}
	var out bytes.Buffer
	if err := cmdChanges([]string{"--base", "deadbeef"}, &out); err != nil || !strings.HasPrefix(out.String(), "scope: all - change not known") {
		t.Errorf("unknown base: %q, %v", out.String(), err)
	}
	marker := "marker=tested-tree-" + git(t, repo, "rev-parse", "HEAD^{tree}") + "\n"
	line := func(scope string) string { return "scope=" + scope + "\nreuse=false\n" + marker }
	if b, _ := os.ReadFile(ghOut); string(b) != line("devtool")+line("all")+line("all")+line("all") {
		t.Errorf("GITHUB_OUTPUT = %q", b)
	}
}
