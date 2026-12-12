package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const triageRole = `---
name: nucleus-triage
description: Diagnose a failing gate and return the cause and a fix plan
claude-model: opus
claude-effort: high
codex-model: gpt-6.3-astra
codex-effort: high
---

Read the failures with dev log.
`

func TestSyncAgents(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".agents/agents/nucleus-triage.md"), triageRole)
	writeFile(t, filepath.Join(root, ".claude/agents/nucleus-old.md"), "stale\n")
	writeFile(t, filepath.Join(root, ".claude/agents/mine.md"), "someone else's\n")

	var out bytes.Buffer
	if err := syncAgents(root, true, &out); err == nil {
		t.Fatal("check: want drift")
	}
	for _, want := range []string{
		"differs: .claude/agents/nucleus-triage.md",
		"differs: .codex/agents/nucleus-triage.toml",
		"differs: .claude/agents/nucleus-old.md (not in .agents/agents)",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("check output lacks %q:\n%s", want, out.String())
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".codex")); !os.IsNotExist(err) {
		t.Error("check changed the target")
	}

	out.Reset()
	if err := syncAgents(root, false, &out); err != nil {
		t.Fatal(err)
	}
	claude, _ := os.ReadFile(filepath.Join(root, ".claude/agents/nucleus-triage.md"))
	wantClaude := "---\nname: nucleus-triage\ndescription: \"Diagnose a failing gate and return the cause and a fix plan\"\nmodel: opus\neffort: high\n---\n\n" +
		"<!-- Written by dev sync-skills from .agents/agents/nucleus-triage.md; edit that file. -->\n\nRead the failures with dev log.\n"
	if string(claude) != wantClaude {
		t.Errorf("Claude file:\n%s", claude)
	}
	codex, _ := os.ReadFile(filepath.Join(root, ".codex/agents/nucleus-triage.toml"))
	wantCodex := "# Written by dev sync-skills from .agents/agents/nucleus-triage.md; edit that file.\n" +
		"name = \"nucleus-triage\"\ndescription = \"Diagnose a failing gate and return the cause and a fix plan\"\n" +
		"model = \"gpt-6.3-astra\"\nmodel_reasoning_effort = \"high\"\n" +
		"developer_instructions = '''\nRead the failures with dev log.\n'''\n"
	if string(codex) != wantCodex {
		t.Errorf("Codex file:\n%s", codex)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/agents/nucleus-old.md")); !os.IsNotExist(err) {
		t.Error("the stale role is still there")
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".claude/agents/mine.md")); string(b) != "someone else's\n" {
		t.Error("a non-Nucleus agent was changed")
	}

	// CRLF in a copy (a Windows checkout) is still in step.
	writeFile(t, filepath.Join(root, ".codex/agents/nucleus-triage.toml"), strings.ReplaceAll(wantCodex, "\n", "\r\n"))
	out.Reset()
	if err := syncAgents(root, true, &out); err != nil || out.String() != "agents: in step (1 roles, 2 files)\n" {
		t.Errorf("after sync: %q, %v", out.String(), err)
	}
}

func TestParseAgentRoleAccepts(t *testing.T) {
	want, err := parseAgentRole("nucleus-triage", []byte(triageRole))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"CRLF source":         strings.ReplaceAll(triageRole, "\n", "\r\n"),
		"no trailing newline": strings.TrimSuffix(triageRole, "\n"),
	} {
		got, err := parseAgentRole("nucleus-triage", []byte(text))
		if err != nil || string(renderClaudeAgent("s", got)) != string(renderClaudeAgent("s", want)) ||
			string(renderCodexAgent("s", got)) != string(renderCodexAgent("s", want)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// YAML specials in the description are safe inside its quotes.
	r, err := parseAgentRole("nucleus-triage", []byte(strings.Replace(triageRole, "Diagnose", "[x]: # Diagnose", 1)))
	if err != nil || !strings.Contains(string(renderClaudeAgent("s", r)), "description: \"[x]: # Diagnose") {
		t.Errorf("description with YAML specials: %v", err)
	}
	head, _, _ := strings.Cut(triageRole, "\n---\n")
	empty, err := parseAgentRole("nucleus-triage", []byte(head+"\n---"))
	if err != nil || empty.body != "\n" {
		t.Errorf("empty body at end of file: %q, %v", empty.body, err)
	}
}

func TestParseAgentRoleRefuses(t *testing.T) {
	for name, tc := range map[string]struct{ from, to, want string }{
		"no front matter": {"---\nname", "name", "missing front matter"},
		"unknown key":     {"codex-effort: high\n", "codex-effort: high\ntools: Read\n", "unknown front-matter line"},
		"missing key":     {"codex-model: gpt-6.3-astra\n", "", "codex-model is missing"},
		"wrong name":      {"name: nucleus-triage", "name: nucleus-other", "differs from the file name"},
		"codex ultra":     {"codex-effort: high", "codex-effort: ultra", "codex-effort \"ultra\""},
		"claude effort":   {"claude-effort: high", "claude-effort: huge", "claude-effort \"huge\""},
		"quote":           {"return the cause", "return \"the\" cause", "description"},
		"model word":      {"claude-model: opus", "claude-model: opus: big", "claude-model \"opus: big\""},
		"toml quotes":     {"Read the failures", "Read ''' the failures", "'''"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseAgentRole("nucleus-triage", []byte(strings.Replace(triageRole, tc.from, tc.to, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
