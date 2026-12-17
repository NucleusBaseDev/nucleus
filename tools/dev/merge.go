package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// dev merge (AIO-12): rebase-merge an approved pull request in parallel
// mode, as NUCLEUS_GH_USER, only when its CI is green; then name the open
// pull requests that touch the same files, to rebase next. The owner's
// approval is asked for by the skill before this runs.

type prCheck struct {
	Typename   string `json:"__typename"`
	Name       string `json:"name"`   // CheckRun
	Status     string `json:"status"` // CheckRun: COMPLETED, IN_PROGRESS, …
	Conclusion string `json:"conclusion"`
	Context    string `json:"context"` // StatusContext
	State      string `json:"state"`   // StatusContext: SUCCESS, PENDING, …
}

type prFile struct {
	Path string `json:"path"`
}

type pullRequest struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	State       string    `json:"state"`
	HeadRefName string    `json:"headRefName"`
	HeadRefOid  string    `json:"headRefOid"`
	Files       []prFile  `json:"files"`
	Checks      []prCheck `json:"statusCheckRollup"`
	MergeCommit *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
}

func cmdMerge(args []string, out io.Writer) error {
	fs := newFlags("merge", "merge <pull request number>", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 1 {
		return usageError{"want one pull request number"}
	}
	n, err := strconv.Atoi(strings.TrimPrefix(fs.Arg(0), "#"))
	if err != nil || n < 1 {
		return usageError{fmt.Sprintf("not a pull request number: %q", fs.Arg(0))}
	}
	if err := githubAccount(); err != nil {
		return err
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return mergePR(root, n, out)
}

func mergePR(root string, n int, out io.Writer) error {
	pr, err := viewPR(root, n, "number,title,state,headRefName,headRefOid,files,statusCheckRollup")
	if err != nil {
		return err
	}
	if pr.State != "OPEN" {
		return fmt.Errorf("%w: pull request #%d is %s", errStopped, n, strings.ToLower(pr.State))
	}
	if why := ciNotGreen(pr.Checks); why != "" {
		return fmt.Errorf("%w: pull request #%d: CI is not green: %s (see dev ci)", errStopped, n, why)
	}
	if err := containsMain(root, pr); err != nil {
		return err
	}
	// --match-head-commit: GitHub refuses the merge if the branch moved since
	// the check above.
	if _, err := gh(root, "pr", "merge", strconv.Itoa(n), "--rebase", "--match-head-commit", pr.HeadRefOid); err != nil {
		return err
	}
	merged, err := viewPR(root, n, "mergeCommit")
	if err != nil {
		return err
	}
	sha := "(unknown)"
	if merged.MergeCommit != nil && merged.MergeCommit.Oid != "" {
		sha = merged.MergeCommit.Oid
		if len(sha) > 12 {
			sha = sha[:12]
		}
	}
	fmt.Fprintf(out, "merged: #%d %s as %s\n", n, pr.Title, sha)
	updated := updateLocalMain(root)
	if updated != nil {
		fmt.Fprintf(out, "local main was not updated: %v\n", updated)
	} else {
		fmt.Fprintln(out, "local main is up to date with origin/main")
	}

	raw, err := gh(root, "pr", "list", "--state", "open", "--json", "number,title,headRefName,files")
	if err != nil {
		return err
	}
	var open []pullRequest
	if err := json.Unmarshal([]byte(raw), &open); err != nil {
		return fmt.Errorf("gh pr list: %w", err)
	}
	overlap := overlapping(pr, open)
	for _, o := range overlap {
		fmt.Fprintf(out, "rebase next: #%d %s (%s) shares %s\n", o.pr.Number, o.pr.Title, o.pr.HeadRefName, strings.Join(o.files, ", "))
	}
	if len(overlap) == 0 {
		fmt.Fprintln(out, "no open pull request touches the same files")
	}
	if updated != nil {
		fmt.Fprintln(out, "next: update local main, then test the combined code before the next merge")
	} else {
		fmt.Fprintln(out, "next: test the combined code before the next merge")
	}
	return nil
}

// containsMain stops (AIO-25) when the pull request's head does not contain
// the current origin/main: its CI tested the change without what landed on
// main since, and a rebase-merge would put the two together untested.
//
// It fetches only origin/main, and the head commit through the pull
// request's own ref when it isn't here already. A small race remains: a
// change that lands on main between this check and GitHub's merge is not
// seen (--match-head-commit guards only the branch's head, not main's).
func containsMain(root string, pr pullRequest) error {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }
	if pr.HeadRefOid == "" {
		return fmt.Errorf("pull request #%d: GitHub gave no head commit", pr.Number)
	}
	if _, err := git("fetch", "--quiet", "origin", "refs/heads/main:refs/remotes/origin/main"); err != nil {
		return fmt.Errorf("fetching origin/main: %w", err)
	}
	have := func() bool { _, err := git("cat-file", "-e", pr.HeadRefOid+"^{commit}"); return err == nil }
	if !have() {
		_, ferr := git("fetch", "--quiet", "origin", fmt.Sprintf("refs/pull/%d/head", pr.Number))
		if ferr != nil || !have() {
			why := "it is not the pull request's head on GitHub any more"
			if ferr != nil {
				why = "fetching it failed: " + ferr.Error()
			}
			return fmt.Errorf("%w: pull request #%d: could not get its head commit %s to check it contains origin/main (%s); wait for its CI, then dev merge %d again", errStopped, pr.Number, shortSHA(pr.HeadRefOid), why, pr.Number)
		}
	}
	main, err := git("rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil {
		return err
	}
	if _, err := git("merge-base", "--is-ancestor", main, pr.HeadRefOid); err != nil {
		return fmt.Errorf("%w: pull request #%d is behind origin/main (%s): its CI did not test the change with what landed since; check out %s, run dev ship --pr (rebase, check, new CI), then dev merge %d", errStopped, pr.Number, shortSHA(main), pr.HeadRefName, pr.Number)
	}
	return nil
}

func shortSHA(sha string) string { return sha[:min(12, len(sha))] }

func updateLocalMain(root string) error {
	git := func(args ...string) (string, error) { return output(root, "git", args...) }
	status, err := git("status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if status != "" {
		return fmt.Errorf("checkout has uncommitted changes")
	}
	if _, err := git("fetch", "origin", "refs/heads/main:refs/remotes/origin/main"); err != nil {
		return err
	}
	upstream, err := git("rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil {
		return err
	}
	base, err := git("merge-base", "refs/heads/main", upstream)
	if err != nil {
		return fmt.Errorf("checking whether main can fast-forward: %w", err)
	}
	main, err := git("rev-parse", "--verify", "refs/heads/main")
	if err != nil {
		return err
	}
	if base != main {
		return fmt.Errorf("main cannot fast-forward to origin/main")
	}
	branch, err := git("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch != "main" {
		if _, err := git("switch", "--no-overwrite-ignore", "main"); err != nil {
			return err
		}
	}
	if _, err := git("merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", upstream); err != nil {
		if branch != "main" {
			if _, restoreErr := git("switch", "--no-overwrite-ignore", "-"); restoreErr != nil {
				return fmt.Errorf("%w; restoring the previous checkout: %v", err, restoreErr)
			}
		}
		return err
	}
	return nil
}

func viewPR(root string, n int, fields string) (pullRequest, error) {
	var pr pullRequest
	raw, err := gh(root, "pr", "view", strconv.Itoa(n), "--json", fields)
	if err != nil {
		return pr, err
	}
	if err := json.Unmarshal([]byte(raw), &pr); err != nil {
		return pr, fmt.Errorf("gh pr view: %w", err)
	}
	return pr, nil
}

// ciNotGreen says why the checks don't allow a merge, or "" when every check
// finished as a success (skipped and neutral count).
func ciNotGreen(checks []prCheck) string {
	if len(checks) == 0 {
		return "no checks reported"
	}
	var bad []string
	for _, c := range checks {
		name, state := c.Name, c.Conclusion
		if c.Typename == "StatusContext" {
			name, state = c.Context, c.State
		} else if c.Status != "COMPLETED" {
			state = strings.ToUpper(c.Status)
		}
		if !slices.Contains([]string{"SUCCESS", "SKIPPED", "NEUTRAL"}, state) {
			bad = append(bad, fmt.Sprintf("%s %s", name, strings.ToLower(state)))
		}
	}
	return strings.Join(bad, ", ")
}

type overlap struct {
	pr    pullRequest
	files []string
}

// overlapping lists the other open pull requests that change a file the
// merged one changed, with those files.
func overlapping(merged pullRequest, open []pullRequest) []overlap {
	changed := map[string]bool{}
	for _, f := range merged.Files {
		changed[f.Path] = true
	}
	var out []overlap
	for _, o := range open {
		if o.Number == merged.Number {
			continue
		}
		var shared []string
		for _, f := range o.Files {
			if changed[f.Path] {
				shared = append(shared, f.Path)
			}
		}
		if len(shared) > 0 {
			slices.Sort(shared)
			out = append(out, overlap{pr: o, files: shared})
		}
	}
	return out
}
