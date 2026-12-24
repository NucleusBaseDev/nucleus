package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareCoverage(t *testing.T) {
	for name, c := range map[string]struct {
		got, floor float64
		refused    bool
		raise      bool
	}{
		"same":                 {86.7, 86.7, false, false},
		"at the tolerance":     {86.5, 86.7, false, false},
		"below the tolerance":  {86.4, 86.7, true, false},
		"a little better":      {86.9, 86.7, false, false},
		"better, worth saving": {87.4, 86.7, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			line, err := compareCoverage("go", c.got, c.floor, 0.2)
			if (err != nil) != c.refused {
				t.Fatalf("err = %v, want refused %v", err, c.refused)
			}
			if strings.Contains(line, "raise it") != c.raise {
				t.Errorf("line = %q, want raise %v", line, c.raise)
			}
		})
	}
}

func TestParseCoverageTotals(t *testing.T) {
	got, err := parseGoTotal("nucleus/internal/kb/kb.go:10:\tNew\t100.0%\ntotal:\t\t\t(statements)\t86.7%")
	if err != nil || got != 86.7 {
		t.Errorf("go = %v, %v", got, err)
	}
	if _, err := parseGoTotal("nucleus/internal/kb/kb.go:10:\tNew\t100.0%"); err == nil {
		t.Error("a table without a total was accepted")
	}
	got, err = parseWebTotal([]byte(`{"total":{"lines":{"total":9,"pct":50},"statements":{"total":10,"covered":7,"pct":70.12}},"src/a.ts":{}}`))
	if err != nil || got != 70.12 {
		t.Errorf("web = %v, %v", got, err)
	}
	for _, bad := range []string{`{`, `{}`, `{"total":{"statements":{"total":0,"pct":"Unknown"}}}`} {
		if _, err := parseWebTotal([]byte(bad)); err == nil {
			t.Errorf("summary %s was accepted", bad)
		}
	}
}

// A side that fails doesn't hide the other's result, and naming a side runs
// only that one.
func TestCoverageSides(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, coverageFile), `{"tolerance": 0.2, "go": 80, "web": 60}`)
	old := coverageSides
	t.Cleanup(func() { coverageSides = old })
	coverageSides = []coverageSide{
		{"go", func(string, io.Writer) (float64, error) { return 0, errors.New("exit status 1") }, old[0].floor},
		{"web", func(string, io.Writer) (float64, error) { return 55, nil }, old[1].floor},
	}
	err := checkCoverage(root, nil, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "go tests: exit status 1") || !strings.Contains(err.Error(), "web coverage 55.0% is below the recorded 60.0%") {
		t.Errorf("both sides: %v", err)
	}
	coverageSides[1].measure = func(string, io.Writer) (float64, error) { return 60, nil }
	var out bytes.Buffer
	if err := checkCoverage(root, []string{"web"}, &out); err != nil || out.String() != "coverage: web 60.0% (recorded 60.0%)\n" {
		t.Errorf("web only: %v, %q", err, out.String())
	}
}

func TestReadFloors(t *testing.T) {
	for name, body := range map[string]string{
		"no web value":       `{"tolerance": 0.2, "go": 80}`,
		"negative tolerance": `{"tolerance": -1, "go": 80, "web": 60}`,
		"not JSON":           `go: 80`,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, coverageFile), body)
			if f, err := readFloors(root); err == nil {
				t.Errorf("accepted as %+v", f)
			}
		})
	}
	if f, err := readFloors(filepath.Join("..", "..")); err != nil {
		t.Errorf("the repository's own file: %+v, %v", f, err)
	}
}

func TestCoverageRefusesAnUnknownSide(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := run([]string{"coverage", "rust"}, &out, &errOut); got != 2 {
		t.Errorf("exit %d: %s", got, errOut.String())
	}
}
