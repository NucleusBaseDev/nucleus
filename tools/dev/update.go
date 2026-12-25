package main

import (
	"fmt"
	"io"
	"strings"
)

// dev update (AIO-29): bring the current branch up to date with origin/main
// before running the gates, so a stale branch doesn't fail on what main
// already fixed. It fetches and rebases, like dev ship's first steps, and
// never pushes, deploys or opens a pull request. A conflict aborts the
// rebase, leaving the checkout as it was, and lists the files (exit 3).

func cmdUpdate(args []string, out io.Writer) error {
	fs := newFlags("update", "update", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 0 {
		return usageError{"update takes no arguments"}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return update(root, out)
}

func update(root string, out io.Writer) error {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }

	branch, err := git("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch == "HEAD" {
		return fmt.Errorf("%w: detached HEAD; check out a branch (a rebase stopped part way leaves one: git rebase --continue or git rebase --abort)", errStopped)
	}
	status, err := git("status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("%w: uncommitted changes; commit or stash them first, nothing was changed:\n%s", errStopped, status)
	}
	fmt.Fprintln(out, "==> fetching origin")
	if _, err := git("fetch", "--quiet", "origin", "refs/heads/main:refs/remotes/origin/main"); err != nil {
		return err
	}
	behind, err := git("rev-list", "--count", "HEAD..origin/main")
	if err != nil {
		return err
	}
	main, _ := git("rev-parse", "--short", "origin/main")
	if behind == "0" {
		fmt.Fprintf(out, "up to date: %s already contains origin/main (%s)\n", branch, main)
		return nil
	}
	fmt.Fprintf(out, "==> rebasing %s on origin/main (%s new commit(s))\n", branch, behind)
	if err := rebaseOnto(root, git, "origin/main"); err != nil {
		if strings.Contains(err.Error(), rebaseConflict) {
			return fmt.Errorf("%w\nresolve with the owner, or run dev update again after main changes", err)
		}
		return err
	}
	ahead, err := git("rev-list", "--count", "origin/main..HEAD")
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "updated: %s is on origin/main (%s) with %s commit(s) of its own; nothing pushed\n", branch, main, ahead)
	return nil
}
