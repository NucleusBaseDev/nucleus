package main

import (
	"bytes"
	"strings"
	"testing"
)

// The check of this repository needs web/node_modules, which the dev tool's CI
// job doesn't install: make lint runs it. tools/licences tests the rest.
func TestLicencesNeedsTheRepository(t *testing.T) {
	for _, check := range []bool{true, false} {
		if err := licenceNotices(t.TempDir(), check, &bytes.Buffer{}); err == nil {
			t.Errorf("check %v passed in an empty folder", check)
		}
	}
}

func TestLintChecksLicences(t *testing.T) {
	for _, task := range gateTasks("linux", &bytes.Buffer{})["lint"] {
		if strings.Contains(task.label, "licences --check") {
			return
		}
	}
	t.Error("the lint gate doesn't check the licences")
}
