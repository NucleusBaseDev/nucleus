package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

func cmdSkillPage(args []string, out io.Writer) error {
	fs := newFlags("skill-page", "skill-page nucleus-<skill>", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 1 || !strings.HasPrefix(fs.Arg(0), skillPrefix) || strings.ContainsAny(fs.Arg(0), "/\\:") {
		return usageError{"give one nucleus-* skill name"}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return writeSkillPage(root, fs.Arg(0), out)
}

const skillPageHeader = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<style>
:root{color-scheme:light dark}
body{font:15px/1.55 system-ui,sans-serif;max-width:72ch;margin:auto;padding:1rem;overflow-wrap:anywhere}
h1,h2{line-height:1.25}h1{font-size:1.6rem}h2{font-size:1.2rem;margin-top:1.8rem}
table{border-collapse:collapse;width:100%}th,td{text-align:left;vertical-align:top;padding:.45rem;border-bottom:1px solid #8886}
code,pre{background:#8882;border-radius:4px;padding:.1em .25em}pre{white-space:pre-wrap}pre code{background:none}
li+li{margin-top:.45rem}ul,ol{padding-left:1.5rem}summary{cursor:pointer;font-weight:bold}
</style></head><body>
`

func skillBody(root, name string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, skillSource, name, "SKILL.md"))
	if err != nil {
		return "", err
	}
	source := strings.ReplaceAll(string(data), "\r\n", "\n")
	head, body, ok := strings.Cut(source, "\n---\n")
	if !ok || !strings.HasPrefix(head, "---\n") || strings.TrimSpace(body) == "" {
		return "", fmt.Errorf("%s: expected front matter and skill instructions", name)
	}
	return body, nil
}

// Render the actual instructions so changes to steps and role assignments
// appear on the next regeneration without maintaining a parallel summary.
func writeSkillPage(root, name string, out io.Writer) error {
	body, err := skillBody(root, name)
	if err != nil {
		return err
	}
	roles, err := readAgentRoles(filepath.Join(root, agentSource))
	if err != nil {
		return err
	}
	md := goldmark.New(goldmark.WithExtensions(extension.Table))
	var page bytes.Buffer
	page.WriteString(skillPageHeader)
	if err := md.Convert([]byte(body), &page); err != nil {
		return err
	}
	if name == "nucleus-run" {
		fix, err := skillBody(root, "nucleus-fix")
		if err != nil {
			return err
		}
		page.WriteString("<details><summary>Step 2 · Full fix workflow</summary>\n")
		if err := md.Convert([]byte(fix), &page); err != nil {
			return err
		}
		page.WriteString("</details>\n")
		body += fix
	}
	table := false
	for _, role := range slices.Sorted(maps.Keys(roles)) {
		if !strings.Contains(body, role) {
			continue
		}
		if !table {
			page.WriteString("<h2>Delegated roles</h2><table><thead><tr><th>Role</th><th>Claude Code</th><th>Codex</th></tr></thead><tbody>")
			table = true
		}
		fields := roles[role].fields
		fmt.Fprintf(&page, "<tr><td>%s</td><td>%s · %s</td><td>%s · %s</td></tr>",
			html.EscapeString(role), fields["claude-model"], fields["claude-effort"], fields["codex-model"], fields["codex-effort"])
	}
	if table {
		page.WriteString("</tbody></table>")
	}
	page.WriteString("</body></html>")
	_, err = fmt.Fprintf(out, ":::html{base64=%s}\n:::\n", base64.StdEncoding.EncodeToString(page.Bytes()))
	return err
}
