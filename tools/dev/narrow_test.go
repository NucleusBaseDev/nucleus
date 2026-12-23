package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// repoDir is this repository, whose files the map in narrow.go describes.
var repoDir = filepath.Join("..", "..")

// Every spec and feature folder is in the map, and the map names nothing else.
func TestSpecMapIsComplete(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(repoDir, "web", "e2e"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk []string
	for _, e := range entries {
		if e.IsDir() {
			t.Errorf("web/e2e/%s: a folder of specs needs a rule in narrow.go", e.Name())
		}
		if n, ok := strings.CutSuffix(e.Name(), ".spec.ts"); ok {
			onDisk = append(onDisk, n)
		}
	}
	mapped := slices.Clone(wholeSuiteSpecs)
	for _, m := range []map[string][]string{featureSpecs, narrowPackages} {
		for area, specs := range m {
			for _, s := range specs {
				if slices.Contains(wholeSuiteSpecs, s) {
					t.Errorf("%s is a spec of %s and in wholeSuiteSpecs", s, area)
				}
			}
			mapped = append(mapped, specs...)
		}
	}
	mapped = sortedSet(mapped)
	for _, s := range onDisk {
		if !slices.Contains(mapped, s) {
			t.Errorf("web/e2e/%s.spec.ts is in no area: add it to featureSpecs or wholeSuiteSpecs in narrow.go", s)
		}
	}
	for _, s := range mapped {
		if !slices.Contains(onDisk, s) {
			t.Errorf("narrow.go names web/e2e/%s.spec.ts, which doesn't exist", s)
		}
	}

	folders, err := os.ReadDir(filepath.Join(repoDir, "web", "src", "features"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if len(featureSpecs[f.Name()]) == 0 {
			t.Errorf("web/src/features/%s has no specs in narrow.go", f.Name())
		}
	}
	if len(folders) != len(featureSpecs) {
		t.Errorf("narrow.go has %d features, web/src/features %d", len(featureSpecs), len(folders))
	}
	for _, full := range []string{"kb", "issues", "history", "edit", "auth", "links"} {
		if _, ok := narrowFeatures[full]; ok {
			t.Errorf("%s must run the whole suite", full)
		}
	}
	if got := sortedSet(slices.Concat(narrowPackages["history"], narrowPackages["links"], narrowPackages["search"])); len(narrowPackages) != 3 || len(got) == 0 {
		t.Errorf("narrow packages = %v", narrowPackages)
	}
}

var (
	jsImport  = regexp.MustCompile(`(?:\bfrom|\bimport)\s*\(?\s*['"](\.[^'"]*)['"]|@import\s+(?:url\()?['"]?(\.[^'")]*)`)
	inFeature = regexp.MustCompile(`^features/([^/]+)/`)
)

// The importers in narrowFeatures are the ones in the code. Outside the
// features only the router, the app's entry files and web/src/ui may import a
// narrow feature.
func TestFeatureImporters(t *testing.T) {
	src := filepath.Join(repoDir, "web", "src")
	found := map[string][]string{}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(d.Name(), ".test.") {
			return err
		}
		if !slices.Contains([]string{".ts", ".tsx", ".js", ".css"}, filepath.Ext(p)) {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		from := filepath.ToSlash(rel)
		for _, m := range jsImport.FindAllStringSubmatch(string(raw), -1) {
			to := inFeature.FindStringSubmatch(path.Join(path.Dir(from), m[1]+m[2]))
			if to == nil {
				continue
			}
			feature := to[1]
			if _, narrow := narrowFeatures[feature]; !narrow {
				continue
			}
			if f := inFeature.FindStringSubmatch(from); f != nil {
				if f[1] != feature {
					found[feature] = append(found[feature], f[1])
				}
			} else if !slices.Contains([]string{"router.tsx", "App.tsx", "main.tsx"}, from) && !strings.HasPrefix(from, "ui/") {
				t.Errorf("web/src/%s imports %s: it can't stay in narrowFeatures", from, feature)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f, want := range narrowFeatures {
		if got := sortedSet(found[f]); !slices.Equal(got, want) {
			t.Errorf("web/src/features/%s is imported by %v, narrow.go says %v", f, got, want)
		}
	}
	if len(found["settings"]) == 0 {
		t.Error("no import found at all: the scan is broken")
	}
}

// Only the server's entry points and the store import the narrow packages.
func TestNarrowPackageImporters(t *testing.T) {
	allowed := []string{"cmd/nucleus", "internal/adapter/http", "internal/adapter/mcp", "internal/store/sqlite"}
	seen := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(repoDir, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(repoDir, filepath.Dir(p))
			if err != nil {
				return err
			}
			from := filepath.ToSlash(rel)
			for _, i := range f.Imports {
				_, pkg, ok := strings.Cut(strings.Trim(i.Path.Value, `"`), "/nucleus/internal/")
				if _, narrow := narrowPackages[pkg]; !ok || !narrow {
					continue
				}
				seen++
				if !slices.Contains(allowed, from) {
					t.Errorf("%s imports internal/%s: it can't stay in narrowPackages", from, pkg)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if seen == 0 {
		t.Error("no import found at all: the scan is broken")
	}
}

func TestChangeSpecs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths []string
		specs []string // must be among them
		not   []string // must not be
		whole string
	}{
		{name: "a feature with no importer", paths: []string{"web/src/features/audit/AuditScreen.tsx"}, specs: []string{"audit"}, not: []string{"kb", "issues"}},
		{name: "a feature and its importer", paths: []string{"web/src/features/today/today.css"}, specs: []string{"today", "kb"}, not: []string{"board", "editor"}},
		{name: "one spec", paths: []string{"web/e2e/board.spec.ts"}, specs: []string{"board"}, not: []string{"issues"}},
		{name: "a union, with docs and the dev tool", paths: []string{"README.md", "tools/dev/ci.go", "web/src/features/audit/a.tsx", "web/e2e/board.spec.ts"}, specs: []string{"audit", "board"}, not: []string{"kb"}},
		{name: "a Go package", paths: []string{"internal/links/typed.go"}, specs: []string{"links", "subissues-links"}, not: []string{"kb"}},
		{name: "Markdown in a narrow Go package", paths: []string{"internal/search/README.md"}, specs: []string{"search"}},
		{name: "docs only", paths: []string{"README.md"}},

		{name: "a shared feature", paths: []string{"web/src/features/kb/KbTree.tsx"}, whole: "web/src/features/kb/KbTree.tsx"},
		{name: "narrow and shared", paths: []string{"web/src/features/audit/a.tsx", "web/src/ui/icons.tsx"}, whole: "web/src/ui/icons.tsx"},
		{name: "data", paths: []string{"web/src/data/client.ts"}, whole: "web/src/data/client.ts"},
		{name: "the editor", paths: []string{"web/src/editor/Editor.tsx"}, whole: "web/src/editor/Editor.tsx"},
		{name: "the router", paths: []string{"web/src/router.tsx"}, whole: "web/src/router.tsx"},
		{name: "an e2e helper", paths: []string{"web/e2e/kb-helpers.ts"}, whole: "web/e2e/kb-helpers.ts"},
		{name: "a spec in a folder", paths: []string{"web/e2e/sub/a.spec.ts"}, whole: "web/e2e/sub/a.spec.ts"},
		{name: "a deleted spec", paths: []string{"web/e2e/gone.spec.ts"}, whole: "web/e2e/gone.spec.ts"},
		{name: "an unknown feature", paths: []string{"web/src/features/new/New.tsx"}, whole: "web/src/features/new/New.tsx"},
		{name: "a file beside the features", paths: []string{"web/src/features/index.ts"}, whole: "web/src/features/index.ts"},
		{name: "a shared Go package", paths: []string{"internal/files/files.go"}, whole: "internal/files/files.go"},
		{name: "an entry point", paths: []string{"internal/adapter/http/api.go"}, whole: "internal/adapter/http/api.go"},
		{name: "a lock file", paths: []string{"web/package-lock.json"}, whole: "web/package-lock.json"},
		{name: "a gate runner", paths: []string{"tools/dev/passes.go"}, whole: "tools/dev/passes.go"},
	} {
		specs, _, whole := changeSpecs(repoDir, tc.paths)
		if whole != tc.whole {
			t.Errorf("%s: whole suite for %q, want %q", tc.name, whole, tc.whole)
		}
		for _, s := range tc.specs {
			if !slices.Contains(specs, s+".spec.ts") {
				t.Errorf("%s: %s not in %v", tc.name, s, specs)
			}
		}
		for _, s := range tc.not {
			if slices.Contains(specs, s+".spec.ts") {
				t.Errorf("%s: %s in %v", tc.name, s, specs)
			}
		}
		if tc.specs == nil && len(specs) > 0 {
			t.Errorf("%s: specs %v", tc.name, specs)
		}
	}
}

// The specs are Playwright file filters, matched as patterns against whole
// paths: links must not select subissues-links.
func TestE2ETasksNarrowed(t *testing.T) {
	last := func(c coverage) task {
		tasks := e2eTasks("windows", nil, c)
		return tasks[len(tasks)-1]
	}
	c := coverage{Areas: []string{everything}, Specs: []string{"links.spec.ts"}, Projects: narrowProjects}
	got := last(c)
	if !strings.HasSuffix(got.label, " --retries=1 --project=desktop --project=phone-touch e2e/links.spec.ts") || got.lock {
		t.Errorf("one spec: %q, lock %t", got.label, got.lock)
	}
	if regexp.MustCompile("e2e/links.spec.ts").MatchString("web/e2e/subissues-links.spec.ts") {
		t.Error("the filter also selects subissues-links")
	}
	c.Specs = make([]string, lockSpecs+1)
	if !last(c).lock || !last(fullCoverage("linux", "e2e")).lock {
		t.Error("a large or full run must hold the e2e lock")
	}
}
