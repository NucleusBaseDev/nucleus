package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func cmdShip(args []string, out io.Writer) error {
	fs := newFlags("ship", "ship [-m MESSAGE [--exclude PATH ...]] [--pr] [--wait] [--all] [--footer LINE] [--skip e2e] [--title T] [--no-wait]", out)
	message := fs.String("m", "", "commit the batch with this message first (issue keys, then the attribution line), then ship and wait for CI")
	var exclude []string
	fs.Func("exclude", "leave one exact repository-relative file out of the commit (repeatable)", func(path string) error {
		exclude = append(exclude, path)
		return nil
	})
	pr := fs.Bool("pr", false, "push the branch and open a pull request instead of pushing to main")
	wait := fs.Bool("wait", false, "wait for CI on the pushed commit (-m always does)")
	all := fs.Bool("all", false, "run every gate in full, whatever changed or already passed")
	skip := fs.String("skip", "", "gates to leave out of the check (only when the owner agreed)")
	title := fs.String("title", "", "pull request title (default: the last commit's subject)")
	footer := fs.String("footer", "", "line to end the pull request description with (each agent's attribution)")
	noWait := fs.Bool("no-wait", false, "exit 3 instead of waiting when another full e2e run holds the machine-wide lock")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 0 {
		return usageError{"ship takes flags only: repeat --exclude for each path"}
	}
	if len(exclude) > 0 && *message == "" {
		return usageError{"--exclude needs -m"}
	}
	if *message != "" {
		if err := checkCommitMessage(*message); err != nil {
			return err
		}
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
	// The gates are planned after the rebase, against the new origin/main; the
	// ones that passed dev check on this code don't run again.
	check := func() error {
		plan, err := planCheck(root, planOptions{all: *all, skip: *skip}, out)
		if err != nil {
			return err
		}
		if err := runPlan(root, plan, checkOptions{tail: 30, command: "dev ship", noWait: *noWait}, out); err != nil {
			return err
		}
		if err := keepShippedBuild(root, plan); err != nil {
			fmt.Fprintf(out, "  note: could not keep the web build for deploy: %v\n", err)
		}
		return nil
	}
	o := shipOptions{pr: *pr, title: *title, footer: *footer, message: *message, exclude: exclude}
	if *message != "" || *wait {
		o.ci = func(sha string) (int64, error) {
			run, err := waitForCI(root, sha, 5*time.Second, 45*time.Minute, out)
			return run.ID, err
		}
	}
	return ship(root, o, check, out)
}

// keepShippedBuild keeps the web build that passed the build gate as HEAD's,
// for dev deploy: this code's, or the one of the code a reused pass is from,
// whose app is the same.
func keepShippedBuild(root string, p checkPlan) error {
	if _, ok := p.covers["build"]; !ok || p.codeErr != nil {
		return nil
	}
	head, clean, err := treeState(root)
	if err != nil || !clean {
		return err
	}
	// Not when a commit was made while the gates ran: they built other code.
	if tree, err := output(root, "git", "rev-parse", head+"^{tree}"); err != nil || tree != p.code.tree {
		return err
	}
	cache, err := webCacheDir()
	if err != nil {
		return err
	}
	if _, ok := cachedWebBuild(cache, head); ok {
		return nil
	}
	tree := p.code.tree
	if pass, ok := p.reused["build"]; ok {
		tree = pass.Tree
	}
	return promoteWebBuild(cache, tree, head, time.Now())
}

var (
	commitSubject = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[0-9]+(, [A-Z][A-Z0-9]*-[0-9]+)*: \S`)
	attribution   = regexp.MustCompile(`^(Claude|Codex|Cursor):[^\s@<>]+$`)
)

// checkCommitMessage refuses a commit message that doesn't follow the
// repository's rule: a subject that starts with the issue keys, and a last
// line with the agent's attribution (dev whoami). Nothing has changed then.
func checkCommitMessage(msg string) error {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return fmt.Errorf("%w: the commit message is empty", errStopped)
	}
	lines := strings.Split(msg, "\n")
	if !commitSubject.MatchString(strings.TrimSpace(lines[0])) {
		return fmt.Errorf("%w: the commit message must start with the issue keys, like \"AIO-1, AIO-2: short summary\"", errStopped)
	}
	if !attribution.MatchString(strings.TrimSpace(lines[len(lines)-1])) {
		return fmt.Errorf("%w: the commit message must end with the attribution line from dev whoami (Claude:<machine>)", errStopped)
	}
	return nil
}

type shipOptions struct {
	pr      bool
	title   string
	footer  string
	message string // commit the batch with this message first
	exclude []string
	// ci, when set, waits for CI on the pushed commit (AIO-55) and gives the
	// run's id; its error says what failed (errCIFailed, errCIStuck).
	ci func(sha string) (int64, error)
}

func (o shipOptions) shipBranch(root string) (string, error) {
	branch, err := output(root, "git", "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if branch == "HEAD" {
		return "", fmt.Errorf("%w: detached HEAD; check out a branch", errStopped)
	}
	if !o.pr && branch != "main" {
		return "", fmt.Errorf("%w: on branch %s; for parallel work ship with --pr (then dev merge and dev worktree done), or, working alone, ship from the main checkout on main; never push to main with raw git", errStopped, branch)
	}
	if o.pr && branch == "main" {
		return "", fmt.Errorf("%w: --pr needs a feature branch, not main", errStopped)
	}
	return branch, nil
}

// ship rebases the current branch on origin/main, runs check (which reuses
// what already passed on this code), then pushes. With a message it commits
// first. With o.ci it waits for CI after the push. A rebase conflict aborts
// the rebase. A failing check leaves the commit in place and pushes nothing.
func ship(root string, o shipOptions, check func() error, out io.Writer) error {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }

	branch, err := o.shipBranch(root)
	if err != nil {
		return err
	}
	if o.message != "" {
		if err := checkCommitMessage(o.message); err != nil {
			return err
		}
	}
	if len(o.exclude) != 0 && o.message == "" {
		return usageError{"--exclude needs -m"}
	}
	var target shipTarget
	if err := target.prepare(root, o, check, out); err != nil {
		return err
	}
	short, _ := git("rev-parse", "--short", "HEAD")
	where := "on main"
	if !o.pr {
		fmt.Fprintf(out, "==> pushing %s commit(s) to origin/main\n", target.ahead)
		if _, err := git("push", "--quiet", "origin", "HEAD:main"); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "==> pushing branch %s\n", branch)
		if _, err := git("push", "--quiet", "--force-with-lease", "-u", "origin", branch); err != nil {
			return err
		}
		if where, err = shipPullRequest(root, branch, o, git); err != nil {
			return err
		}
	}
	if o.ci == nil {
		if o.pr {
			fmt.Fprintf(out, "shipped: %s\n", where)
		} else {
			fmt.Fprintf(out, "shipped: %s %s\n", short, where)
		}
		return nil
	}
	fmt.Fprintln(out, "==> waiting for CI")
	run, err := o.ci(target.head)
	if err != nil {
		if !errors.Is(err, errCIFailed) && !errors.Is(err, errCIStuck) {
			return fmt.Errorf("pushed, but CI could not be waited for (dev ci --wait reports it): %w", err)
		}
		return err
	}
	if o.pr {
		fmt.Fprintf(out, "shipped %s, CI green (run %d)\n", where, run)
	} else {
		fmt.Fprintf(out, "shipped %s %s, CI green (run %d)\n", short, where, run)
	}
	return nil
}

type shipTarget struct {
	head, ahead string
}

// prepare restores excluded edits before a push or a long wait for CI.
// A restoration error stops the push even when every gate passed.
func (target *shipTarget) prepare(root string, o shipOptions, check func() error, out io.Writer) (err error) {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }
	fetch := func() error {
		fmt.Fprintln(out, "==> fetching origin")
		_, err := git("fetch", "--quiet", "origin", "main")
		return err
	}
	mainRef := "origin/main"
	if len(o.exclude) != 0 {
		// Check for overlaps before moving the first file or committing.
		if err := fetch(); err != nil {
			return err
		}
		// A fetch in another worktree can move origin/main between
		// the overlap check and the rebase. Use the same tree for both.
		mainRef, err = git("rev-parse", "origin/main")
		if err != nil {
			return err
		}
		defer catchInterrupt()()
		saved, saveErr := newShipExclusions(root, o.exclude, mainRef)
		if saveErr != nil {
			return saveErr
		}
		defer func() {
			if restoreErr := saved.restore(); restoreErr != nil {
				err = errors.Join(err, restoreErr)
			}
		}()
		o.exclude = saved.paths
		if err := saved.hide(); err != nil {
			return err
		}
	}
	if o.message != "" {
		if err := commitBatch(root, o, out); err != nil {
			return err
		}
	}
	status, err := git("status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("%w: uncommitted changes; commit them first:\n%s", errStopped, status)
	}

	if len(o.exclude) == 0 {
		if err := fetch(); err != nil {
			return err
		}
	}
	fmt.Fprintln(out, "==> rebasing on origin/main")
	if err := rebaseOnto(root, git, mainRef); err != nil {
		return err
	}
	target.ahead, err = git("rev-list", "--count", mainRef+"..HEAD")
	if err != nil {
		return err
	}
	if target.ahead == "0" {
		return fmt.Errorf("%w: nothing to ship: HEAD is already on origin/main", errStopped)
	}
	if target.head, err = git("rev-parse", "HEAD"); err != nil {
		return err
	}
	fmt.Fprintln(out, "==> checking")
	if err := check(); err != nil {
		return fmt.Errorf("check failed, nothing pushed: %w", err)
	}
	return nil
}

func commitBatch(root string, o shipOptions, out io.Writer) error {
	args := []string{"add", "-A", "--", "."}
	for _, path := range o.exclude {
		args = append(args, ":(top,literal,exclude)"+path)
	}
	if _, err := output(root, "git", args...); err != nil {
		return err
	}
	names, err := gitRecords(root, "diff", "--cached", "--name-only", "--no-renames", "-z")
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Fprintln(out, "==> nothing to commit; shipping the existing commits (the message is not used)")
		return nil
	}
	fmt.Fprintln(out, "==> committing these files:")
	for _, name := range names {
		if strings.ContainsAny(name, "\r\n\t") {
			fmt.Fprintf(out, "%q\n", name)
		} else {
			fmt.Fprintln(out, name)
		}
	}
	_, err = output(root, "git", "commit", "--quiet", "-m", strings.TrimSpace(o.message))
	return err
}

// rebaseOnto rebases the current branch on the fetched origin/main. On a
// conflict it aborts the rebase, so the checkout is as it was, and stops
// (errStopped) naming the conflicting files.
func rebaseOnto(root string, git func(...string) (string, error), mainRef string) error {
	if _, err := git("rebase", "--quiet", mainRef); err != nil {
		conflicts, _ := git("diff", "--name-only", "--diff-filter=U")
		if !rebaseInProgress(root, git) {
			// It refused to start (untracked files in the way, say): nothing changed.
			return fmt.Errorf("%w: rebase on origin/main did not start, nothing was changed: %v", errStopped, err)
		}
		if _, aerr := git("rebase", "--abort"); aerr != nil {
			return fmt.Errorf("rebase failed and could not be aborted; run git rebase --abort: %v", aerr)
		}
		if conflicts == "" {
			return fmt.Errorf("%w: rebase on origin/main failed and was aborted: %v", errStopped, err)
		}
		return fmt.Errorf("%w: %s\n%s\nnothing was changed", errStopped, rebaseConflict, conflicts)
	}
	return nil
}

// rebaseConflict starts the message of a rebase that stopped on conflicts.
const rebaseConflict = "rebase on origin/main conflicts in:"

// rebaseInProgress says whether git has a rebase under way in the checkout.
func rebaseInProgress(root string, git func(...string) (string, error)) bool {
	for _, d := range []string{"rebase-merge", "rebase-apply"} {
		p, err := git("rev-parse", "--git-path", d)
		if err != nil {
			return true // unknown: let the abort decide
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// pullRequest gives the URL of the branch's pull request, opening one when
// there is none.
func shipPullRequest(root, branch string, o shipOptions, git func(...string) (string, error)) (string, error) {
	if existing, err := output(root, "gh", "pr", "view", branch, "--json", "url", "--jq", ".url"); err == nil && existing != "" {
		return existing, nil
	}
	title := o.title
	if title == "" {
		var err error
		if title, err = git("log", "-1", "--format=%s"); err != nil {
			return "", err
		}
	}
	body, err := git("log", "--format=- %s", "origin/main..HEAD")
	if err != nil {
		return "", err
	}
	if o.footer != "" {
		body += "\n\n" + o.footer
	}
	url, err := output(root, "gh", "pr", "create", "--base", "main", "--head", branch, "--title", title, "--body", strings.TrimSpace(body))
	if err != nil {
		return "", err
	}
	return lastLine(url), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
