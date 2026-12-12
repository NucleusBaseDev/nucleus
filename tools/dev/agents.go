package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The Nucleus subagent roles live once in .agents/agents/nucleus-<role>.md:
// front matter with the description and a model and reasoning level per
// client, then the role's instructions. Claude Code reads .claude/agents/*.md
// and Codex reads .codex/agents/*.toml, so the tool writes both from it.
const agentSource = ".agents/agents"

// agentKeys are the front-matter keys every role must set.
var agentKeys = []string{"name", "description", "claude-model", "claude-effort", "codex-model", "codex-effort"}

var (
	claudeEfforts = []string{"low", "medium", "high", "xhigh", "max"}
	// Codex Max and Ultra are left out on purpose: Ultra starts its own
	// subagents (KB "09 Model and effort guide").
	codexEfforts = []string{"low", "medium", "high", "xhigh"}
)

type agentRole struct {
	fields map[string]string
	body   string
}

// agentTarget renders a role in one client's format.
type agentTarget struct {
	dir    string
	ext    string
	render func(src string, r agentRole) []byte
}

var agentTargets = []agentTarget{
	{dir: ".claude/agents", ext: ".md", render: renderClaudeAgent},
	{dir: ".codex/agents", ext: ".toml", render: renderCodexAgent},
}

// syncAgents makes each target's nucleus-* role files equal to what the
// sources render to, and removes nucleus-* role files with no source. Other
// files in the target folders are left alone.
func syncAgents(root string, check bool, out io.Writer) error {
	roles, err := readAgentRoles(filepath.Join(root, filepath.FromSlash(agentSource)))
	if err != nil {
		return err
	}
	var drift []string
	files := 0
	for _, t := range agentTargets {
		want := map[string][]byte{}
		for name, r := range roles {
			want[name+t.ext] = t.render(agentSource+"/"+name+".md", r)
		}
		files += len(want)
		dst := filepath.Join(root, filepath.FromSlash(t.dir))
		have, err := roleFiles(dst, t.ext)
		if err != nil {
			return err
		}
		for _, rel := range sortedKeys(want) {
			if b, ok := have[rel]; ok && bytes.Equal(b, want[rel]) {
				continue
			}
			drift = append(drift, t.dir+"/"+rel)
			if !check {
				if err := os.MkdirAll(dst, 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(filepath.Join(dst, rel), want[rel], 0o644); err != nil {
					return err
				}
			}
		}
		for _, rel := range sortedKeys(have) {
			if _, ok := want[rel]; ok {
				continue
			}
			drift = append(drift, t.dir+"/"+rel+" (not in "+agentSource+")")
			if !check {
				if err := os.Remove(filepath.Join(dst, rel)); err != nil {
					return err
				}
			}
		}
	}
	switch {
	case len(drift) == 0:
		fmt.Fprintf(out, "agents: in step (%d roles, %d files)\n", len(roles), files)
		return nil
	case check:
		for _, d := range drift {
			fmt.Fprintln(out, "differs: "+d)
		}
		return fmt.Errorf("%d agent file(s) out of step; run dev sync-skills", len(drift))
	default:
		fmt.Fprintf(out, "agents: updated %d file(s)\n", len(drift))
		return nil
	}
}

// readAgentRoles parses every nucleus-*.md in dir. A missing dir has no roles.
func readAgentRoles(dir string) (map[string]agentRole, error) {
	roles := map[string]agentRole{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return roles, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		if e.IsDir() || !ok || !strings.HasPrefix(name, skillPrefix) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		r, err := parseAgentRole(name, b)
		if err != nil {
			return nil, fmt.Errorf("%s/%s: %w", agentSource, e.Name(), err)
		}
		roles[name] = r
	}
	return roles, nil
}

// parseAgentRole reads "---", one "key: value" per line, "---", then the
// instructions. The name must match the file name.
func parseAgentRole(name string, b []byte) (agentRole, error) {
	// A trailing newline lets a file that ends at the closing --- parse.
	text := strings.ReplaceAll(string(b), "\r\n", "\n") + "\n"
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return agentRole{}, fmt.Errorf("missing front matter")
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return agentRole{}, fmt.Errorf("front matter not closed with ---")
	}
	r := agentRole{fields: map[string]string{}, body: strings.TrimSpace(body) + "\n"}
	for _, line := range strings.Split(head, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || !slices.Contains(agentKeys, k) {
			return agentRole{}, fmt.Errorf("unknown front-matter line %q (keys: %s)", line, strings.Join(agentKeys, ", "))
		}
		r.fields[k] = v
	}
	for _, k := range agentKeys {
		if r.fields[k] == "" {
			return agentRole{}, fmt.Errorf("%s is missing", k)
		}
	}
	if r.fields["name"] != name {
		return agentRole{}, fmt.Errorf("name %q differs from the file name %q", r.fields["name"], name)
	}
	if !slices.Contains(claudeEfforts, r.fields["claude-effort"]) {
		return agentRole{}, fmt.Errorf("claude-effort %q: use one of %s", r.fields["claude-effort"], strings.Join(claudeEfforts, ", "))
	}
	if !slices.Contains(codexEfforts, r.fields["codex-effort"]) {
		return agentRole{}, fmt.Errorf("codex-effort %q: use one of %s", r.fields["codex-effort"], strings.Join(codexEfforts, ", "))
	}
	// The description is written in double quotes into YAML and TOML, which
	// then need no escaping; models are bare words.
	if strings.ContainsAny(r.fields["description"], "\"\\") {
		return agentRole{}, fmt.Errorf("description: no double quotes or backslashes")
	}
	for _, k := range []string{"claude-model", "codex-model"} {
		if strings.Trim(r.fields[k], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_") != "" {
			return agentRole{}, fmt.Errorf("%s %q: use letters, digits, . - _", k, r.fields[k])
		}
	}
	if strings.Contains(r.body, "'''") {
		return agentRole{}, fmt.Errorf("instructions must not contain '''")
	}
	return r, nil
}

func renderClaudeAgent(src string, r agentRole) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %q\nmodel: %s\neffort: %s\n---\n\n",
		r.fields["name"], r.fields["description"], r.fields["claude-model"], r.fields["claude-effort"])
	fmt.Fprintf(&b, "<!-- Written by dev sync-skills from %s; edit that file. -->\n\n%s", src, r.body)
	return []byte(b.String())
}

// renderCodexAgent writes a Codex role file. The instructions go in a TOML
// multi-line literal string, so they need no escaping.
func renderCodexAgent(src string, r agentRole) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by dev sync-skills from %s; edit that file.\n", src)
	fmt.Fprintf(&b, "name = %q\ndescription = %q\nmodel = %q\nmodel_reasoning_effort = %q\n",
		r.fields["name"], r.fields["description"], r.fields["codex-model"], r.fields["codex-effort"])
	fmt.Fprintf(&b, "developer_instructions = '''\n%s'''\n", r.body)
	return []byte(b.String())
}

// roleFiles reads dir/nucleus-*<ext>, keyed by file name, line endings as LF.
func roleFiles(dir, ext string) (map[string][]byte, error) {
	files := map[string][]byte{}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return files, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), skillPrefix) || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		files[e.Name()] = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	}
	return files, nil
}
