package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the command with a successful runner that omitted a spec. Capture
// its arguments too, since a report can't show what we asked it to run.
func TestE2ENamedSpecs(t *testing.T) {
	root := gitRepo(t)
	t.Chdir(root)
	writeFile(t, ".gitignore", "test-results/\nbin/\n")
	writeFile(t, "web/package-lock.json", "{}")
	writeFile(t, "web/node_modules/.package-lock.json", "{}")
	bin := "bin/" + exe("nucleus", runtime.GOOS)
	writeFile(t, bin, "")
	if err := os.Chmod(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$@\" > ../bin/args\ncat report.json > \"$PLAYWRIGHT_JSON_OUTPUT_NAME\"\n"
	runner := "bin/npx"
	if runtime.GOOS == "windows" {
		runner += ".cmd"
		script = `@echo %* > ..\bin\args
@type report.json > "%PLAYWRIGHT_JSON_OUTPUT_NAME%"
`
	}
	if err := os.WriteFile(runner, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	writeFile(t, "web/e2e/a.spec.ts", "")
	writeFile(t, "web/report.json", selectionReport)
	hash, err := appHash(root)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	stampApp(root, bin, hash, &out)
	args := []string{filepath.Join(root, "web", "e2e", "a.spec.ts") + ":7", "--project", "desktop", "web/e2e/b.spec.ts", "--project", "phone-touch,phone-touch"}
	err = cmdE2E(args, &out)
	if err == nil || !strings.Contains(out.String(), "[phone-touch] web/e2e/b.spec.ts") {
		t.Errorf("missing spec: %v\n%s", err, out.String())
	}
	got, err := os.ReadFile("bin/args")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--project=desktop", "--project=phone-touch", "e2e/a.spec.ts:7", "e2e/b.spec.ts"} {
		if strings.Count(string(got), arg) != 1 {
			t.Errorf("want %s once in %s", arg, got)
		}
	}
	out.Reset()
	if err := cmdE2E(args[:4], &out); err != nil || !strings.Contains(out.String(), "desktop: 2 specs") {
		t.Errorf("named run: %v\n%s", err, out.String())
	}
}

const selectionReport = `{"suites":[{"title":"a.spec.ts","suites":[{"title":"group","line":4,"specs":[
 {"file":"a.spec.ts","line":7,"tests":[
  {"projectName":"desktop","status":"expected","results":[{"status":"passed"}]},
  {"projectName":"phone-touch","status":"expected","results":[{"status":"passed"}]}]}
]}]},{"title":"b.spec.ts","specs":[
 {"file":"b.spec.ts","line":5,"tests":[
  {"projectName":"desktop","status":"expected","results":[{"status":"passed"}]},
  {"projectName":"phone-touch","status":"skipped","results":[{"status":"skipped"}]}]}
]}],"stats":{"expected":3,"skipped":1}}`

func TestE2ESelectionCoverage(t *testing.T) {
	t.Parallel()
	both := []string{"desktop", "phone-touch"}
	for _, tc := range []struct {
		name            string
		specs, projects []string
		missing         []string
	}{
		{"group and test lines", []string{"web/e2e/a.spec.ts:4", "a.spec.ts:7"}, both, nil},
		{"default project tags", []string{"a.spec.ts", "e2e/b.spec.ts"}, nil, nil},
		{"omitted and skipped", []string{"b.spec.ts", "c.spec.ts"}, both,
			[]string{"[phone-touch] b.spec.ts", "[desktop] c.spec.ts", "[phone-touch] c.spec.ts"}},
		{"different line ran", []string{"a.spec.ts:7", "a.spec.ts:8"}, nil, []string{"a.spec.ts:8"}},
		{"absent project", []string{"a.spec.ts"}, []string{"firefox"}, []string{"[firefox] a.spec.ts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := parsePlaywright([]byte(selectionReport), "web/e2e/", "")
			if err != nil {
				t.Fatal(err)
			}
			s.checkSelection(e2eRun{specs: tc.specs, projects: tc.projects})
			if !strings.Contains(s.counts, "desktop: 2 specs") || !strings.Contains(s.counts, "phone-touch: 1 spec") {
				t.Errorf("counts = %s", s.counts)
			}
			if (s.ruling.verdict(nil) != nil) != (len(tc.missing) > 0) || len(s.failures) != len(tc.missing) {
				t.Fatalf("ruling = %+v, failures = %+v", s.ruling, s.failures)
			}
			for i, label := range tc.missing {
				if s.failures[i].Title != label+": no test ran" {
					t.Errorf("failure = %q, want %q", s.failures[i].Title, label)
				}
			}
		})
	}
}
