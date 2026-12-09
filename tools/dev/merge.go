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
	pr, err := viewPR(root, n, "number,title,state,headRefName,files,statusCheckRollup")
	if err != nil {
		return err
	}
	if pr.State != "OPEN" {
		return fmt.Errorf("%w: pull request #%d is %s", errStopped, n, strings.ToLower(pr.State))
	}
	if why := ciNotGreen(pr.Checks); why != "" {
		return fmt.Errorf("%w: pull request #%d: CI is not green: %s (see dev ci)", errStopped, n, why)
	}
	if _, err := gh(root, "pr", "merge", strconv.Itoa(n), "--rebase"); err != nil {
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
	fmt.Fprintln(out, "next: pull main, then test the combined code before the next merge")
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
