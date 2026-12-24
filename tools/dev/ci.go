package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ciJob is a job of a GitHub Actions run, as `gh run view --json jobs`
// reports it.
type ciJob struct {
	ID          int64     `json:"databaseId"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
}

func (j ciJob) minutes() int {
	if j.StartedAt.IsZero() || j.CompletedAt.Before(j.StartedAt) {
		return 0
	}
	return int(j.CompletedAt.Sub(j.StartedAt).Minutes())
}

type ciRun struct {
	ID         int64   `json:"databaseId"`
	Attempt    int     `json:"attempt"`
	HeadSHA    string  `json:"headSha"`
	Status     string  `json:"status"`
	Conclusion string  `json:"conclusion"`
	Jobs       []ciJob `json:"jobs"`
}

// gh runs the GitHub CLI in the repo; it uses the account gh is signed in
// with.
var gh = func(root string, args ...string) (string, error) { return output(root, "gh", args...) }

func cmdCI(args []string, out io.Writer) error {
	if len(args) > 0 && (args[0] == "log" || args[0] == "trace") {
		return cmdCIFailure(args[0], args[1:], out)
	}
	if len(args) > 0 && args[0] == "history" {
		return cmdCIHistory(args[1:], out)
	}
	fs := newFlags("ci", "ci [--commit REF] [--wait] [--rerun-failed] [--timeout 45m] | ci log [--run ID] [--failure N] | ci trace --failure N [--run ID] | ci history <spec[:line] | title> [--branch main] [--runs 10]", out)
	commit := fs.String("commit", "", "the commit whose run to report (a sha, origin/main; default: HEAD)")
	wait := fs.Bool("wait", false, "wait until the run finishes")
	rerun := fs.Bool("rerun-failed", false, "rerun the failed jobs (then wait, with --wait)")
	timeout := fs.Duration("timeout", 45*time.Minute, "how long --wait waits")
	every := fs.Duration("interval", 5*time.Second, "time between checks while waiting (one GitHub API call each)")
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
	sha, err := ciCommit(root, *commit, out)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(*timeout)
	run, err := findRun(root, sha, *wait, deadline, *every)
	if err != nil {
		return err
	}
	if *rerun {
		if run.Status != "completed" {
			return usageError{"the run is still in progress; rerun after it finishes"}
		}
		if run.Conclusion == "success" {
			fmt.Fprintln(out, "ci: nothing to rerun: the run succeeded")
			return nil
		}
		if _, err := gh(root, "run", "rerun", strconv.FormatInt(run.ID, 10), "--failed"); err != nil {
			return err
		}
		fmt.Fprintf(out, "ci: rerunning the failed jobs of run %d\n", run.ID)
		if !*wait {
			return nil
		}
		sleep(max(*every, time.Second)) // let the run leave "completed"
		run.Status = "requested"
	}
	if *wait {
		if run, err = awaitRun(root, run, 0, deadline, *every, *timeout); err != nil {
			return err
		}
	}
	return reportRun(root, run, out)
}

// ciCommit is the commit dev ci reports on: HEAD, or --commit's, which
// needn't be checked out, so a dirty or older checkout can wait for the
// commit a deploy is held up by (AIO-68).
func ciCommit(root, ref string, out io.Writer) (string, error) {
	if ref == "" {
		return output(root, "git", "rev-parse", "HEAD")
	}
	fetchOriginRef(root, ref, out)
	return resolveCommit(root, "--commit", ref)
}

// sleep is time.Sleep; tests replace it.
var sleep = time.Sleep

// awaitRun polls run until it completes. GitHub's API answers 502 now and
// then; only a run of errors ends the wait.
// A rerun is waited for until its attempt is at least minAttempt, since GitHub
// may still show the old attempt as completed for a moment.
func awaitRun(root string, run ciRun, minAttempt int, deadline time.Time, every, timeout time.Duration) (ciRun, error) {
	for misses := 0; run.Status != "completed" || run.Attempt < minAttempt; {
		if time.Now().After(deadline) {
			return run, fmt.Errorf("run %d still %s after %s", run.ID, run.Status, timeout)
		}
		sleep(max(every, time.Second))
		next, err := viewRun(root, run.ID)
		if err != nil {
			if misses++; misses == 5 {
				return run, err
			}
			continue
		}
		run, misses = next, 0
	}
	return run, nil
}

// errCIFailed is a CI run that failed (exit 4); errCIStuck is a job still
// stuck after its one rerun (exit 5).
var (
	errCIFailed = errors.New("CI failed")
	errCIStuck  = errors.New("CI job stuck")
)

// isStuck is the rule for a stuck runner: a job that was cancelled or timed
// out, in a workflow whose last green runs finished it (so it has a usual
// time). dev ci says "likely a stuck runner" for exactly these.
func isStuck(j ciJob, usual map[string]int) bool {
	if j.Conclusion != "cancelled" && j.Conclusion != "timed_out" {
		return false
	}
	_, seen := usual[j.Name]
	return seen
}

// waitForCI waits for the CI run of sha and returns it when it is green. A
// run whose only failures are stuck jobs is rerun once (failed jobs only);
// any other failure, or a job stuck again, ends it with errCIFailed or
// errCIStuck after printing what failed. The run found is printed only on a
// failure: the caller says what a success looks like.
func waitForCI(root, sha string, every, timeout time.Duration, out io.Writer) (ciRun, error) {
	deadline := time.Now().Add(timeout)
	run, err := findRun(root, sha, true, deadline, every)
	if err != nil {
		return run, err
	}
	minAttempt := 0
	for rerun := false; ; rerun = true {
		if run, err = awaitRun(root, run, minAttempt, deadline, every, timeout); err != nil {
			return run, err
		}
		if run.Conclusion == "success" {
			return run, nil
		}
		usual := map[string]int{}
		if needsUsual(run) {
			usual = usualMinutes(root)
		}
		stuck, real := 0, 0
		for _, j := range run.Jobs {
			switch {
			case j.Conclusion == "success" || j.Conclusion == "skipped" || j.Status != "completed":
			case isStuck(j, usual):
				stuck++
			default:
				real++
			}
		}
		if real > 0 || stuck == 0 {
			_ = reportRun(root, run, out)
			return run, fmt.Errorf("%w: run %d", errCIFailed, run.ID)
		}
		if rerun {
			_ = reportRun(root, run, out)
			return run, fmt.Errorf("%w after a rerun: run %d", errCIStuck, run.ID)
		}
		fmt.Fprintf(out, "==> run %d has a stuck job; rerunning the failed jobs once\n", run.ID)
		if _, err := gh(root, "run", "rerun", strconv.FormatInt(run.ID, 10), "--failed"); err != nil {
			return run, err
		}
		minAttempt = run.Attempt + 1
		sleep(max(every, time.Second)) // let the run leave "completed"
		run.Status = "requested"
	}
}

// errNoRun is findRun's answer when GitHub has no CI run for the commit,
// as opposed to gh itself failing.
var errNoRun = errors.New("no CI run")

func findRun(root, sha string, wait bool, deadline time.Time, every time.Duration) (ciRun, error) {
	for {
		list, err := gh(root, "run", "list", "--commit", sha, "--workflow", "CI", "--limit", "1", "--json", "databaseId")
		if err != nil {
			return ciRun{}, err
		}
		var runs []ciRun
		if err := json.Unmarshal([]byte(list), &runs); err != nil {
			return ciRun{}, err
		}
		if len(runs) > 0 {
			return viewRun(root, runs[0].ID)
		}
		if !wait || time.Now().After(deadline) {
			return ciRun{}, fmt.Errorf("%w for %s yet (pushed?)", errNoRun, sha[:7])
		}
		sleep(max(every, time.Second))
	}
}

func viewRun(root string, id int64) (ciRun, error) {
	raw, err := gh(root, "run", "view", strconv.FormatInt(id, 10), "--json", "databaseId,attempt,headSha,status,conclusion,jobs")
	if err != nil {
		return ciRun{}, err
	}
	var r ciRun
	return r, json.Unmarshal([]byte(raw), &r)
}

// reportRun prints one line for the run and one per job that didn't
// succeed, with the failing tests of failed jobs (or, when none could be
// read, the log lines that say what failed) and, for cancelled ones, how
// long they usually take.
func reportRun(root string, run ciRun, out io.Writer) error {
	usual := map[string]int{}
	if needsUsual(run) {
		usual = usualMinutes(root)
	}
	reports := map[int64]jobReport{}
	for _, r := range runFailures(root, run) {
		reports[r.job.ID] = r
	}
	for _, line := range describeRun(run, usual, reports) {
		fmt.Fprintln(out, line)
	}
	if id := reusedRunID(root, run); id != 0 {
		fmt.Fprintf(out, "  the pull request's run %d tested this exact code; its result was reused\n", id)
	}
	if run.Status == "completed" && run.Conclusion != "success" {
		return errors.New("CI " + run.Conclusion)
	}
	return nil
}

func needsUsual(run ciRun) bool {
	for _, j := range run.Jobs {
		if j.Conclusion == "cancelled" || j.Conclusion == "timed_out" {
			return true
		}
	}
	return false
}

// usualMinutes is each job's duration in the last successful run that ran it,
// on any branch: main's runs mostly reuse a pull request's and skip the jobs.
// It stops at the first run that skipped nothing.
func usualMinutes(root string) map[string]int {
	usual := map[string]int{}
	list, err := gh(root, "run", "list", "--workflow", "CI", "--status", "success", "--limit", "10", "--json", "databaseId")
	if err != nil {
		return usual
	}
	var runs []ciRun
	if json.Unmarshal([]byte(list), &runs) != nil {
		return usual
	}
	for _, r := range runs {
		last, err := viewRun(root, r.ID)
		if err != nil {
			return usual
		}
		full := true
		for _, j := range last.Jobs {
			if j.Conclusion != "success" {
				full = false
			} else if _, seen := usual[j.Name]; !seen {
				usual[j.Name] = j.minutes()
			}
		}
		if full {
			break
		}
	}
	return usual
}

// describeRun numbers the failing tests across the run in job name order,
// as dev ci log and dev ci trace do.
func describeRun(run ciRun, usual map[string]int, reports map[int64]jobReport) []string {
	state := runState(run)
	ok, skipped, n := 0, 0, 0
	var lines []string
	for _, j := range sortedJobs(run.Jobs) {
		switch {
		case j.Conclusion == "success":
			ok++
		case j.Conclusion == "skipped":
			skipped++
		case j.Status != "completed":
			lines = append(lines, fmt.Sprintf("  … %s: %s", j.Name, j.Status))
		default:
			line := fmt.Sprintf("  ✗ %s: %s after %dm", j.Name, j.Conclusion, j.minutes())
			if isStuck(j, usual) {
				// Names the commit: the run needn't be HEAD's (--commit).
				commit := ""
				if len(run.HeadSHA) >= 7 {
					commit = "--commit " + run.HeadSHA[:7] + " "
				}
				line += fmt.Sprintf(" (usually %dm: likely a stuck runner; dev ci %s--rerun-failed)", usual[j.Name], commit)
			}
			lines = append(lines, line)
			r := reports[j.ID]
			for _, f := range r.failures {
				n++
				lines = append(lines, fmt.Sprintf("    %d. %s", n, failureHead(f)))
				if e := firstError(f); e != "" {
					lines = append(lines, "       "+e)
				}
			}
			for _, l := range r.lines {
				lines = append(lines, "    | "+l)
			}
		}
	}
	head := fmt.Sprintf("ci: %s, run %d: %d of %d jobs passed", state, run.ID, ok, len(run.Jobs)-skipped)
	if skipped > 0 {
		head += fmt.Sprintf(", %d skipped", skipped)
	}
	if n > 0 {
		lines = append(lines, fmt.Sprintf("  in full: dev ci log --run %d --failure N; e2e traces: dev ci trace --run %d --failure N", run.ID, run.ID))
	}
	return append([]string{head}, lines...)
}

var (
	// A --log-failed line is "<job>\t<step>\t<timestamp> <text>".
	logPrefix  = regexp.MustCompile(`^[^\t]*\t[^\t]*\t\S+Z ?`)
	failSignal = regexp.MustCompile(`(?i)(\berror\b|\bfail(ed|ure)?\b|✘|panic:|expected|received|timed out|exit code [1-9]|DATA RACE|^Vulnerability #|^(Found|Fixed) in:|below the recorded)`)
)

// failureLines keeps the lines of a failed job's log that say what failed,
// the last n of them, without the log's prefixes.
func failureLines(text string, n int) []string {
	var keep []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(plain(logPrefix.ReplaceAllString(line, "")))
		if line == "" || !failSignal.MatchString(line) || strings.HasPrefix(line, "##[group]") {
			continue
		}
		keep = append(keep, line)
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return keep
}
