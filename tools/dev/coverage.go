package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

// Coverage runs the Go and web tests once, measures the statements they
// cover, and fails when a side drops below the value recorded in
// .coverage.json. The recorded values are raised by hand, in the change that
// earns it, so a drop is always somebody's decision.

// coverageFile holds the recorded values.
const coverageFile = ".coverage.json"

type coverageFloors struct {
	Tolerance float64 `json:"tolerance"` // percentage points a side may drop: rounding, and code only some runs reach
	Go        float64 `json:"go"`
	Web       float64 `json:"web"`
}

// coverageSide is one half of the code: how to measure it and what it must reach.
type coverageSide struct {
	name    string
	measure func(root string, out io.Writer) (float64, error)
	floor   func(coverageFloors) float64
}

var coverageSides = []coverageSide{
	{"go", goCoverage, func(f coverageFloors) float64 { return f.Go }},
	{"web", webCoverage, func(f coverageFloors) float64 { return f.Web }},
}

func cmdCoverage(args []string, out io.Writer) error {
	fs := newFlags("coverage", "coverage [go] [web]", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	for _, name := range fs.Args() {
		if !slices.ContainsFunc(coverageSides, func(s coverageSide) bool { return s.name == name }) {
			return usageError{fmt.Sprintf("unknown side %q: go or web", name)}
		}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return checkCoverage(root, fs.Args(), out)
}

// checkCoverage checks the named sides, or both. A failure on one side doesn't
// hide the other's.
func checkCoverage(root string, only []string, out io.Writer) error {
	floors, err := readFloors(root)
	if err != nil {
		return err
	}
	var errs []error
	for _, s := range coverageSides {
		if len(only) > 0 && !slices.Contains(only, s.name) {
			continue
		}
		got, err := s.measure(root, out)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s tests: %w", s.name, err))
			continue
		}
		line, err := compareCoverage(s.name, got, s.floor(floors), floors.Tolerance)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fmt.Fprintln(out, line)
	}
	return errors.Join(errs...)
}

func readFloors(root string) (coverageFloors, error) {
	var f coverageFloors
	raw, err := os.ReadFile(filepath.Join(root, coverageFile))
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, fmt.Errorf("%s: %w", coverageFile, err)
	}
	if f.Go <= 0 || f.Web <= 0 || f.Tolerance < 0 {
		return f, fmt.Errorf("%s: go and web need a recorded value, and tolerance can't be negative", coverageFile)
	}
	return f, nil
}

// compareCoverage refuses a value more than tolerance points under the floor.
func compareCoverage(name string, got, floor, tolerance float64) (string, error) {
	// Percentages with one decimal aren't exact in binary: 86.5 is not
	// below 86.7 - 0.2.
	const rounding = 1e-9
	if got < floor-tolerance-rounding {
		return "", fmt.Errorf("%s coverage %.1f%% is below the recorded %.1f%% (tolerance %.1f): test the new code, or ask the owner before lowering %s",
			name, got, floor, tolerance, coverageFile)
	}
	line := fmt.Sprintf("coverage: %s %.1f%% (recorded %.1f%%)", name, got, floor)
	if got > floor+tolerance+rounding {
		line += fmt.Sprintf(": raise it in %s", coverageFile)
	}
	return line, nil
}

// goCoverage counts the app's own packages, whichever package's test reached
// them. The dev tool has its own tests and isn't part of the app.
func goCoverage(root string, out io.Writer) (float64, error) {
	dir := filepath.Join(root, "test-results", "dev")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	profile := filepath.Join(dir, "coverage.out")
	run := step{name: "go", args: []string{"test", "-coverpkg=./cmd/...,./internal/...", "-coverprofile=" + profile, "./cmd/...", "./internal/..."}, env: []string{"CGO_ENABLED=0"}}
	if err := run.exec(root, out); err != nil {
		return 0, err
	}
	table, err := output(root, "go", "tool", "cover", "-func="+profile)
	if err != nil {
		return 0, err
	}
	return parseGoTotal(table)
}

// goTotal is the last line of go tool cover -func.
var goTotal = regexp.MustCompile(`(?m)^total:\s+\(statements\)\s+([\d.]+)%\s*$`)

func parseGoTotal(table string) (float64, error) {
	m := goTotal.FindStringSubmatch(table)
	if m == nil {
		return 0, errors.New("go tool cover printed no total")
	}
	return strconv.ParseFloat(m[1], 64)
}

// webCoverage reads the summary that web/vitest.config.ts asks Vitest for.
func webCoverage(root string, out io.Writer) (float64, error) {
	if err := webDeps(root, out); err != nil {
		return 0, err
	}
	if err := storyBrowser(root, out); err != nil {
		return 0, err
	}
	// Vitest leaves the last summary in place when it stops early.
	summary := filepath.Join(root, "test-results", "coverage", "coverage-summary.json")
	if err := os.Remove(summary); err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, err
	}
	if err := (step{dir: "web", name: "npx", args: []string{"vitest", "run", "--coverage"}}).exec(root, out); err != nil {
		return 0, err
	}
	raw, err := os.ReadFile(summary)
	if err != nil {
		return 0, err
	}
	return parseWebTotal(raw)
}

func parseWebTotal(raw []byte) (float64, error) {
	var report struct {
		Total struct {
			Statements struct {
				Total int     `json:"total"`
				Pct   float64 `json:"pct"`
			} `json:"statements"`
		} `json:"total"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return 0, fmt.Errorf("coverage summary from Vitest: %w", err)
	}
	if report.Total.Statements.Total == 0 {
		return 0, errors.New("the coverage summary from Vitest counts no statements")
	}
	return report.Total.Statements.Pct, nil
}
