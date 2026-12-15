//go:build windows

package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestControlUnsupportedOnWindows: unlock-signin says it isn't supported
// rather than failing obscurely, and serve's control start reports the same.
func TestControlUnsupportedOnWindows(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", t.TempDir(), "root"}, &out, &errOut); code != 1 {
		t.Fatalf("unlock-signin exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "not supported on Windows") {
		t.Fatalf("unlock-signin stderr = %q, want a not-supported message", errOut.String())
	}
	if c, err := startControl(t.TempDir(), nil, nil, nil); c != nil || err == nil {
		t.Fatalf("startControl = %v, %v; want unsupported", c, err)
	}
}
