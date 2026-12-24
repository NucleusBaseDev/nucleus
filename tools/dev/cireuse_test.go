package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	mainSHA = "1111111111111111111111111111111111111111"
	headSHA = "2222222222222222222222222222222222222222"
	treeSHA = "3333333333333333333333333333333333333333"
)

// ciAnswers is GitHub after pull request 21 was rebase-merged as mainSHA: by
// API path (a part of it), what gh api prints.
func ciAnswers() map[string]string {
	return map[string]string{
		"/pulls?": `[{"number":22,"merged_at":null,"merge_commit_sha":"` + mainSHA + `","head":{"sha":"x"},"base":{"ref":"main"}},
			{"number":21,"merged_at":"2026-12-23T12:36:26Z","merge_commit_sha":"` + mainSHA + `","head":{"sha":"` + headSHA + `","repo":{"full_name":"o/r"}},"base":{"ref":"main"}}]`,
		"/git/commits/" + headSHA: `{"tree":{"sha":"` + treeSHA + `"}}`,
		"/ci.yml/runs?":           `{"workflow_runs":[{"id":51,"path":".github/workflows/ci.yml","event":"pull_request","head_sha":"` + headSHA + `","status":"completed","conclusion":"success","head_repository":{"full_name":"o/r"}}]}`,
		"/runs/51/jobs?": `{"total_count":6,"jobs":[{"name":"changes","conclusion":"success"},{"name":"check","conclusion":"success"},{"name":"dev tool (ubuntu-latest)","conclusion":"success"},
			{"name":"e2e (chromium)","conclusion":"success"},{"name":"e2e (firefox)","conclusion":"success"},{"name":"e2e (webkit)","conclusion":"success"}]}`,
		"/runs/51/artifacts?": `{"artifacts":[{"name":"tested-tree-` + treeSHA + `"}]}`,
	}
}

// stubAPI answers gh api from answers; an empty answer is an API error.
func stubAPI(t *testing.T, answers map[string]string) {
	t.Helper()
	old := gh
	gh = func(_ string, args ...string) (string, error) {
		for part, body := range answers {
			if args[0] == "api" && strings.Contains(args[1], part) && body != "" {
				return body, nil
			}
		}
		return "", errors.New("HTTP 502")
	}
	t.Cleanup(func() { gh = old })
}

func TestReusableRun(t *testing.T) {
	skipE2E := `{"total_count":4,"jobs":[{"name":"changes","conclusion":"success"},{"name":"check","conclusion":"success"},{"name":"dev tool (ubuntu-latest)","conclusion":"success"},{"name":"e2e (${{ matrix.engine }})","conclusion":"skipped"}]}`
	docsRun := strings.Replace(strings.Replace(skipE2E, `"total_count":4`, `"total_count":7`, 1), `]}`,
		`,{"name":"race detector","conclusion":"skipped"},{"name":"govulncheck","conclusion":"skipped"},{"name":"windows server","conclusion":"skipped"}]}`, 1)
	edit := func(part, old, new string) func(map[string]string) {
		return func(a map[string]string) {
			if !strings.Contains(a[part], old) {
				t.Fatalf("%s has no %q", part, old)
			}
			a[part] = strings.Replace(a[part], old, new, 1)
		}
	}
	set := func(part, body string) func(map[string]string) {
		return func(a map[string]string) { a[part] = body }
	}
	for _, tc := range []struct {
		name  string
		edit  func(map[string]string)
		scope scope
		want  int64
		why   string
	}{
		{"same code, full green run", nil, scopeAll, 51, "tested this exact code"},
		{"e2e rightly skipped for docs", set("/runs/51/jobs?", skipE2E), scopeDocs, 51, "tested this exact code"},
		{"e2e skipped but the push needs it", set("/runs/51/jobs?", skipE2E), scopeAll, 0, "did not run or pass e2e"},
		{"every job docs don't need skipped", set("/runs/51/jobs?", docsRun), scopeDocs, 51, "tested this exact code"},
		{"race detector skipped but the dev tool needs it", set("/runs/51/jobs?", docsRun), scopeDevTool, 0, "did not run or pass race detector"},
		{"the Windows server rightly skipped for the dev tool", set("/runs/51/jobs?", strings.Replace(skipE2E, "e2e (${{ matrix.engine }})", "windows server", 1)), scopeDevTool, 51, "tested this exact code"},
		{"the Windows server skipped but the push needs it", edit("/runs/51/jobs?", `"e2e (webkit)","conclusion":"success"`, `"windows server","conclusion":"skipped"`), scopeAll, 0, "did not run or pass windows server"},
		{"an e2e engine missing", edit("/runs/51/jobs?", "e2e (webkit)", "other"), scopeAll, 0, "did not run e2e in webkit"},
		{"itself a reused run", edit("/runs/51/jobs?", `"check","conclusion":"success"`, `"check","conclusion":"skipped"`), scopeAll, 0, "did not run or pass check"},
		{"more jobs than were read", edit("/runs/51/jobs?", `"total_count":6`, `"total_count":120`), scopeAll, 0, "not every job"},
		{"a pull request that wasn't merged as this", edit("/pulls?", `"2026-12-23T12:36:26Z"`, "null"), scopeAll, 0, "no merged pull request"},
		{"a direct push", set("/pulls?", "[]"), scopeAll, 0, "no merged pull request"},
		{"merged into another branch", edit("/pulls?", `"o/r"}},"base":{"ref":"main"}`, `"o/r"}},"base":{"ref":"next"}`), scopeAll, 0, "no merged pull request"},
		{"a fork", edit("/pulls?", `"o/r"`, `"evil/r"`), scopeAll, 0, "came from a fork"},
		{"a deleted fork", edit("/pulls?", `,"repo":{"full_name":"o/r"}`, `,"repo":null`), scopeAll, 0, "came from a fork"},
		{"another tree", edit("/git/commits/"+headSHA, treeSHA, mainSHA), scopeAll, 0, "the code differs"},
		{"the run tested another merge", set("/runs/51/artifacts?", `{"artifacts":[]}`), scopeAll, 0, "did not test this exact code"},
		{"no run", set("/ci.yml/runs?", `{"workflow_runs":[]}`), scopeAll, 0, "has no CI run"},
		{"a failed run", edit("/ci.yml/runs?", `"conclusion":"success"`, `"conclusion":"failure"`), scopeAll, 0, "did not succeed"},
		{"an unfinished run", edit("/ci.yml/runs?", `"completed"`, `"in_progress"`), scopeAll, 0, "did not succeed"},
		{"a run of a fork's branch", edit("/ci.yml/runs?", `"o/r"`, `"evil/r"`), scopeAll, 0, "is not this repository's CI"},
		{"another workflow", edit("/ci.yml/runs?", "workflows/ci.yml", "workflows/x.yml"), scopeAll, 0, "is not this repository's CI"},
		{"a manual run", edit("/ci.yml/runs?", `"pull_request"`, `"workflow_dispatch"`), scopeAll, 0, "is not this repository's CI"},
		{"an unreadable answer", set("/runs/51/jobs?", "<html>"), scopeAll, 0, "could not be read"},
	} {
		answers := ciAnswers()
		if tc.edit != nil {
			tc.edit(answers)
		}
		stubAPI(t, answers)
		if id, why := reusableRun("", "o/r", mainSHA, treeSHA, tc.scope); id != tc.want || !strings.Contains(why, tc.why) {
			t.Errorf("%s: run %d, %q", tc.name, id, why)
		}
	}

	// An API error at any step means a full run.
	for part := range ciAnswers() {
		answers := ciAnswers()
		answers[part] = ""
		stubAPI(t, answers)
		if id, why := reusableRun("", "o/r", mainSHA, treeSHA, scopeAll); id != 0 || !strings.Contains(why, "HTTP 502") {
			t.Errorf("%s fails: run %d, %q", part, id, why)
		}
	}
	if id, _ := reusableRun("", "o/r?x=", mainSHA, treeSHA, scopeAll); id != 0 {
		t.Error("a bad repository name was used")
	}
}

func TestCmdChangesReuse(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "go.mod", "module x\n", "init")
	base := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "go.sum", "x\n", "work")
	t.Chdir(repo)
	answers := ciAnswers()
	for k, v := range answers {
		v = strings.ReplaceAll(v, mainSHA, git(t, repo, "rev-parse", "HEAD"))
		answers[k] = strings.ReplaceAll(v, treeSHA, git(t, repo, "rev-parse", "HEAD^{tree}"))
	}
	stubAPI(t, answers)
	run := func(event, ref, attempt string) string {
		ghOut := filepath.Join(t.TempDir(), "out")
		for k, v := range map[string]string{"GITHUB_OUTPUT": ghOut, "GITHUB_EVENT_NAME": event, "GITHUB_REF": ref, "GITHUB_RUN_ATTEMPT": attempt,
			"GITHUB_REPOSITORY": "o/r", "GITHUB_SHA": git(t, repo, "rev-parse", "HEAD")} {
			t.Setenv(k, v)
		}
		var out bytes.Buffer
		if err := cmdChanges([]string{"--base", base, "--reuse"}, &out); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(ghOut)
		return string(b)
	}
	if got := run("push", "refs/heads/main", "1"); got != "scope=all\nreuse=true\nmarker=reused-run-51\n" {
		t.Errorf("push to main: %q", got)
	}
	for _, tc := range [][3]string{
		{"workflow_dispatch", "refs/heads/main", "1"},
		{"pull_request", "refs/pull/21/merge", "1"},
		{"push", "refs/heads/other", "1"},
		{"push", "refs/heads/main", "2"},
	} {
		if got := run(tc[0], tc[1], tc[2]); !strings.Contains(got, "reuse=false\nmarker=tested-tree-") {
			t.Errorf("%v: %q", tc, got)
		}
	}
}

// A main run that reused a pull request's shows that run's results in the
// history, and dev ci says so.
func TestCIHistoryFollowsReusedRun(t *testing.T) {
	historyGH(t)
	files := gh
	reused := `{"databaseId":6001,"attempt":1,"status":"completed","conclusion":"success","jobs":[{"databaseId":1,"name":"changes","status":"completed","conclusion":"success"},{"databaseId":2,"name":"check","status":"completed","conclusion":"skipped"},{"databaseId":3,"name":"e2e (${{ matrix.engine }})","status":"completed","conclusion":"skipped"}]}`
	gh = func(root string, args ...string) (string, error) {
		switch {
		case args[0] == "run" && args[1] == "list":
			return `[{"databaseId":6001,"headSha":"f1b2c3d4e5","createdAt":"2026-12-24T10:00:00Z"}]`, nil
		case args[0] == "run" && args[1] == "view" && args[2] == "6001":
			return reused, nil
		case args[0] == "api" && strings.Contains(args[1], "/runs/6001/artifacts"):
			return `{"artifacts":[{"name":"playwright-json-x"},{"name":"reused-run-5001"}]}`, nil
		}
		return files(root, args...)
	}
	var out strings.Builder
	if err := ciHistory(t.TempDir(), parseTarget("web/e2e/comments.spec.ts:55"), "main", 1, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"6001=5001  f1b2c3d", "passed   failed\n", "A=B: run A reused run B", "summary: failed 1 of 1 runs, flaky 0\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}

	out.Reset()
	run, err := viewRun("", 6001)
	if err != nil || reportRun("", run, &out) != nil || !strings.Contains(out.String(), "run 6001: 1 of 1 jobs passed, 2 skipped\n  the pull request's run 5001 tested this exact code") {
		t.Errorf("dev ci: %v\n%s", err, out.String())
	}
}

// Main's newest green run may have skipped every job; the usual times come
// from an older or a pull request's run.
func TestUsualMinutesSkipsReusedRuns(t *testing.T) {
	old := gh
	t.Cleanup(func() { gh = old })
	gh = func(_ string, args ...string) (string, error) {
		switch {
		case args[1] == "list":
			return `[{"databaseId":1},{"databaseId":2},{"databaseId":3}]`, nil
		case args[2] == "1":
			return `{"databaseId":1,"jobs":[{"name":"check","conclusion":"skipped"}]}`, nil
		case args[2] == "2":
			return `{"databaseId":2,"jobs":[{"name":"check","conclusion":"success","startedAt":"2026-12-17T10:00:00Z","completedAt":"2026-12-17T10:07:00Z"}]}`, nil
		}
		t.Error("read a run after a full one")
		return "", errors.New("no")
	}
	if got := usualMinutes(""); len(got) != 1 || got["check"] != 7 {
		t.Errorf("usual = %v", got)
	}
}
