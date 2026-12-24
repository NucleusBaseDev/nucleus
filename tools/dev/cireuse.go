package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// CI on main reuses the pull request's run (AIO-75). A rebase-merge gives the
// commit a new id but, when the branch contained main, the same tree, so the
// pull request's run already tested exactly that code. Every run leaves a
// marker artifact: tested-tree-<tree> names the code it checked out (for a
// pull request GitHub's merge of head and base, so it is compared, never
// assumed), and reused-run-<id> on main names the run it relied on, for
// dev ci history. Any doubt or API error means every job runs.

const (
	testedMarker = "tested-tree-"
	reusedMarker = "reused-run-"
	ciWorkflow   = ".github/workflows/ci.yml"
)

var repoName = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

type ghRepo struct {
	FullName string `json:"full_name"`
}

type ghPull struct {
	Number         int    `json:"number"`
	MergedAt       string `json:"merged_at"`
	MergeCommitSHA string `json:"merge_commit_sha"`
	Head           struct {
		SHA  string  `json:"sha"`
		Repo *ghRepo `json:"repo"` // null when the fork is gone
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

type ghRuns struct {
	Runs []struct {
		ID             int64   `json:"id"`
		Path           string  `json:"path"`
		Event          string  `json:"event"`
		HeadSHA        string  `json:"head_sha"`
		Status         string  `json:"status"`
		Conclusion     string  `json:"conclusion"`
		HeadRepository *ghRepo `json:"head_repository"`
	} `json:"workflow_runs"`
}

type ghJobs struct {
	Total int     `json:"total_count"`
	Jobs  []ciJob `json:"jobs"`
}

type ghArtifacts struct {
	Artifacts []struct {
		Name string `json:"name"`
	} `json:"artifacts"`
}

// ghAPI reads a GitHub API path into v.
func ghAPI(root, path string, v any) error {
	raw, err := gh(root, "api", path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		return fmt.Errorf("gh api %s: %w", path, err)
	}
	return nil
}

// reusableRun is the pull request run whose result stands for the pushed
// commit sha, or 0 with the reason why every job must run.
func reusableRun(root, repo, sha, tree string, sc scope) (int64, string) {
	if !repoName.MatchString(repo) || !fullSHA.MatchString(sha) || !fullSHA.MatchString(tree) {
		return 0, "the pushed commit is not known"
	}
	api := "repos/" + repo + "/"
	var pulls []ghPull
	if err := ghAPI(root, api+"pulls?state=closed&base=main&sort=updated&direction=desc&per_page=50", &pulls); err != nil {
		return 0, "the pull requests could not be read: " + err.Error()
	}
	i := slices.IndexFunc(pulls, func(p ghPull) bool {
		return p.MergeCommitSHA == sha && p.MergedAt != "" && p.Base.Ref == "main"
	})
	if i < 0 {
		return 0, "no merged pull request ends in this commit"
	}
	pr := pulls[i]
	if pr.Head.Repo == nil || pr.Head.Repo.FullName != repo {
		return 0, fmt.Sprintf("pull request #%d came from a fork", pr.Number)
	}
	if !fullSHA.MatchString(pr.Head.SHA) {
		return 0, fmt.Sprintf("pull request #%d has no head commit", pr.Number)
	}
	var head struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := ghAPI(root, api+"git/commits/"+pr.Head.SHA, &head); err != nil {
		return 0, "the pull request's code could not be read: " + err.Error()
	}
	if head.Tree.SHA != tree {
		return 0, fmt.Sprintf("the code differs from pull request #%d", pr.Number)
	}

	var runs ghRuns
	if err := ghAPI(root, api+"actions/workflows/ci.yml/runs?event=pull_request&head_sha="+pr.Head.SHA+"&per_page=20", &runs); err != nil {
		return 0, "the pull request's CI could not be read: " + err.Error()
	}
	if len(runs.Runs) == 0 {
		return 0, fmt.Sprintf("pull request #%d has no CI run", pr.Number)
	}
	run := runs.Runs[0] // the newest
	switch {
	case run.Path != ciWorkflow || run.Event != "pull_request" || run.HeadSHA != pr.Head.SHA ||
		run.HeadRepository == nil || run.HeadRepository.FullName != repo:
		return 0, fmt.Sprintf("run %d is not this repository's CI for pull request #%d", run.ID, pr.Number)
	case run.Status != "completed" || run.Conclusion != "success":
		return 0, fmt.Sprintf("pull request #%d's CI run %d did not succeed", pr.Number, run.ID)
	}
	at := api + "actions/runs/" + strconv.FormatInt(run.ID, 10)
	var jobs ghJobs
	if err := ghAPI(root, at+"/jobs?filter=latest&per_page=100", &jobs); err != nil {
		return 0, "the pull request's jobs could not be read: " + err.Error()
	}
	if jobs.Total != len(jobs.Jobs) {
		return 0, "not every job of the pull request's run could be read"
	}
	if why := notFullRun(jobs.Jobs, sc); why != "" {
		return 0, fmt.Sprintf("run %d %s", run.ID, why)
	}
	var arts ghArtifacts
	if err := ghAPI(root, at+"/artifacts?per_page=100&name="+testedMarker+tree, &arts); err != nil {
		return 0, "the pull request's tested code could not be read: " + err.Error()
	}
	if len(arts.Artifacts) == 0 || arts.Artifacts[0].Name != testedMarker+tree {
		return 0, fmt.Sprintf("run %d did not test this exact code", run.ID)
	}
	return run.ID, fmt.Sprintf("pull request #%d's run %d tested this exact code", pr.Number, run.ID)
}

// notFullRun says why the run's jobs don't stand for a full run of scope sc,
// or "": every job succeeded, except those sc doesn't need, which may be
// skipped. A run that itself reused another has its check job skipped.
func notFullRun(jobs []ciJob, sc scope) string {
	passed := map[string]bool{}
	tool := false
	for _, j := range jobs {
		if j.Conclusion == "success" {
			passed[j.Name] = true
			tool = tool || strings.HasPrefix(j.Name, "dev tool (")
			continue
		}
		if j.Conclusion == "skipped" && skippable(j.Name, sc) {
			continue
		}
		return "did not run or pass " + j.Name
	}
	if !passed["check"] || !tool {
		return "did not run the check and dev tool jobs"
	}
	if sc == scopeAll {
		for engine := range engineProjects {
			if !passed["e2e ("+engine+")"] {
				return "did not run e2e in " + engine
			}
		}
	}
	return ""
}

// skippable says whether ci.yml skips the job for a change of scope sc.
func skippable(job string, sc scope) bool {
	switch {
	case strings.HasPrefix(job, "e2e ("), job == "windows server":
		return sc != scopeAll
	case job == "race detector", job == "govulncheck":
		return sc == scopeDocs
	}
	return false
}

// ciReuse decides it for the GitHub Actions run this is: only the first
// attempt of a push to main reuses anything, so a manual run, or a rerun of
// the whole run, always tests.
func ciReuse(root, tree string, sc scope) (int64, string) {
	if os.Getenv("GITHUB_EVENT_NAME") != "push" || os.Getenv("GITHUB_REF") != "refs/heads/main" {
		return 0, "only a push to main reuses a run"
	}
	if os.Getenv("GITHUB_RUN_ATTEMPT") != "1" {
		return 0, "this is a rerun"
	}
	return reusableRun(root, os.Getenv("GITHUB_REPOSITORY"), os.Getenv("GITHUB_SHA"), tree, sc)
}

// reusedRunID is the pull request run that run relied on, or 0. It asks
// GitHub only for a run whose check job was skipped, as only a reusing run's
// is.
func reusedRunID(root string, run ciRun) int64 {
	if !slices.ContainsFunc(run.Jobs, func(j ciJob) bool { return j.Name == "check" && j.Conclusion == "skipped" }) {
		return 0
	}
	var arts ghArtifacts
	if err := ghAPI(root, fmt.Sprintf("repos/{owner}/{repo}/actions/runs/%d/artifacts?per_page=100", run.ID), &arts); err != nil {
		return 0
	}
	for _, a := range arts.Artifacts {
		if s, ok := strings.CutPrefix(a.Name, reusedMarker); ok {
			if id, err := strconv.ParseInt(s, 10, 64); err == nil && id > 0 {
				return id
			}
		}
	}
	return 0
}
