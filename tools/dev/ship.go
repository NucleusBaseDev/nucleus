package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func cmdShip(args []string, out io.Writer) error {
	fs := newFlags("ship", "ship [--pr] [--all] [--footer LINE] [--skip e2e] [--title T]", out)
	pr := fs.Bool("pr", false, "push the branch and open a pull request instead of pushing to main")
	all := fs.Bool("all", false, "run every gate, whatever changed")
	skip := fs.String("skip", "", "gates to leave out of the check (only when the owner agreed)")
	title := fs.String("title", "", "pull request title (default: the last commit's subject)")
	footer := fs.String("footer", "", "line to end the pull request description with (each agent's attribution)")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if err := githubAccount(); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if _, err := pickGates("", *skip); err != nil {
		return err
	}
	// The gates are planned after the rebase, against the new origin/main.
	check := func() error {
		gates, tasks, err := planCheck(root, *all, "", *skip, out)
		if err != nil {
			return err
		}
		return runCheck(root, tasks, checkOptions{
			gates: gates, tail: 30, logDir: filepath.Join(root, "test-results", "dev"),
		}, out)
	}
	return ship(root, shipOptions{pr: *pr, title: *title, footer: *footer}, check, out)
}

type shipOptions struct {
	pr     bool
	title  string
	footer string
}

// ship rebases the current branch on origin/main, runs check, then pushes.
// It refuses, changing nothing, when the tree is dirty, when main is pushed
// from another branch, or when the rebase conflicts (the rebase is aborted).
func ship(root string, o shipOptions, check func() error, out io.Writer) error {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }

	status, err := git("status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("%w: uncommitted changes; commit them first:\n%s", errStopped, status)
	}
	branch, err := git("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch == "HEAD" {
		return fmt.Errorf("%w: detached HEAD; check out a branch", errStopped)
	}
	if !o.pr && branch != "main" {
		return fmt.Errorf("%w: on branch %s; ship to main from main, or use --pr", errStopped, branch)
	}
	if o.pr && branch == "main" {
		return fmt.Errorf("%w: --pr needs a feature branch, not main", errStopped)
	}

	fmt.Fprintln(out, "==> fetching origin")
	if _, err := git("fetch", "--quiet", "origin", "main"); err != nil {
		return err
	}
	fmt.Fprintln(out, "==> rebasing on origin/main")
	if _, err := git("rebase", "--quiet", "origin/main"); err != nil {
		conflicts, _ := git("diff", "--name-only", "--diff-filter=U")
		if _, aerr := git("rebase", "--abort"); aerr != nil {
			return fmt.Errorf("rebase failed and could not be aborted; run git rebase --abort: %v", aerr)
		}
		if conflicts == "" {
			return fmt.Errorf("%w: rebase on origin/main failed and was aborted: %v", errStopped, err)
		}
		return fmt.Errorf("%w: rebase on origin/main conflicts in:\n%s\nnothing was changed", errStopped, conflicts)
	}
	ahead, err := git("rev-list", "--count", "origin/main..HEAD")
	if err != nil {
		return err
	}
	if ahead == "0" {
		return fmt.Errorf("%w: nothing to ship: HEAD is already on origin/main", errStopped)
	}

	fmt.Fprintln(out, "==> checking")
	if err := check(); err != nil {
		return fmt.Errorf("check failed, nothing pushed: %w", err)
	}

	if !o.pr {
		fmt.Fprintf(out, "==> pushing %s commit(s) to origin/main\n", ahead)
		if _, err := git("push", "--quiet", "origin", "HEAD:main"); err != nil {
			return err
		}
		head, _ := git("rev-parse", "--short", "HEAD")
		fmt.Fprintf(out, "shipped: %s on main\n", head)
		return nil
	}

	fmt.Fprintf(out, "==> pushing branch %s\n", branch)
	if _, err := git("push", "--quiet", "--force-with-lease", "-u", "origin", branch); err != nil {
		return err
	}
	if existing, err := output(root, "gh", "pr", "view", branch, "--json", "url", "--jq", ".url"); err == nil && existing != "" {
		fmt.Fprintf(out, "shipped: updated %s\n", existing)
		return nil
	}
	title := o.title
	if title == "" {
		if title, err = git("log", "-1", "--format=%s"); err != nil {
			return err
		}
	}
	body, err := git("log", "--format=- %s", "origin/main..HEAD")
	if err != nil {
		return err
	}
	if o.footer != "" {
		body += "\n\n" + o.footer
	}
	url, err := output(root, "gh", "pr", "create", "--base", "main", "--head", branch, "--title", title, "--body", strings.TrimSpace(body))
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "shipped: %s\n", lastLine(url))
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
