package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// dev e2e --at (AIO-27): the same specs against another commit, to see
// whether a failure was there before the batch. The commit is checked out
// into a temporary worktree under the user cache folder, built there and
// run with its own port and Playwright folder, so it can run beside the
// agent's checkout and never touches its build or test-results/. The
// worktree is removed afterwards, also on a failure or Ctrl-C; the gate log
// is kept in the cache for dev log e2e --at.

// e2eAtDir is <user cache dir>/nucleus/e2e-at: trees/ holds the worktrees,
// logs/ the gate logs.
var e2eAtDir = func() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "e2e-at"), nil
}

// e2eAtLogsKept is how many --at runs' logs are kept.
const e2eAtLogsKept = 10

// atCommit is the commit --at names.
func atCommit(root, ref string) (string, error) { return resolveCommit(root, "--at", ref) }

// fetchOriginRef fetches when ref is one of origin's branches, so it names
// the remote's commit as it is now; a failed fetch is only a note.
func fetchOriginRef(root, ref string, out io.Writer) {
	if !strings.HasPrefix(ref, "origin/") {
		return
	}
	if _, err := output(root, "git", "fetch", "--quiet", "origin"); err != nil {
		fmt.Fprintf(out, "note: fetch failed, %s may be old: %v\n", ref, err)
	}
}

// resolveCommit is the full commit id of ref (main, origin/main, a sha,
// HEAD~1) in root's repository; flag names the option in the error.
func resolveCommit(root, flag, ref string) (string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", usageError{fmt.Sprintf("%s %q: want a commit, such as origin/main, a sha or HEAD~1", flag, ref)}
	}
	sha, err := output(root, "git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || !fullSHA.MatchString(sha) {
		return "", usageError{fmt.Sprintf("%s %s: not a commit in this repository", flag, ref)}
	}
	return sha, nil
}

var hexPrefix = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// refLabel names the commit in the output: "origin/main 1a2b3c4", or just
// the short sha when the ref is one.
func refLabel(ref, sha string) string {
	short := sha[:7]
	if hexPrefix.MatchString(ref) && strings.HasPrefix(sha, ref) {
		return short
	}
	return ref + " " + short
}

// isE2EAtTree says whether path is one of dev e2e --at's worktrees, which
// are no other agent's work.
func isE2EAtTree(path string) bool {
	dir, err := e2eAtDir()
	if err != nil {
		return false
	}
	return samePath(filepath.Dir(filepath.FromSlash(path)), filepath.Join(dir, "trees"))
}

// withAtWorktree checks sha out into a new worktree under trees/, named
// after this process, runs fn in it with a log folder of the same name, and
// removes the worktree whatever fn does (returns, fails or panics). The
// caller catches Ctrl-C (catchInterrupt), so the removal runs then too.
// Worktrees of runs whose process has ended are removed first; a live
// parallel run's are left alone.
func withAtWorktree(root, sha string, fn func(wt, logDir string) error) (err error) {
	base, err := e2eAtDir()
	if err != nil {
		return err
	}
	trees, logs := filepath.Join(base, "trees"), filepath.Join(base, "logs")
	for _, d := range []string{trees, logs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	removeStaleAtTrees(root, trees)
	dir, err := os.MkdirTemp(trees, strconv.Itoa(os.Getpid())+"-")
	if err != nil {
		return err
	}
	logDir := filepath.Join(logs, time.Now().UTC().Format("20060102T150405Z")+"-"+filepath.Base(dir))
	defer func() {
		if rerr := removeAtTree(root, dir); rerr != nil {
			err = errors.Join(err, rerr)
		}
		_ = pruneAtLogs(logs, e2eAtLogsKept)
	}()
	if _, err := output(root, "git", "worktree", "add", "--quiet", "--detach", dir, sha); err != nil {
		return err
	}
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return err
	}
	return fn(dir, logDir)
}

// removeAtTree removes a worktree and its folder. On Windows the test
// server may hold its binary for a moment after Playwright stops it, so the
// folder's removal is retried.
func removeAtTree(root, dir string) error {
	_, _ = output(root, "git", "worktree", "remove", "--force", dir)
	var err error
	for i := 0; i < 10; i++ {
		if err = os.RemoveAll(dir); err == nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	_, _ = output(root, "git", "worktree", "prune")
	if err != nil {
		return fmt.Errorf("could not remove the --at worktree %s: %w", dir, err)
	}
	return nil
}

// removeStaleAtTrees removes the worktrees of --at runs whose process ended
// (a killed run); folder names start with the pid.
func removeStaleAtTrees(root, trees string) {
	entries, _ := os.ReadDir(trees)
	for _, e := range entries {
		owner, _, _ := strings.Cut(e.Name(), "-")
		if pid, err := strconv.Atoi(owner); err == nil && pid != os.Getpid() && !processAlive(pid) {
			_ = removeAtTree(root, filepath.Join(trees, e.Name()))
		}
	}
}

// pruneAtLogs keeps the newest keep log folders; names start with the UTC
// time, so they sort by age.
func pruneAtLogs(logs string, keep int) error {
	names, err := atLogNames(logs)
	if err != nil {
		return err
	}
	for len(names) > keep {
		if err := os.RemoveAll(filepath.Join(logs, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

func atLogNames(logs string) ([]string, error) {
	entries, err := os.ReadDir(logs)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// lastAtLogDir is the log folder of the newest dev e2e --at run.
func lastAtLogDir() (string, error) {
	base, err := e2eAtDir()
	if err != nil {
		return "", err
	}
	logs := filepath.Join(base, "logs")
	names, err := atLogNames(logs)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(names) == 0 {
		return "", usageError{"no dev e2e --at run recorded"}
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(logs, names[len(names)-1]), nil
}

// atBuild builds the app in the worktree: the web build kept for the
// commit when there is one (webcache.go), else a fresh one, then the binary.
func atBuild(sha, bin string) func(string, io.Writer) error {
	return func(wt string, w io.Writer) error {
		cache, err := webCacheDir()
		if err != nil {
			return err
		}
		if err := webBuildFor(wt, sha, cache, webBuild, w, w); err != nil {
			return err
		}
		return goBuild(wt, bin, nil, w)
	}
}

// e2eAt runs the e2e tasks pw in a temporary worktree of ref.
func e2eAt(root, ref string, run e2eRun, pw []string, bin string, out io.Writer) error {
	fetchOriginRef(root, ref, out)
	if ref == "main" {
		fmt.Fprintln(out, "note: --at main uses the local main as it is; use origin/main for the remote's")
	}
	sha, err := atCommit(root, ref)
	if err != nil {
		return err
	}
	label := refLabel(ref, sha)
	defer catchInterrupt()()
	return withAtWorktree(root, sha, func(wt, logDir string) error {
		fmt.Fprintf(out, "==> e2e at %s in a temporary worktree: %s\n", label, wt)
		// The worktree's own list of failed tests (e2eTask) goes here.
		if err := os.MkdirAll(filepath.Join(wt, "test-results", "dev"), 0o755); err != nil {
			return err
		}
		tasks := map[string][]task{"e2e": {
			{label: "npm ci", run: webDeps},
			{label: "build " + bin + " at " + label, run: atBuild(sha, bin)},
			e2eTask(run, pw...),
		}}
		o := runOptions(checkOptions{gates: []string{"e2e"}, showCounts: true, tail: 30, logDir: logDir, logFlag: " --at"}, "dev e2e --at "+ref, false)
		if err := runCheck(wt, tasks, o, out); err != nil {
			return fmt.Errorf("e2e at %s: %w", label, err)
		}
		fmt.Fprintf(out, "e2e at %s: ok\n", label)
		return nil
	})
}
