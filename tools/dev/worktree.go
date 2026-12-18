package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// dev worktree (AIO-28): the sanctioned way to work beside another agent.
// new makes a worktree on a fresh branch from origin/main, list shows each
// worktree's state and whether its branch is merged, and done removes a
// merged worktree with its local and remote branch. A rebase-merge leaves a
// merged branch that is not an ancestor of main, so merged is judged by the
// pull request's state, or by patch id (git cherry) when there is no merged
// pull request.

func cmdWorktree(args []string, out io.Writer) error {
	const summary = "worktree new <branch> [--dir D] [--agent A] | worktree list | worktree done [<branch>] [--me M --claims FILE|-]"
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintf(out, "usage: dev %s\n", summary)
		if len(args) == 0 {
			return usageError{"want new, list or done"}
		}
		return nil
	}
	switch args[0] {
	case "new":
		return cmdWorktreeNew(args[1:], out)
	case "list":
		return cmdWorktreeList(args[1:], out)
	case "done":
		return cmdWorktreeDone(args[1:], out)
	}
	return usageError{fmt.Sprintf("unknown worktree command %q: want new, list or done", args[0])}
}

func cmdWorktreeNew(args []string, out io.Writer) error {
	fs := newFlags("worktree new", "worktree new <branch> [--dir D] [--agent claude|codex|cursor]", out)
	dir := fs.String("dir", "", "folder for the worktree (default: ../nucleus-<branch in lower case> beside the main checkout)")
	agent := fs.String("agent", "claude", "print this agent's claim text for the new branch: claude, codex or cursor")
	rest, err := parseMixed(fs, args)
	if err != nil {
		return helpOK(err)
	}
	if len(rest) != 1 {
		return usageError{"want one branch name"}
	}
	var names [2]string
	if *agent != "" {
		var ok bool
		if names, ok = agents[strings.ToLower(*agent)]; !ok {
			return usageError{"--agent must be claude, codex or cursor"}
		}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	path, err := newWorktree(root, rest[0], *dir, out)
	if err != nil {
		return err
	}
	if *agent == "" {
		fmt.Fprintf(out, "claim text: run dev whoami --agent claude|codex in %s\n", path)
		return nil
	}
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	_, claimant := identity(names, host, rest[0])
	fmt.Fprintf(out, "claimant: %s\n", claimant)
	return nil
}

func cmdWorktreeList(args []string, out io.Writer) error {
	fs := newFlags("worktree list", "worktree list", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 0 {
		return usageError{"worktree list takes no arguments"}
	}
	if err := githubAccount(); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return listWorktrees(root, out)
}

func cmdWorktreeDone(args []string, out io.Writer) error {
	fs := newFlags("worktree done", "worktree done [<branch>] [--me <claimant> --claims FILE|-]", out)
	me := fs.String("me", "", "this agent's claimant text (needed with --claims)")
	claimsPath := fs.String("claims", "", "file of claims, one \"KEY claimant\" per line, as for dev parallel; - reads stdin")
	rest, err := parseMixed(fs, args)
	if err != nil {
		return helpOK(err)
	}
	if len(rest) > 1 {
		return usageError{"want at most one branch name"}
	}
	if *claimsPath != "" && *me == "" {
		return usageError{"--me is required with --claims"}
	}
	var claims []claim
	if *claimsPath != "" {
		var r io.Reader = os.Stdin
		if *claimsPath != "-" {
			f, err := os.Open(*claimsPath)
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		if claims, err = readClaims(r); err != nil {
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
	branch := ""
	if len(rest) == 1 {
		branch = rest[0]
	}
	if *claimsPath == "" {
		fmt.Fprintln(out, "note: claims not checked; pass --me and --claims (dev parallel's claims file) to refuse a branch another agent claimed")
	}
	return worktreeDone(root, branch, *me, claims, out)
}

// worktreeEntry is one worktree from git worktree list --porcelain.
type worktreeEntry struct {
	path   string
	branch string // short name; "" when detached
	main   bool   // the main checkout (git lists it first)
}

func worktrees(root string) ([]worktreeEntry, error) {
	raw, err := output(root, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var list []worktreeEntry
	bare, bareRepo := false, false
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, "worktree "):
			list = append(list, worktreeEntry{path: filepath.FromSlash(strings.TrimPrefix(line, "worktree ")), main: len(list) == 0})
			bare = false
		case line == "bare":
			bare = true
			bareRepo = true
		case strings.HasPrefix(line, "branch ") && !bare && len(list) > 0:
			list[len(list)-1].branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	if len(list) == 0 || bareRepo {
		return nil, errors.New("git worktree list gave no worktrees, or a bare repository (not supported)")
	}
	return list, nil
}

// worktreeDir is the default folder of a new worktree: beside the main
// checkout, nucleus-<branch in lower case>, a slash becoming a dash.
func worktreeDir(mainPath, branch string) string {
	name := strings.ToLower(strings.ReplaceAll(branch, "/", "-"))
	return filepath.Join(filepath.Dir(mainPath), "nucleus-"+name)
}

// newWorktree fetches origin and adds a worktree on a new branch from
// origin/main. It refuses (errStopped, nothing changed) when the branch
// exists here or on origin, or the folder exists.
func newWorktree(root, branch, dir string, out io.Writer) (string, error) {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }
	if _, err := git("check-ref-format", "--branch", branch); err != nil || strings.HasPrefix(branch, "-") {
		return "", usageError{fmt.Sprintf("not a valid branch name: %q", branch)}
	}
	if strings.EqualFold(branch, "main") {
		return "", usageError{"the worktree needs a new branch, not main"}
	}
	list, err := worktrees(root)
	if err != nil {
		return "", err
	}
	if dir == "" {
		dir = worktreeDir(list[0].path, branch)
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("%w: folder %s exists; pick another with --dir", errStopped, dir)
	}
	fmt.Fprintln(out, "==> fetching origin")
	if _, err := git("fetch", "--quiet", "--prune", "origin"); err != nil {
		return "", err
	}
	if _, err := git("show-ref", "--verify", "--quiet", "refs/heads/"+branch); err == nil {
		return "", fmt.Errorf("%w: branch %s exists here; pick another name (dev worktree list shows the worktrees)", errStopped, branch)
	}
	if _, err := git("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch); err == nil {
		return "", fmt.Errorf("%w: branch %s exists on origin; pick another name", errStopped, branch)
	}
	if _, err := git("worktree", "add", "--quiet", "--no-track", "-b", branch, dir, "origin/main"); err != nil {
		return "", err
	}
	fmt.Fprintf(out, "worktree: %s\nbranch: %s (from origin/main)\n", dir, branch)
	return dir, nil
}

// prState is a branch's newest pull request, or number 0 when it has none or
// GitHub could not be asked (err says which).
type prState struct {
	number int
	state  string // OPEN, CLOSED, MERGED
	head   string // the pull request's last head commit
	err    error
}

func branchPR(root, branch string) prState {
	raw, err := gh(root, "pr", "list", "--head", branch, "--state", "all", "--json", "number,state,headRefOid", "--limit", "1")
	if err != nil {
		return prState{err: err}
	}
	var prs []pullRequest
	if err := json.Unmarshal([]byte(raw), &prs); err != nil {
		return prState{err: fmt.Errorf("gh pr list: %w", err)}
	}
	if len(prs) == 0 {
		return prState{}
	}
	return prState{number: prs[0].Number, state: prs[0].State, head: prs[0].HeadRefOid}
}

func (p prState) String() string {
	switch {
	case p.err != nil:
		return "PR unknown"
	case p.number == 0:
		return "no PR"
	}
	return fmt.Sprintf("PR #%d %s", p.number, strings.ToLower(p.state))
}

// branchState is what list shows and done decides on.
type branchState struct {
	dirty         bool
	ahead, behind int
	unmerged      int // commits not on origin/main by patch id
	tip           string
	pr            prState
}

// merged says whether the branch's work is on origin/main: its pull request
// was merged (a rebase-merge counts), or every commit is there by patch id.
func (s branchState) merged() bool {
	return s.unmerged == 0 || s.prMergedTip()
}

// prMergedTip: the pull request was merged and the branch still ends at the
// commit that was merged (a rebase-merge leaves other patch ids on main), so
// commits made after the merge are not excused.
func (s branchState) prMergedTip() bool {
	return s.pr.state == "MERGED" && s.pr.head != "" && s.pr.head == s.tip
}

func (s branchState) mergedText() string {
	switch {
	case s.prMergedTip():
		return "merged"
	case s.ahead == 0:
		return "no commits"
	case s.unmerged == 0:
		return "merged (by patch)"
	}
	return "not merged"
}

func unmergedCount(root, ref string) (int, error) {
	cherry, err := output(root, "git", "cherry", "origin/main", ref)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, line := range strings.Split(cherry, "\n") {
		if strings.HasPrefix(line, "+") {
			n++
		}
	}
	return n, nil
}

func stateOf(root string, w worktreeEntry) (branchState, error) {
	var s branchState
	status, err := output(w.path, "git", "status", "--porcelain")
	if err != nil {
		return s, err
	}
	s.dirty = status != ""
	ref := w.branch
	if ref == "" {
		ref = "HEAD"
	}
	counts, err := output(w.path, "git", "rev-list", "--left-right", "--count", "origin/main..."+ref)
	if err != nil {
		return s, err
	}
	if _, err := fmt.Sscan(counts, &s.behind, &s.ahead); err != nil {
		return s, fmt.Errorf("rev-list counts %q: %w", counts, err)
	}
	if s.unmerged, err = unmergedCount(w.path, ref); err != nil {
		return s, err
	}
	if s.tip, err = output(w.path, "git", "rev-parse", ref); err != nil {
		return s, err
	}
	if w.branch != "" && w.branch != "main" {
		s.pr = branchPR(root, w.branch)
	}
	return s, nil
}

// listWorktrees prints one line per worktree: path, branch, clean or dirty,
// ahead and behind origin/main, pull request and merged state.
func listWorktrees(root string, out io.Writer) error {
	if _, err := output(root, "git", "fetch", "--quiet", "origin"); err != nil {
		fmt.Fprintf(out, "note: fetch failed, origin/main may be old: %v\n", err)
	}
	list, err := worktrees(root)
	if err != nil {
		return err
	}
	for _, w := range list {
		branch := w.branch
		if branch == "" {
			branch = "(detached)"
		}
		s, err := stateOf(root, w)
		if err != nil {
			fmt.Fprintf(out, "%s  %s  error: %v\n", w.path, branch, err)
			continue
		}
		dirty := "clean"
		if s.dirty {
			dirty = "dirty"
		}
		line := fmt.Sprintf("%s  %s  %s  ahead %d, behind %d", w.path, branch, dirty, s.ahead, s.behind)
		switch {
		case w.main:
			line += "  (main checkout)"
		case isDeployBuild(w.path):
			line += "  (dev deploy build)"
		case w.branch != "":
			line += "  " + s.pr.String() + "  " + s.mergedText()
		}
		fmt.Fprintln(out, line)
	}
	return nil
}

// worktreeDone removes the worktree of branch (default: the one root is in)
// and deletes the branch here and on origin. It refuses, changing nothing,
// for the main checkout, a branch another agent's claim names, a dirty tree,
// or a branch whose work is not on origin/main.
func worktreeDone(root, branch, me string, claims []claim, out io.Writer) error {
	list, err := worktrees(root)
	if err != nil {
		return err
	}
	if branch == "" {
		for _, w := range list {
			if samePath(w.path, root) {
				if w.main {
					return fmt.Errorf("%w: this is the main checkout; name the branch of the worktree to remove", errStopped)
				}
				if w.branch == "" {
					return fmt.Errorf("%w: this worktree has a detached HEAD; name the branch", errStopped)
				}
				branch = w.branch
			}
		}
		if branch == "" {
			return fmt.Errorf("%w: %s is not one of this repository's worktrees", errStopped, root)
		}
	}
	var wt *worktreeEntry
	for i := range list {
		if list[i].branch == branch {
			wt = &list[i]
			break
		}
	}
	switch {
	case wt == nil:
		return fmt.Errorf("%w: no worktree has branch %s (dev worktree list shows them; branches without one stay for dev parallel)", errStopped, branch)
	case wt.main || branch == "main":
		return fmt.Errorf("%w: %s is the main checkout; dev worktree done never removes it", errStopped, wt.path)
	}
	if c, ok := claimNaming(claims, me, branch); ok {
		return fmt.Errorf("%w: branch %s is in another agent's claim (%s by %s); leave it to them", errStopped, branch, c.key, c.by)
	}
	mainPath := list[0].path
	git := func(args ...string) (string, error) { return output(mainPath, "git", args...) }
	if _, err := git("fetch", "--quiet", "--prune", "origin"); err != nil {
		return err
	}
	s, err := stateOf(mainPath, *wt)
	if err != nil {
		return err
	}
	if s.dirty {
		return fmt.Errorf("%w: worktree %s has uncommitted or untracked changes; commit or remove them first", errStopped, wt.path)
	}
	_, remoteErr := git("show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch)
	onOrigin := remoteErr == nil
	if !s.prMergedTip() {
		if s.unmerged > 0 {
			return fmt.Errorf("%w: branch %s is not merged: %s, %d commit(s) not on origin/main; ship it with dev ship --pr and dev merge first", errStopped, branch, s.pr, s.unmerged)
		}
		if onOrigin {
			n, err := unmergedCount(mainPath, "refs/remotes/origin/"+branch)
			if err != nil {
				return err
			}
			if n > 0 {
				return fmt.Errorf("%w: origin/%s has %d commit(s) not on origin/main and not here; fetch them or merge them first", errStopped, branch, n)
			}
		}
	}

	// Never remove the folder the process stands in (Windows refuses).
	if samePath(wt.path, mustGetwd()) {
		if err := os.Chdir(mainPath); err != nil {
			return err
		}
	}
	if onOrigin {
		if _, err := git("push", "--quiet", "origin", "--delete", branch); err != nil {
			return fmt.Errorf("deleting origin/%s failed, nothing local was removed: %w", branch, err)
		}
		fmt.Fprintf(out, "deleted branch %s on origin\n", branch)
	}
	if _, err := git("worktree", "remove", wt.path); err != nil {
		return err
	}
	fmt.Fprintf(out, "removed worktree %s\n", wt.path)
	if _, err := git("branch", "-D", branch); err != nil {
		return err
	}
	fmt.Fprintf(out, "deleted branch %s\n", branch)
	fmt.Fprintf(out, "next: work from the main checkout, %s\n", mainPath)
	return nil
}

func mustGetwd() string {
	wd, _ := os.Getwd()
	return wd
}

// claimNaming finds a claim by another agent whose claimant text names
// branch: "Claude Code on host, <branch>[, time]". A claim is this agent's
// when its agent and host ("Claude Code on host", before the first comma)
// are me's, whichever branch either names.
func claimNaming(claims []claim, me, branch string) (claim, bool) {
	who := func(s string) string { w, _, _ := strings.Cut(s, ","); return strings.ToLower(strings.TrimSpace(w)) }
	for _, c := range claims {
		if me != "" && who(c.by) == who(me) {
			continue
		}
		parts := strings.Split(c.by, ",")
		for _, p := range parts[min(1, len(parts)):] {
			if strings.EqualFold(strings.TrimSpace(p), branch) {
				return c, true
			}
		}
	}
	return claim{}, false
}
