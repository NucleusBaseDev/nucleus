package main

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestE2ESelectionStateSurvivesRunIsolation(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "test-results", "runs", "first")
	second := filepath.Join(root, "test-results", "runs", "second")
	other := t.TempDir()

	lastRun := "PLAYWRIGHT_LAST_RUN_OUTPUT_FILE=" + filepath.Join(root, "test-results", "dev", "e2e-last-run.json")
	for _, run := range []string{first, second} {
		env := e2eRunEnv(root, run)
		for _, want := range []string{
			lastRun,
			"NUCLEUS_E2E_OUT=" + run,
			"PLAYWRIGHT_JSON_OUTPUT_NAME=" + filepath.Join(run, "e2e.json"),
		} {
			if !slices.Contains(env, want) {
				t.Errorf("run %s: missing %s in %v", run, want, env)
			}
		}
	}
	if slices.Contains(e2eRunEnv(other, filepath.Join(other, "test-results", "runs", "first")), lastRun) {
		t.Fatal("another checkout shares the last-failed selection")
	}
}
