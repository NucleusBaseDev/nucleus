package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestLicences(t *testing.T) {
	saved := licenceText
	t.Cleanup(func() { licenceText = saved })
	text, readErr := "Nucleus: licences\n", error(nil)
	licenceText = func() ([]byte, error) { return []byte(text), readErr }

	var out, errOut bytes.Buffer
	if code := run([]string{"licences"}, &out, &errOut); code != 0 || out.String() != text || errOut.Len() > 0 {
		t.Errorf("licences: code %d out %q err %q", code, out.String(), errOut.String())
	}
	out.Reset()
	if code := run([]string{"licences", "extra"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "unexpected arguments") {
		t.Errorf("with an argument: code %d err %q", code, errOut.String())
	}
	errOut.Reset()
	readErr = errors.New("not in this binary")
	if code := run([]string{"licences"}, &out, &errOut); code != 1 || out.Len() > 0 || !strings.Contains(errOut.String(), "not in this binary") {
		t.Errorf("without the notices: code %d out %q err %q", code, out.String(), errOut.String())
	}
}
