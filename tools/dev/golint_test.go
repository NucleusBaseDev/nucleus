package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goFuncSrc is a function with n lines, the first of which branch.
func goFuncSrc(name string, n, branches int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s {\n", name)
	for i := range n {
		if i < branches {
			b.WriteString("\tif x { y() }\n")
		} else {
			b.WriteString("\ty()\n")
		}
	}
	return b.String() + "}\n"
}

func finding(linter, file string, line int) lintIssue {
	i := lintIssue{FromLinter: linter, Text: "problem"}
	i.Pos.Filename, i.Pos.Line, i.Pos.Column = file, line, 1
	return i
}

// lintRepo is a repository whose origin/main has the given files.
func lintRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	repo := gitRepo(t)
	for p, body := range files {
		writeFile(t, filepath.Join(repo, p), body)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	return repo
}

// kept is what the filter leaves of issues, as file:line.
func kept(t *testing.T, repo string, issues ...lintIssue) []string {
	t.Helper()
	f, err := newLintFilter(repo, "")
	if err != nil {
		t.Fatal(err)
	}
	found, err := f.apply(issues)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range found {
		got = append(got, fmt.Sprintf("%s:%d", i.Pos.Filename, i.Pos.Line))
	}
	return got
}

func TestLintChangedLines(t *testing.T) {
	repo := lintRepo(t, map[string]string{
		"a/a.go": "package a\n\nvar one = 1\n\nvar two = 2\n",
		"b/b.go": "package b\n\nvar old = 1\n",
	})
	writeFile(t, filepath.Join(repo, "a/a.go"), "package a\n\nvar one = 1\n\nvar two = 3\n")
	writeFile(t, filepath.Join(repo, "a/new.go"), "package a\n\nvar three = 3\n")
	issues := []lintIssue{
		finding("errcheck", "a/a.go", 3), finding("errcheck", "a/a.go", 5),
		finding("errcheck", "a/new.go", 3), finding("errcheck", "b/b.go", 3),
	}
	want := []string{"a/a.go:5", "a/new.go:3"}
	if got := kept(t, repo, issues...); !slices.Equal(got, want) {
		t.Errorf("uncommitted: %v, want %v", got, want)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "change")
	if got := kept(t, repo, issues...); !slices.Equal(got, want) {
		t.Errorf("committed: %v, want %v", got, want)
	}

	// A folder on the list is checked in full; one below it too.
	for _, list := range []string{"# refactored\nb/ # done\n", "./b", `.\b`, "."} {
		writeFile(t, filepath.Join(repo, lintFullFile), list)
		if got := kept(t, repo, issues...); !slices.Contains(got, "b/b.go:3") {
			t.Errorf("with b in full (%q): %v", list, got)
		}
	}
	writeFile(t, filepath.Join(repo, lintFullFile), "gone\n")
	if _, err := newLintFilter(repo, ""); err == nil || !strings.Contains(err.Error(), "no folder gone") {
		t.Errorf("a missing folder on the list: %v", err)
	}

	// Code that doesn't compile always counts.
	if err := os.Remove(filepath.Join(repo, lintFullFile)); err != nil {
		t.Fatal(err)
	}
	if got := kept(t, repo, finding("typecheck", "b/b.go", 3)); len(got) != 1 {
		t.Errorf("typecheck: %v", got)
	}
	if _, err := newLintFilter(repo, "nowhere"); err == nil || !strings.Contains(err.Error(), "NUCLEUS_LINT_BASE") {
		t.Errorf("an unknown base: %v", err)
	}
}

// A function over a size limit counts only when the change made it worse,
// though the linter always reports it on its first line.
func TestLintFunctionSize(t *testing.T) {
	const name = "(e *env) big()"
	old := "package a\n\n" + goFuncSrc(name, 120, 25)
	for _, tc := range []struct {
		what               string
		files              map[string]string // "" deletes
		file               string
		length, complexity bool
	}{
		{"untouched", nil, "a/a.go", false, false},
		{"edited, same size", map[string]string{"a/a.go": strings.Replace(old, "\ty()\n", "\tz()\n", 1)}, "a/a.go", false, false},
		{"longer", map[string]string{"a/a.go": "package a\n\n" + goFuncSrc(name, 121, 25)}, "a/a.go", true, false},
		{"a comment added", map[string]string{"a/a.go": strings.Replace(old, "\ty()\n", "\t// why\n\ty()\n", 1)}, "a/a.go", false, false},
		{"more complex", map[string]string{"a/a.go": "package a\n\n" + goFuncSrc(name, 120, 26)}, "a/a.go", false, true},
		{"smaller", map[string]string{"a/a.go": "package a\n\n" + goFuncSrc(name, 110, 22)}, "a/a.go", false, false},
		{"new", map[string]string{"a/b.go": "package a\n\n" + goFuncSrc("other()", 120, 25)}, "a/b.go", true, true},
		{"moved", map[string]string{"a/a.go": "package a\n", "a/b.go": old}, "a/b.go", false, false},
		{"moved, file deleted", map[string]string{"a/a.go": "", "a/b.go": old + "\nvar more = 1\n"}, "a/b.go", false, false},
		{"moved and longer", map[string]string{"a/a.go": "package a\n", "a/b.go": "package a\n\n" + goFuncSrc(name, 130, 25)}, "a/b.go", true, false},
		{"copied", map[string]string{"a/a.go": old + "\nvar more = 1\n", "c/c.go": old}, "c/c.go", true, true},
	} {
		t.Run(tc.what, func(t *testing.T) {
			repo := lintRepo(t, map[string]string{"a/a.go": old})
			for p, body := range tc.files {
				if body != "" {
					writeFile(t, filepath.Join(repo, p), body)
				} else if err := os.Remove(filepath.Join(repo, p)); err != nil {
					t.Fatal(err)
				}
			}
			if got := len(kept(t, repo, finding("funlen", tc.file, 3))) == 1; got != tc.length {
				t.Errorf("funlen counts: %v, want %v", got, tc.length)
			}
			if got := len(kept(t, repo, finding("gocyclo", tc.file, 3))) == 1; got != tc.complexity {
				t.Errorf("gocyclo counts: %v, want %v", got, tc.complexity)
			}
		})
	}
}

func TestMeasure(t *testing.T) {
	funcs, err := measure(`package a

// Doc comments don't count.
func (s Set[T]) f(a, b bool) {
	// Nor do these.
	if a && b || a {
		for range 3 {
		}
	}
	switch {
	case a:
	default:
	}
}

var g = func() {
	select {
	case <-c:
	default:
	}
}
`)
	if err != nil {
		t.Fatal(err)
	}
	if f := funcs["Set[T].f"]; f != (goFunc{from: 4, to: 14, lines: 8, complexity: 6}) {
		t.Errorf("f = %+v (%v)", f, funcs)
	}
	if g := funcs["g"]; g != (goFunc{from: 16, to: 21, lines: 4, complexity: 2}) {
		t.Errorf("g = %+v", g)
	}

	twice, err := measure("package a\n\n" + goFuncSrc("init()", 5, 1) + goFuncSrc("init()", 9, 2))
	if err != nil || twice["init"].lines != 5 || twice["init#2"].lines != 9 {
		t.Errorf("two init functions: %+v, %v", twice, err)
	}
}

func TestParseGoDiff(t *testing.T) {
	got := parseGoDiff(`diff --git a/a.go b/b.go
similarity index 90%
rename from a.go
rename to b.go
--- a/a.go
+++ b/b.go
@@ -3 +3,2 @@ func f() {
-x
+++ b/not-a-file.go
+y
@@ -9,2 +10,0 @@
-gone
-gone
diff --git a/c.go b/c.go
deleted file mode 100644
--- a/c.go
+++ /dev/null
@@ -1 +0,0 @@
-package c`)
	if len(got) != 2 || got[0].old != "a.go" || got[0].new != "b.go" || !slices.Equal(got[0].lines, [][2]int{{3, 4}}) ||
		got[1].old != "c.go" || got[1].new != "" || got[1].lines != nil {
		t.Errorf("got %+v", got)
	}
}

func TestGoLint(t *testing.T) {
	repo := lintRepo(t, map[string]string{"a.go": "package a\n"})
	writeFile(t, filepath.Join(repo, "b.go"), "package a\n\n//gocyclo:ignore\nfunc b() {}\n")
	old := golangci
	t.Cleanup(func() { golangci = old })
	golangci = func(string, io.Writer) ([]lintIssue, error) {
		return parseLint([]byte(`{"Issues":[
			{"FromLinter":"errcheck","Text":"not checked","Pos":{"Filename":"a.go","Line":1,"Column":2}},
			{"FromLinter":"errcheck","Text":"not checked","Pos":{"Filename":"b.go","Line":4,"Column":2}}]}` + "\n"))
	}
	var out bytes.Buffer
	err := goLint(repo, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "2 Go lint problem(s)") {
		t.Errorf("err = %v", err)
	}
	want := "b.go:4:2: not checked (errcheck)\nb.go:3:1: write //nolint:gocyclo // <reason> instead of gocyclo:ignore (gocyclo)\n"
	if out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
	if s := parseProblems("golangci-lint", out.Bytes()); s == nil || len(s.failures) != 1 {
		t.Errorf("the check's summary: %+v", s)
	}

	if got, err := parseLint([]byte(`{"Issues":[{"Pos":{"Filename":"internal\\kb\\a.go"}}]}`)); err != nil || got[0].Pos.Filename != "internal/kb/a.go" {
		t.Errorf("a Windows path: %+v, %v", got, err)
	}
	if _, err := parseLint([]byte("oops")); err == nil {
		t.Error("a broken report passed")
	}
}
