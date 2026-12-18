package main

import (
	"bytes"
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillPage(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"nucleus-run", "nucleus-fix"} {
		writeFile(t, filepath.Join(root, skillSource, name, "SKILL.md"), "---\r\nname: "+name+"\r\n---\r\n# "+name+"\r\n\r\n**Review first** · nucleus-triage\r\n")
	}
	writeFile(t, filepath.Join(root, agentSource, "nucleus-triage.md"), "---\nname: nucleus-triage\ndescription: Diagnose\nclaude-model: sonnet\nclaude-effort: medium\ncodex-model: example\ncodex-effort: low\n---\n")
	var out bytes.Buffer
	if err := writeSkillPage(root, "nucleus-run", &out); err != nil {
		t.Fatal(err)
	}
	encoded, ok := strings.CutPrefix(out.String(), ":::html{base64=")
	if !ok {
		t.Fatal("missing HTML directive")
	}
	encoded, ok = strings.CutSuffix(encoded, "}\n:::\n")
	if !ok {
		t.Fatal("missing closing directive")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1>nucleus-run</h1>", "<h1>nucleus-fix</h1>", "<strong>Review first</strong>", "sonnet · medium", "example · low"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(string(data), "name: nucleus-") {
		t.Error("front matter leaked")
	}
}

func TestSkillPageRejectsPath(t *testing.T) {
	if err := cmdSkillPage([]string{"nucleus-../../other"}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted a path")
	}
}
