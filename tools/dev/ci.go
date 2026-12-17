package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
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
	Status     string  `json:"status"`
	Conclusion string  `json:"conclusion"`
	Jobs       []ciJob `json:"jobs"`
}

// gh runs the GitHub CLI in the repo; it uses the account gh is signed in
// with.
var gh = func(root string, args ...string) (string, error) { return output(root, "gh", args...) }

func cmdCI(args []string, out io.Writer) error {
	fs := newFlags("ci", "ci [--wait] [--rerun-failed] [--timeout 45m]", out)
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
	sha, err := output(root, "git", "rev-parse", "HEAD")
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
		time.Sleep(max(*every, time.Second)) // let the run leave "completed"
		run.Status = "requested"
	}
	for misses := 0; *wait && run.Status != "completed"; {
		if time.Now().After(deadline) {
			return fmt.Errorf("run %d still %s after %s", run.ID, run.Status, *timeout)
		}
		time.Sleep(max(*every, time.Second))
		next, err := viewRun(root, run.ID)
		if err != nil {
			// GitHub's API answers 502 now and then; only a run of
			// errors ends the wait.
			if misses++; misses == 5 {
				return err
			}
			continue
		}
		run, misses = next, 0
	}
	return reportRun(root, run, out)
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
		time.Sleep(max(every, time.Second))
	}
}

func viewRun(root string, id int64) (ciRun, error) {
	raw, err := gh(root, "run", "view", strconv.FormatInt(id, 10), "--json", "databaseId,status,conclusion,jobs")
	if err != nil {
		return ciRun{}, err
	}
	var r ciRun
	return r, json.Unmarshal([]byte(raw), &r)
}

// reportRun prints one line for the run and one per job that didn't
// succeed, with the failure lines of failed jobs and, for cancelled ones,
// how long they usually take.
func reportRun(root string, run ciRun, out io.Writer) error {
	usual := map[string]int{}
	if needsUsual(run) {
		usual = usualMinutes(root)
	}
	logs := map[int64][]string{}
	for _, j := range run.Jobs {
		if j.Conclusion == "failure" {
			text, err := gh(root, "run", "view", "--job", strconv.FormatInt(j.ID, 10), "--log-failed")
			if err == nil {
				logs[j.ID] = failureLines(text, 15)
			}
		}
	}
	for _, line := range describeRun(run, usual, logs) {
		fmt.Fprintln(out, line)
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

// usualMinutes is each job's duration in the last successful run on main.
func usualMinutes(root string) map[string]int {
	usual := map[string]int{}
	list, err := gh(root, "run", "list", "--branch", "main", "--workflow", "CI", "--status", "success", "--limit", "1", "--json", "databaseId")
	if err != nil {
		return usual
	}
	var runs []ciRun
	if json.Unmarshal([]byte(list), &runs) != nil || len(runs) == 0 {
		return usual
	}
	last, err := viewRun(root, runs[0].ID)
	if err != nil {
		return usual
	}
	for _, j := range last.Jobs {
		usual[j.Name] = j.minutes()
	}
	return usual
}

func describeRun(run ciRun, usual map[string]int, logs map[int64][]string) []string {
	state := run.Conclusion
	if run.Status != "completed" {
		state = run.Status
	}
	ok := 0
	var lines []string
	jobs := append([]ciJob(nil), run.Jobs...)
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].Name < jobs[b].Name })
	for _, j := range jobs {
		switch {
		case j.Conclusion == "success" || j.Conclusion == "skipped":
			ok++
		case j.Status != "completed":
			lines = append(lines, fmt.Sprintf("  … %s: %s", j.Name, j.Status))
		default:
			line := fmt.Sprintf("  ✗ %s: %s after %dm", j.Name, j.Conclusion, j.minutes())
			if u, seen := usual[j.Name]; seen && (j.Conclusion == "cancelled" || j.Conclusion == "timed_out") {
				line += fmt.Sprintf(" (usually %dm: likely a stuck runner; dev ci --rerun-failed)", u)
			}
			lines = append(lines, line)
			for _, l := range logs[j.ID] {
				lines = append(lines, "    | "+l)
			}
		}
	}
	head := fmt.Sprintf("ci: %s, run %d: %d of %d jobs passed", state, run.ID, ok, len(run.Jobs))
	return append([]string{head}, lines...)
}

var (
	// A --log-failed line is "<job>\t<step>\t<timestamp> <text>".
	logPrefix  = regexp.MustCompile(`^[^\t]*\t[^\t]*\t\S+Z ?`)
	failSignal = regexp.MustCompile(`(?i)(\berror\b|\bfail(ed|ure)?\b|✘|panic:|expected|received|timed out|exit code [1-9])`)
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
