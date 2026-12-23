package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Go lint runs golangci-lint with .golangci.yml on the whole repository and
// reports what the change since origin/main is responsible for. The linter's
// own filter for new code isn't enough: it goes by the line a finding is on,
// and a function that is too long or too complex is reported on its first
// line, so it could grow unseen.

// golangciLint is the pinned linter. `go run` builds it once with this
// repository's Go, on every platform, and checks it against Go's checksum
// database. CI's build cache is keyed by this file.
const golangciLint = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0"

// lintFullFile lists the folders where every finding counts.
const lintFullFile = ".golangci-full.txt"

// lintRuleFiles decide which findings count.
var lintRuleFiles = []string{".golangci.yml", lintFullFile, "tools/dev/golint.go"}

type lintIssue struct {
	FromLinter string
	Text       string
	Pos        struct {
		Filename     string
		Line, Column int
	}
}

func (i lintIssue) String() string {
	return fmt.Sprintf("%s:%d:%d: %s (%s)", i.Pos.Filename, i.Pos.Line, i.Pos.Column, i.Text, i.FromLinter)
}

func cmdGoLint(args []string, out io.Writer) error {
	fs := newFlags("go-lint", "go-lint", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return goLint(root, out)
}

func goLint(root string, out io.Writer) error {
	filter, err := newLintFilter(root, os.Getenv("NUCLEUS_LINT_BASE"))
	if err != nil {
		return err
	}
	issues, err := golangci(root, out)
	if err != nil {
		return err
	}
	found, err := filter.apply(issues)
	if err != nil {
		return err
	}
	silenced, err := filter.silenced()
	if err != nil {
		return err
	}
	found = append(found, silenced...)
	for _, i := range found {
		fmt.Fprintln(out, i)
	}
	if len(found) > 0 {
		return fmt.Errorf("%d Go lint problem(s) in new or changed code. When a rule looks wrong for the code, ask the owner once and record the answer: //nolint:<rule> // <reason>", len(found))
	}
	return nil
}

// golangci returns all findings on the repository. Tests replace it.
var golangci = func(root string, log io.Writer) ([]lintIssue, error) {
	// Outside the module, go run may pick an older Go than go.mod asks for,
	// and the linter refuses code newer than the Go it was built with.
	version, err := output(root, "go", "env", "GOVERSION")
	if err != nil {
		return nil, err
	}
	version, _, _ = strings.Cut(version, " ") // drop the experiments
	cmd := exec.Command("go", "run", golangciLint, "run", "--output.json.path=stdout", "--show-stats=false",
		"--issues-exit-code=0", "--allow-parallel-runners", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if strings.HasPrefix(version, "go1") {
		cmd.Env = append(cmd.Env, "GOTOOLCHAIN="+version)
	}
	var stdout bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, log
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("golangci-lint: %w", err)
	}
	return parseLint(stdout.Bytes())
}

func parseLint(raw []byte) ([]lintIssue, error) {
	var report struct{ Issues []lintIssue }
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&report); err != nil {
		return nil, fmt.Errorf("golangci-lint's report: %w", err)
	}
	for i := range report.Issues {
		p := &report.Issues[i].Pos
		p.Filename = strings.ReplaceAll(p.Filename, `\`, "/")
	}
	return report.Issues, nil
}

// A goChange is one Go file that differs from the base.
type goChange struct {
	old, new string // "" when added or deleted
	whole    bool   // every line is new
	lines    [][2]int
}

func (c goChange) touches(line int) bool {
	return c.whole || slices.ContainsFunc(c.lines, func(r [2]int) bool { return r[0] <= line && line <= r[1] })
}

// A lintFilter keeps the findings a change is responsible for.
type lintFilter struct {
	root    string
	base    string
	full    []string
	changes []goChange
	funcs   map[string]map[string]goFunc // by file, "<base>:" before those of the base
}

// newLintFilter compares the checkout, uncommitted and new files included,
// with where it left base ("": origin/main).
func newLintFilter(root, base string) (*lintFilter, error) {
	if base == "" {
		base = "origin/main"
	}
	from, err := output(root, "git", "merge-base", base, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("no base to compare with: fetch %s, or name another commit in NUCLEUS_LINT_BASE: %w", base, err)
	}
	f := &lintFilter{root: root, base: from, funcs: map[string]map[string]goFunc{}}
	if f.full, err = lintFull(root); err != nil {
		return nil, err
	}
	diff, err := output(root, "git", "-c", "core.quotepath=off", "diff", "--no-color", "--no-ext-diff", "--unified=0",
		"--find-renames", "--src-prefix=a/", "--dst-prefix=b/", from, "--", "*.go")
	if err != nil {
		return nil, err
	}
	f.changes = parseGoDiff(diff)
	added, err := output(root, "git", "ls-files", "-z", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for _, p := range strings.Split(added, "\x00") {
		if p != "" {
			f.changes = append(f.changes, goChange{new: p, whole: true})
		}
	}
	return f, nil
}

// lintFull reads the folders where every finding counts.
func lintFull(root string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, lintFullFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, l := range strings.Split(string(raw), "\n") {
		l, _, _ = strings.Cut(l, "#")
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		l = path.Clean(strings.ReplaceAll(l, `\`, "/"))
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(l))); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s: no folder %s", lintFullFile, l)
		}
		dirs = append(dirs, l)
	}
	return dirs, nil
}

var hunkLine = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// parseGoDiff reads a git diff without context lines.
func parseGoDiff(diff string) []goChange {
	var list []goChange
	header := false
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "diff --git ") {
			list, header = append(list, goChange{}), true
			continue
		}
		if len(list) == 0 {
			continue
		}
		c := &list[len(list)-1]
		if m := hunkLine.FindStringSubmatch(l); m != nil {
			header = false
			start, _ := strconv.Atoi(m[1])
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			if n > 0 {
				c.lines = append(c.lines, [2]int{start, start + n - 1})
			}
			continue
		}
		if !header { // a changed line may look like a file name
			continue
		}
		if p, ok := strings.CutPrefix(l, "--- a/"); ok {
			c.old = strings.TrimRight(p, "\t")
		} else if p, ok := strings.CutPrefix(l, "+++ b/"); ok {
			c.new = strings.TrimRight(p, "\t")
		}
	}
	return list
}

func (f *lintFilter) apply(issues []lintIssue) ([]lintIssue, error) {
	var found []lintIssue
	for _, i := range issues {
		ok, err := f.counts(i)
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, i)
		}
	}
	return found, nil
}

// gocyclo's own directive turns it off without a rule for the reason.
var gocycloIgnore = regexp.MustCompile(`^\s*//gocyclo:ignore\b`)

// silenced finds new gocyclo:ignore directives, which nolintlint doesn't see.
func (f *lintFilter) silenced() ([]lintIssue, error) {
	var found []lintIssue
	for _, c := range f.changes {
		if c.new == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(c.new)))
		if err != nil {
			return nil, err
		}
		for n, l := range strings.Split(string(raw), "\n") {
			if c.touches(n+1) && gocycloIgnore.MatchString(l) {
				i := lintIssue{FromLinter: "gocyclo", Text: "write //nolint:gocyclo // <reason> instead of gocyclo:ignore"}
				i.Pos.Filename, i.Pos.Line, i.Pos.Column = c.new, n+1, 1
				found = append(found, i)
			}
		}
	}
	return found, nil
}

// counts says whether the change is responsible for a finding.
func (f *lintFilter) counts(i lintIssue) (bool, error) {
	if i.FromLinter == "typecheck" { // the code doesn't compile
		return true, nil
	}
	for _, dir := range f.full {
		if dir == "." || strings.HasPrefix(i.Pos.Filename, dir+"/") {
			return true, nil
		}
	}
	at := slices.IndexFunc(f.changes, func(c goChange) bool { return c.new == i.Pos.Filename })
	if at < 0 {
		return false, nil
	}
	if i.FromLinter == "funlen" || i.FromLinter == "gocyclo" {
		return f.worse(i, f.changes[at])
	}
	return f.changes[at].touches(i.Pos.Line), nil
}

// worse says whether the function an issue is about is new, or longer (for
// funlen) or more complex (for gocyclo) than in the base.
func (f *lintFilter) worse(i lintIssue, c goChange) (bool, error) {
	now, err := f.current(c.new)
	if err != nil {
		return false, err
	}
	for name, fn := range now {
		if i.Pos.Line < fn.from || i.Pos.Line > fn.to {
			continue
		}
		before, ok, err := f.before(name, c)
		if err != nil || !ok {
			return true, err
		}
		if i.FromLinter == "funlen" {
			return fn.lines > before.lines, nil
		}
		return fn.complexity > before.complexity, nil
	}
	return c.touches(i.Pos.Line), nil
}

// before finds a function in the base: in the same file, else in another
// changed file that no longer has it, so moving a function isn't a problem.
func (f *lintFilter) before(name string, c goChange) (goFunc, bool, error) {
	if c.old != "" {
		funcs, err := f.inBase(c.old)
		if err != nil {
			return goFunc{}, false, err
		}
		if fn, ok := funcs[name]; ok {
			return fn, true, nil
		}
	}
	for _, o := range f.changes {
		if o.old == "" || o.old == c.old {
			continue
		}
		funcs, err := f.inBase(o.old)
		if err != nil {
			return goFunc{}, false, err
		}
		fn, ok := funcs[name]
		if !ok {
			continue
		}
		if o.new != "" {
			now, err := f.current(o.new)
			if err != nil {
				return goFunc{}, false, err
			}
			if _, still := now[name]; still {
				continue
			}
		}
		return fn, true, nil
	}
	return goFunc{}, false, nil
}

func (f *lintFilter) current(file string) (map[string]goFunc, error) {
	return f.read(file, func() (string, error) {
		raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(file)))
		return string(raw), err
	})
}

func (f *lintFilter) inBase(file string) (map[string]goFunc, error) {
	spec := f.base + ":" + file
	return f.read(spec, func() (string, error) { return output(f.root, "git", "show", spec) })
}

func (f *lintFilter) read(key string, src func() (string, error)) (map[string]goFunc, error) {
	if funcs, ok := f.funcs[key]; ok {
		return funcs, nil
	}
	text, err := src()
	if err != nil {
		return nil, err
	}
	funcs, err := measure(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	f.funcs[key] = funcs
	return funcs, nil
}

// A goFunc is a function's place and size, counted as funlen and gocyclo do.
type goFunc struct {
	from, to   int
	lines      int // without the first and last, and comments
	complexity int
}

// measure sizes the functions of a Go file, by name with the receiver's type.
func measure(src string) (map[string]goFunc, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	funcs := map[string]goFunc{}
	add := func(name string, n ast.Node) {
		fn := goFunc{from: line(n.Pos()), to: line(n.End())}
		fn.lines = fn.to - fn.from - 1
		for _, c := range file.Comments {
			if line(c.Pos()) > fn.from && line(c.End()) < fn.to {
				fn.lines -= len(c.List)
			}
		}
		fn.complexity = complexity(n)
		key := name
		for i := 2; funcs[key].from > 0; i++ { // a file may have several init functions
			key = fmt.Sprintf("%s#%d", name, i)
		}
		funcs[key] = fn
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = strings.TrimPrefix(types.ExprString(d.Recv.List[0].Type), "*") + "." + name
			}
			add(name, d)
		case *ast.GenDecl: // var name = func() {...}
			for _, s := range d.Specs {
				v, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, x := range v.Values {
					if lit, ok := x.(*ast.FuncLit); ok {
						add(v.Names[0].Name, lit)
					}
				}
			}
		}
	}
	return funcs, nil
}

// complexity is the cyclomatic complexity: one, and one more per branch.
func complexity(n ast.Node) int {
	total := 1
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
			total++
		case *ast.CaseClause:
			if n.List != nil {
				total++
			}
		case *ast.CommClause:
			if n.Comm != nil {
				total++
			}
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				total++
			}
		}
		return true
	})
	return total
}
