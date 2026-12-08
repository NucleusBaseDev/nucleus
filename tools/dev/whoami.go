package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// agents maps the --agent value to the attribution prefix and the name used
// in claims. Cursor joins with AIO-7.
var agents = map[string][2]string{
	"claude": {"Claude", "Claude Code"},
	"codex":  {"Codex", "Codex"},
	"cursor": {"Cursor", "Cursor"},
}

func cmdWhoami(args []string, out io.Writer) error {
	fs := newFlags("whoami", "whoami --agent claude|codex|cursor", out)
	agent := fs.String("agent", "", "the agent running the tool: claude, codex or cursor")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	names, ok := agents[strings.ToLower(*agent)]
	if !ok {
		return usageError{"--agent must be claude, codex or cursor"}
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	branch := "main"
	if root, err := repoRoot(); err == nil {
		if b, err := output(root, "git", "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
			branch = b
		}
	}
	a, c := identity(names, host, branch)
	fmt.Fprintf(out, "attribution: %s\nclaimant: %s\n", a, c)
	return nil
}

// identity is the attribution line (no "@", so GitHub notifies nobody) and
// the claimant text, from the short host name.
func identity(names [2]string, host, branch string) (attribution, claimant string) {
	host, _, _ = strings.Cut(host, ".")
	return names[0] + ":" + host, fmt.Sprintf("%s on %s, %s", names[1], host, branch)
}
