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
	id := identify(names, host, branch)
	fmt.Fprintf(out, "attribution: %s\n%s", id.attribution, id.claimLines())
	return nil
}

// identity is how an agent names itself: the attribution line (no "@", so
// GitHub notifies nobody), and the agent and place of its claims in Nucleus.
type identity struct{ attribution, agent, place string }

func identify(names [2]string, host, branch string) identity {
	host, _, _ = strings.Cut(host, ".")
	return identity{names[0] + ":" + host, names[1] + " on " + host, branch}
}

// claimLines prints what issue_claim takes, and the claimant that dev parallel
// and dev worktree done compare claims with.
func (id identity) claimLines() string {
	return fmt.Sprintf("agent: %s\nplace: %s\nclaimant: %s, %s\n", id.agent, id.place, id.agent, id.place)
}
