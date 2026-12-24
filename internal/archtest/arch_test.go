// Package archtest enforces the spine's dependency diagram (AD-26): every
// import edge between Nucleus packages must be an arrow in the diagram, and
// database/sql and the SQLite driver may be imported only by store/sqlite.
package archtest

import (
	"errors"
	"fmt"
	"go/build"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// components maps a package directory (relative to the module root) to its
// node in the spine diagram. Subpackages belong to their parent's node.
var components = map[string]string{
	"cmd/nucleus":           "main",
	"internal/adapter/http": "http",
	"internal/adapter/mcp":  "mcp",
	"internal/adapter/cli":  "cli",
	"internal/pipeline":     "pipeline",
	"internal/access":       "access",
	"internal/settings":     "settings",
	"internal/doc":          "doc",
	"internal/shared":       "shared",
	"internal/events":       "events",
	"internal/jobs":         "jobs",
	"internal/sideeffect":   "sideeffect",
	"internal/store/sqlite": "store",
	"internal/archtest":     "archtest",
	// Domain modules.
	"internal/org":     "domain",
	"internal/kb":      "domain",
	"internal/issues":  "domain",
	"internal/links":   "domain",
	"internal/history": "domain",
	"internal/search":  "domain",
	"internal/files":   "domain",
	"internal/audit":   "domain",
	"internal/backup":  "domain",
}

// allowed is the diagram's arrows. "Ports" live in pipeline (pipeline.Store,
// pipeline.Tx) and in the domain modules that define them, so an arrow to
// PORT (or "module query interfaces") is an import of pipeline or a domain
// module. Edges inside one node (a package and its subpackages, or one
// domain module using another's exported query/port interfaces) are allowed.
var allowed = map[string][]string{
	// MAIN -> HTTP, MCP, CLI; MAIN -.blank-imports.-> DOM. main is also the
	// composition root: it opens the store, builds the Dispatcher and starts
	// the side-effect sink (AD-30) it hands to the adapters, and starts the
	// scheduler (AD-25) with the pruning jobs it wires to the store.
	"main":     {"http", "mcp", "cli", "domain", "store", "pipeline", "sideeffect", "jobs", "settings"},
	"http":     {"pipeline", "domain", "events", "settings"},
	"mcp":      {"pipeline", "domain", "settings", "shared"},
	"cli":      {"pipeline"},
	"domain":   {"pipeline", "access", "settings", "doc", "shared"},
	"pipeline": {"access", "settings"},
	"access":   {"sideeffect"},
	"jobs":     {"pipeline", "domain"},
	"events":   {"pipeline", "domain", "access"},
	// STORE -.implements.-> PORT.
	"store":    {"pipeline", "domain", "settings"},
	"settings": {"pipeline", "access"},
	"doc":      nil,
	// Helpers with no domain knowledge: never a domain module, access or
	// settings.
	"shared":     {"pipeline", "doc"},
	"sideeffect": nil,
	"archtest":   nil,
}

// forbiddenModuleEdges are domain-to-domain imports the spine rules out even
// though both packages are in the "domain" node: kb reaches the workspace
// and its KB through its own ports, never org internals (story 6); issues
// likewise (story 7).
var forbiddenModuleEdges = map[string][]string{
	"internal/kb": {"internal/org", "internal/links"},
	// issues reaches the workspace through its own ports, never org or kb.
	// Neither imports links: their content writes reach it only through the
	// pipeline's derived-data step (AD-24), story 8.
	"internal/issues": {"internal/org", "internal/kb", "internal/links"},
	// links reads pages and issues through its own ports, never kb or
	// issues internals, and never org.
	"internal/links": {"internal/org", "internal/kb", "internal/issues"},
	// history reads items and restores them only through the pipeline's
	// versioned-kind registry and registered command names (story 9).
	"internal/history": {"internal/org", "internal/kb", "internal/issues", "internal/links"},
	// files reads the items it serves and owns through its own ports and
	// access, never another module (BEN-53).
	"internal/files": {"internal/org", "internal/kb", "internal/issues", "internal/links", "internal/history"},
}

// sqlOnlyInStore are import paths (and their subpackages) allowed only in store.
var sqlOnlyInStore = []string{"database/sql", "modernc.org/sqlite"}

type pkg struct {
	dir     string   // relative to the module root, slash-separated
	imports []string // non-test imports: the production graph
	all     []string // non-test and test imports
}

// load returns every Go package under cmd/ and internal/ of the module at
// root. Diagram edges are checked on the production graph (non-test
// imports): tests may compose packages, e.g. a store test dispatching a
// command needs access.Actor. The database/sql rule covers test files too.
func load(root string) (module string, pkgs []pkg, err error) {
	return loadFor(root, build.Default)
}

func loadFor(root string, buildContext build.Context) (module string, pkgs []pkg, err error) {
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", nil, err
	}
	for _, line := range strings.Split(string(gomod), "\n") {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			module = strings.TrimSpace(m)
		}
	}
	if module == "" {
		return "", nil, errors.New("no module line in go.mod")
	}
	for _, top := range []string{"cmd", "internal"} {
		start := filepath.Join(root, top)
		if _, err := os.Stat(start); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			name := d.Name()
			if p != start && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			bp, err := buildContext.ImportDir(p, 0)
			var noGo *build.NoGoError
			if errors.As(err, &noGo) {
				return nil
			}
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			seen := map[string]bool{}
			var all []string
			for _, list := range [][]string{bp.Imports, bp.TestImports, bp.XTestImports} {
				for _, i := range list {
					if !seen[i] {
						seen[i] = true
						all = append(all, i)
					}
				}
			}
			sort.Strings(all)
			pkgs = append(pkgs, pkg{dir: filepath.ToSlash(rel), imports: bp.Imports, all: all})
			return nil
		})
		if err != nil {
			return "", nil, err
		}
	}
	return module, pkgs, nil
}

// component returns the diagram node of a module-relative package dir.
func component(dir string) (string, bool) {
	best, node := "", ""
	for prefix, n := range components {
		if (dir == prefix || strings.HasPrefix(dir, prefix+"/")) && len(prefix) > len(best) {
			best, node = prefix, n
		}
	}
	return node, best != ""
}

// check returns one message per violation.
func check(module string, pkgs []pkg) []string {
	var out []string
	for _, p := range pkgs {
		from, ok := component(p.dir)
		if !ok {
			out = append(out, fmt.Sprintf("package %s is not in the spine source tree", p.dir))
			continue
		}
		for _, imp := range p.all {
			for _, banned := range sqlOnlyInStore {
				if (imp == banned || strings.HasPrefix(imp, banned+"/")) && from != "store" {
					out = append(out, fmt.Sprintf("%s imports %s: only internal/store/sqlite may", p.dir, imp))
				}
			}
		}
		for _, imp := range p.imports {
			rel, ok := strings.CutPrefix(imp, module+"/")
			if !ok {
				continue
			}
			to, ok := component(rel)
			if !ok {
				out = append(out, fmt.Sprintf("forbidden edge %s -> %s: target is not in the spine source tree", p.dir, rel))
				continue
			}
			if banned := forbiddenModuleEdges[p.dir]; contains(banned, rel) || containsPrefix(banned, rel) {
				out = append(out, fmt.Sprintf("forbidden edge %s -> %s (a domain module reached into another's internals)", p.dir, rel))
				continue
			}
			if to == from || contains(allowed[from], to) {
				continue
			}
			out = append(out, fmt.Sprintf("forbidden edge %s -> %s (%s -> %s is not in the spine diagram)", p.dir, rel, from, to))
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsPrefix(list []string, s string) bool {
	for _, v := range list {
		if strings.HasPrefix(s, v+"/") {
			return true
		}
	}
	return false
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

type platform struct{ os, arch string }

var supportedPlatforms = []platform{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "arm64"}, {"windows", "amd64"}}

// build.Default carries feature tags for the host CPU. Ask the Go toolchain
// for the target's tags so cross-platform scans select the same source files.
func contextFor(t *testing.T, target platform) build.Context {
	t.Helper()
	cmd := exec.Command("go", "list", "-f", `{{join context.ToolTags " "}}{{"\n"}}{{join context.BuildTags " "}}`, "./internal/archtest")
	cmd.Dir = moduleRoot(t)
	cmd.Env = append(os.Environ(), "GOOS="+target.os, "GOARCH="+target.arch, "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("get build tags for %s/%s: %v: %s", target.os, target.arch, err, out)
	}
	lines := strings.SplitN(string(out), "\n", 2)
	if len(lines) != 2 {
		t.Fatalf("unexpected build tags for %s/%s: %q", target.os, target.arch, out)
	}
	ctx := build.Default
	ctx.GOOS, ctx.GOARCH, ctx.CgoEnabled = target.os, target.arch, false
	ctx.ToolTags, ctx.BuildTags = strings.Fields(lines[0]), strings.Fields(lines[1])
	return ctx
}

func TestImportGraphMatchesSpine(t *testing.T) {
	for _, platform := range supportedPlatforms {
		t.Run(platform.os+"/"+platform.arch, func(t *testing.T) {
			ctx := contextFor(t, platform)
			module, pkgs, err := loadFor(moduleRoot(t), ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(pkgs) == 0 {
				t.Fatal("no packages loaded")
			}
			for _, v := range check(module, pkgs) {
				t.Error(v)
			}
		})
	}
}

func TestPlatformSpecificForbiddenImport(t *testing.T) {
	const mod = "github.com/NucleusBaseDev/nucleus"
	for _, test := range []struct {
		target platform
		tag    string
	}{{platform{"linux", "amd64"}, "amd64.v1"}, {platform{"linux", "arm64"}, "arm64.v8.0"}, {platform{"darwin", "arm64"}, "arm64.v8.0"}, {platform{"windows", "amd64"}, "amd64.v1"}} {
		t.Run(test.target.os+"/"+test.target.arch, func(t *testing.T) {
			if !slices.Contains(supportedPlatforms, test.target) {
				t.Fatalf("supported target %s/%s is missing from the architecture scan", test.target.os, test.target.arch)
			}
			root := writeFixture(t, map[string]string{
				"go.mod":            "module " + mod + "\n",
				"internal/kb/kb.go": "package kb\n",
				"internal/kb/bad_" + test.target.os + "_" + test.target.arch + ".go": "//go:build " + test.tag + "\n\npackage kb\nimport _ \"database/sql\"\n",
			})
			for _, platform := range supportedPlatforms {
				ctx := contextFor(t, platform)
				module, pkgs, err := loadFor(root, ctx)
				if err != nil {
					t.Fatal(err)
				}
				found := strings.Contains(strings.Join(check(module, pkgs), "\n"), "internal/kb imports database/sql")
				want := platform == test.target
				if found != want {
					t.Errorf("%s/%s: found = %v, want %v", platform.os, platform.arch, found, want)
				}
			}
		})
	}
}

func TestOtherArchitectureFeatureTagsAreExcluded(t *testing.T) {
	const mod = "github.com/NucleusBaseDev/nucleus"
	root := writeFixture(t, map[string]string{
		"go.mod":                          "module " + mod + "\n",
		"internal/kb/kb.go":               "package kb\n",
		"internal/kb/bad_linux_amd64.go":  "//go:build arm64.v8.0\n\npackage kb\nimport _ \"database/sql\"\n",
		"internal/kb/bad_linux_arm64.go":  "//go:build amd64.v1\n\npackage kb\nimport _ \"database/sql\"\n",
		"internal/kb/bad_darwin_arm64.go": "//go:build amd64.v1\n\npackage kb\nimport _ \"database/sql\"\n",
	})
	for _, platform := range supportedPlatforms {
		module, pkgs, err := loadFor(root, contextFor(t, platform))
		if err != nil {
			t.Fatal(err)
		}
		if found := strings.Join(check(module, pkgs), "\n"); strings.Contains(found, "internal/kb imports database/sql") {
			t.Errorf("%s/%s: other architecture's feature tag selected: %s", platform.os, platform.arch, found)
		}
	}
}

func TestContextForUsesTargetAndConfiguredBuildTags(t *testing.T) {
	t.Setenv("GOAMD64", "v3")
	t.Setenv("GOFLAGS", "-tags=nucleus_arch_fixture")
	ctx := contextFor(t, platform{"linux", "amd64"})
	for _, tag := range []string{"amd64.v1", "amd64.v2", "amd64.v3"} {
		if !slices.Contains(ctx.ToolTags, tag) {
			t.Errorf("target tool tags %v do not contain %q", ctx.ToolTags, tag)
		}
	}
	if slices.Contains(ctx.ToolTags, "arm64.v8.0") {
		t.Errorf("ARM64 feature leaked into AMD64 tool tags: %v", ctx.ToolTags)
	}
	if !slices.Contains(ctx.BuildTags, "nucleus_arch_fixture") {
		t.Errorf("configured build tag missing: %v", ctx.BuildTags)
	}
}

// writeFixture builds a throwaway module tree for the checker.
func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestForbiddenEdgeIsNamed(t *testing.T) {
	const mod = "github.com/NucleusBaseDev/nucleus"
	root := writeFixture(t, map[string]string{
		"go.mod":                      "module " + mod + "\n\ngo 1.27.5\n",
		"internal/store/sqlite/s.go":  "package sqlite\n",
		"internal/pipeline/p.go":      "package pipeline\n",
		"internal/kb/kb.go":           "package kb\n\nimport (\n\t_ \"" + mod + "/internal/pipeline\"\n\t_ \"" + mod + "/internal/store/sqlite\"\n)\n",
		"internal/kb/sql_test.go":     "package kb\n\nimport _ \"database/sql\"\n",
		"internal/pipeline/bad_kb.go": "package pipeline\n\nimport _ \"" + mod + "/internal/kb\"\n",
		"internal/stray/x.go":         "package stray\n",
		"internal/org/o.go":           "package org\n",
		"internal/doc/d.go":           "package doc\n",
		"internal/shared/s.go":        "package shared\n\nimport (\n\t_ \"" + mod + "/internal/doc\"\n\t_ \"" + mod + "/internal/org\"\n\t_ \"" + mod + "/internal/pipeline\"\n)\n",
		"internal/org/shared.go":      "package org\n\nimport _ \"" + mod + "/internal/shared\"\n",
		"internal/kb/org.go":          "package kb\n\nimport _ \"" + mod + "/internal/org\"\n",
		"internal/kb/testdata/t/t.go": "package t\n\nimport _ \"database/sql\"\n",
	})
	module, pkgs, err := load(root)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(check(module, pkgs), "\n")
	for _, want := range []string{
		"forbidden edge internal/kb -> internal/store/sqlite",
		"forbidden edge internal/pipeline -> internal/kb",
		"internal/kb imports database/sql",
		"package internal/stray is not in the spine source tree",
		"forbidden edge internal/kb -> internal/org",
		"forbidden edge internal/shared -> internal/org",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("violations missing %q; got:\n%s", want, got)
		}
	}
	for _, edge := range []string{
		"internal/kb -> internal/pipeline",
		"internal/org -> internal/shared",
		"internal/shared -> internal/pipeline",
		"internal/shared -> internal/doc",
	} {
		if strings.Contains(got, edge) {
			t.Errorf("allowed edge %s reported:\n%s", edge, got)
		}
	}
	if strings.Contains(got, "testdata") {
		t.Errorf("testdata was scanned:\n%s", got)
	}
}
