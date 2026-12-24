package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

func TestSkillPage(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"nucleus-run", "nucleus-fix"} {
		writeFile(t, filepath.Join(root, skillSource, name, "SKILL.md"), "---\r\nname: "+name+"\r\n---\r\n# "+name+"\r\n\r\n**Review first** · nucleus-triage\r\n\r\n```\r\n:::html\r\n:::\r\n```\r\n")
	}
	writeFile(t, filepath.Join(root, agentSource, "nucleus-triage.md"), "---\nname: nucleus-triage\ndescription: Diagnose\nclaude-model: sonnet\nclaude-effort: medium\ncodex-model: example\ncodex-effort: low\n---\n")
	var out bytes.Buffer
	if err := writeSkillPage(root, "nucleus-run", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "::::html\n<!doctype html>") {
		t.Fatalf("not a readable HTML block: %.80q", out.String())
	}
	// The server reads the output as one block, whose HTML writes the same output.
	d, warnings, err := doc.ConvertWithWarnings(nil, out.String(), nil)
	if err != nil || len(warnings) > 0 {
		t.Fatalf("warnings %v, error %v", warnings, err)
	}
	if len(d.Content) != 1 || d.Content[0].Type != doc.TypeHTMLBlock {
		t.Fatalf("content = %+v", d.Content)
	}
	data := d.Content[0].Content[0].Text
	if doc.HTMLMarkdown(data)+"\n" != out.String() {
		t.Error("the HTML changed")
	}
	for _, want := range []string{"<h1>nucleus-run</h1>", "<h1>nucleus-fix</h1>", "<strong>Review first</strong>", "sonnet · medium", "example · low"} {
		if !strings.Contains(data, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(data, "name: nucleus-") {
		t.Error("front matter leaked")
	}
}

func TestSkillPageRejectsPath(t *testing.T) {
	if err := cmdSkillPage([]string{"nucleus-../../other"}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted a path")
	}
}
