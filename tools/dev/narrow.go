package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Which browser specs a change needs (AIO-75). A change inside one of the
// areas below runs only that area's specs, in the desktop and phone-touch
// projects; every other path needs the whole suite, and so does a path this
// map doesn't know. CI still runs the whole suite, with the key flows in
// Firefox and WebKit.
// narrow_test.go fails when a spec, a feature folder or an import is missing
// here.

// featureSpecs is each web/src/features folder's own specs (without
// .spec.ts). A folder not in narrowFeatures is listed because it imports one
// that is.
var featureSpecs = map[string][]string{
	"activity": {"accessibility", "activity", "dates", "phone-add", "phone-frame", "rail", "tablet", "tab-titles", "top-strip"},
	"audit":    {"audit"},
	"auth":     {"accessibility", "auth", "managers"},
	"edit":     {"choices", "copy-for-agent", "editing-layout", "item-looks", "item-scroll", "outline", "tablet"},
	"files":    {"files"},
	"history":  {"choices", "history", "tablet", "text-width"},
	"issues": {"accessibility", "attributes", "board", "board-work", "catalog", "check-screen", "choices", "comments", "content-layout", "copy-for-agent", "custom-attributes", "dates", "editing-layout", "empty-columns", "filters", "issue-history", "issue-sections",
		"issues", "item-looks", "item-scroll", "large-projects", "list-board-width", "list-order", "nesting", "phone-add", "phone-rows", "project-looks", "subissues-links", "tablet", "text-width", "top-strip", "undo"},
	"kb":       {"accessibility", "choices", "content-layout", "copy-for-agent", "editing-layout", "item-looks", "item-scroll", "kb", "organizations", "outline", "phone-add", "phone-frame", "rail", "tablet", "tags", "templates", "text-width", "undo", "workspaces"},
	"links":    {"accessibility", "issue-sections", "links", "subissues-links"},
	"meta":     {"dates", "editing-layout", "issue-sections"},
	"palette":  {"copy-for-agent", "focus", "organizations", "palette", "phone-add", "phone-frame", "shortcuts"},
	"search":   {"accessibility", "phone-add", "phone-frame", "phone-rows", "rail", "search", "tablet", "tab-titles", "top-strip"},
	"settings": {"accessibility", "catalog", "controls", "custom-attributes", "deactivate", "focus", "grants", "managers", "organizations", "phone-add", "phone-frame", "settings", "settings-area", "settings-hit-areas", "settings-looks", "settings-order", "shortcuts", "tablet", "templates", "today-groups", "tokens", "trash"},
	"today":    {"accessibility", "auth", "check-screen", "list-board-width", "phone-add", "phone-frame", "phone-rows", "rail", "tablet", "today", "today-groups", "today-looks", "top-strip", "undo"},
	"trash":    {"not-found", "settings-area", "trash"},
	"undo":     {"check-screen", "undo"},
}

// narrowFeatures are the feature folders whose changes don't need the whole
// suite, with the feature folders that import them (style sheets too). The
// router, main.tsx and sheets.ts import some as well; they add no specs.
var narrowFeatures = map[string][]string{
	"activity": {"kb"},
	"audit":    nil,
	"files":    {"history", "issues", "kb"},
	"meta":     {"issues", "kb"},
	"palette":  {"kb", "settings"},
	"search":   {"kb"},
	"settings": nil,
	"today":    {"kb"},
	"trash":    {"settings"},
}

// narrowPackages are the Go packages under internal/ that only the server's
// entry points and the store import, with their specs.
var narrowPackages = map[string][]string{
	"history": {"activity", "comments", "history", "issue-history", "trash"},
	"links":   {"links", "subissues-links"},
	"search":  {"palette", "phone-add", "phone-frame", "search"},
}

// wholeSuiteSpecs belong to no area above: they cover shared code (the
// editor, the shell, the server), whose changes run the whole suite.
var wholeSuiteSpecs = []string{"editor", "editor-fixtures", "looks", "mermaid", "paste", "pwa", "smoke", "typing-latency"}

// narrowProjects are the Playwright projects of a narrowed run.
var narrowProjects = []string{"desktop", "phone-touch"}

// areaSpecs is the specs a changed path needs and its area in words; ok is
// false when it needs the whole suite.
func areaSpecs(p string) (specs []string, area string, ok bool) {
	if s := pathScope(p); s != scopeAll {
		return nil, "", true // docs and the dev tool reach no browser test
	}
	parts := strings.Split(p, "/")
	switch {
	case len(parts) >= 5 && strings.HasPrefix(p, "web/src/features/"):
		f := parts[3]
		importers, narrow := narrowFeatures[f]
		if !narrow {
			return nil, "", false
		}
		specs = slices.Clone(featureSpecs[f])
		for _, i := range importers {
			specs = append(specs, featureSpecs[i]...)
		}
		area = strings.Join(parts[:4], "/")
	case len(parts) == 3 && strings.HasPrefix(p, "web/e2e/") && strings.HasSuffix(p, ".spec.ts"):
		specs, area = []string{strings.TrimSuffix(parts[2], ".spec.ts")}, p
	case len(parts) >= 3 && parts[0] == "internal":
		specs, area = slices.Clone(narrowPackages[parts[1]]), "internal/"+parts[1]
	}
	return specs, area, len(specs) > 0
}

// changeSpecs is the specs the changed paths need together, as file names
// under web/e2e, sorted, and the areas they are in. When a path needs the
// whole suite (or a spec it needs isn't there, such as a deleted one), whole
// names that path.
func changeSpecs(root string, paths []string) (specs, areas []string, whole string) {
	for _, p := range paths {
		names, area, ok := areaSpecs(p)
		if !ok {
			return nil, nil, p
		}
		for _, n := range names {
			file := n + ".spec.ts"
			if !specExists(root, file) {
				return nil, nil, p
			}
			specs = append(specs, file)
		}
		if area != "" {
			areas = append(areas, area)
		}
	}
	return sortedSet(specs), sortedSet(areas), ""
}

func specExists(root, file string) bool {
	info, err := os.Stat(filepath.Join(root, "web", "e2e", file))
	return err == nil && info.Mode().IsRegular()
}

// sortedSet is list sorted, each value once.
func sortedSet(list []string) []string {
	list = slices.Clone(list)
	slices.Sort(list)
	return slices.Compact(list)
}
