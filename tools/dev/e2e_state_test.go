package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// dev e2e --failed reruns the last run's failed and flaky tests, and those
// that didn't get their turn. The list is the checkout's, outside the run's
// own folder, which the next run clears.
func TestE2ESelectionStateSurvivesRunIsolation(t *testing.T) {
	root := t.TempDir()
	run := filepath.Join(root, "test-results", "runs", "first")
	env := e2eRunEnv(run)
	for _, want := range []string{"NUCLEUS_E2E_OUT=" + run, "PLAYWRIGHT_JSON_OUTPUT_NAME=" + filepath.Join(run, "e2e.json")} {
		if !slices.Contains(env, want) {
			t.Errorf("missing %s in %v", want, env)
		}
	}

	report := `{"suites":[{"title":"a.spec.ts","specs":[
	 {"title":"late","file":"a.spec.ts","line":40,"tests":[{"projectName":"desktop","status":"skipped","expectedStatus":"passed","results":[]}]},
	 {"title":"skips","file":"a.spec.ts","line":50,"tests":[{"projectName":"desktop","status":"skipped","expectedStatus":"skipped","results":[]}]}
	],"suites":[{"title":"group","specs":[
	 {"title":"fails","file":"a.spec.ts","line":4,"tests":[{"projectName":"webkit","status":"unexpected","results":[{"status":"failed"}]}]},
	 {"title":"flakes","file":"a.spec.ts","line":9,"tests":[
	  {"projectName":"firefox","status":"flaky","results":[{"status":"failed"},{"status":"passed"}]},
	  {"projectName":"desktop","status":"expected","results":[{"status":"passed"}]}]}
	]}]}]}`
	s, err := parsePlaywright([]byte(report), "web/e2e/", root)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveRerun(root, s.rerun); err != nil {
		t.Fatal(err)
	}
	want := "[desktop] › a.spec.ts › late\n[webkit] › a.spec.ts › group › fails\n[firefox] › a.spec.ts › group › flakes\n"
	if raw, err := os.ReadFile(rerunFile(root)); err != nil || string(raw) != want {
		t.Errorf("list = %q, %v", raw, err)
	}
	if rerunFile(root) == rerunFile(t.TempDir()) {
		t.Error("another checkout shares the list")
	}
}
