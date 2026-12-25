package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Resolve the directory before --at switches checkouts. The file may
// exist only at the requested revision and can have a :line suffix.
func checkoutSpec(root, spec string) string {
	if !filepath.IsAbs(spec) {
		return spec
	}
	dir, file := filepath.Split(spec)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if rel, err := filepath.Rel(root, dir); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(filepath.Join(rel, file))
	}
	return spec
}

type projectNames []string

func (names *projectNames) add(value string) error {
	for _, name := range strings.Split(value, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			return errors.New("empty project name")
		}
		if !slices.Contains(*names, name) {
			*names = append(*names, name)
		}
	}
	return nil
}

// executedSpecs indexes the lines that ran by project and file. Playwright
// accepts the line of a describe block as well as a test's own line.
type executedSpecs map[string]map[string][]int

func (ran executedSpecs) record(sp pwSpec, test pwTest, groups []int) {
	files := ran[test.ProjectName]
	if files == nil {
		files = make(map[string][]int)
		ran[test.ProjectName] = files
	}
	if test.Status == "skipped" || len(test.Results) == 0 {
		return
	}
	file := normSpec(sp.File)
	lines := append(files[file], sp.Line)
	files[file] = append(lines, groups...)
}

func (ran executedSpecs) includes(target testTarget, project string) bool {
	for name, files := range ran {
		if project != "" && project != name {
			continue
		}
		lines := files[target.file]
		if len(lines) > 0 && (target.line == 0 || slices.Contains(lines, target.line)) {
			return true
		}
	}
	return false
}

// checkSelection uses the runner's report because Playwright can exit
// successfully when only one of several file filters matched.
func (s *summary) checkSelection(run e2eRun) {
	projects := slices.Clone(run.projects)
	for name := range s.executed {
		if !slices.Contains(projects, name) {
			projects = append(projects, name)
		}
	}
	slices.Sort(projects)
	for _, name := range projects {
		count := len(s.executed[name])
		unit := "specs"
		if count == 1 {
			unit = "spec"
		}
		s.counts += fmt.Sprintf(", %s: %d %s", name, count, unit)
	}
	// With default projects, tag filters can legitimately omit an entire
	// spec in Firefox or WebKit. It must still run in at least one project.
	required := run.projects
	if len(required) == 0 {
		required = []string{""}
	}
	for _, spec := range sortedSet(run.specs) {
		target := parseTarget(spec)
		for _, project := range required {
			if s.executed.includes(target, project) {
				continue
			}
			label := spec
			if project != "" {
				label = "[" + project + "] " + label
			}
			s.failures = append(s.failures, failure{
				Title:  label + ": no test ran",
				Detail: "Check the file, line and project. Skipped tests do not count as executed.",
			})
			s.ruling.incomplete = true
		}
	}
}
