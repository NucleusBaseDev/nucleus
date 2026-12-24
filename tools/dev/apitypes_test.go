package main

import (
	"bytes"
	"strings"
	"testing"
)

// The committed file is what the Go structs give; make lint checks the same.
func TestAPITypesUpToDate(t *testing.T) {
	var out bytes.Buffer
	if err := apiTypes(repoDir, true, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "web/src/data/api.gen.ts is up to date") {
		t.Errorf("output = %q", out.String())
	}
}

func TestAPITypesNeedsTheRepository(t *testing.T) {
	for _, check := range []bool{true, false} {
		if err := apiTypes(t.TempDir(), check, &bytes.Buffer{}); err == nil {
			t.Errorf("check %v passed in an empty folder", check)
		}
	}
}
