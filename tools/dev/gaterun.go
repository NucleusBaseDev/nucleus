package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Gate runs on one machine (AIO-16). Each `dev check`, `dev ship` and
// `dev e2e` records itself in the gates folder while it runs, so `dev
// parallel` can list them; full e2e runs take a machine-wide lock there, so
// two of them never share the cores their timeouts assume.

// A gateRun is one dev command running gates: the lock file and each run
// file hold one.
type gateRun struct {
	Path    string    `json:"path"`
	Command string    `json:"command"`
	PID     int       `json:"pid"`
	Since   time.Time `json:"since"`
}

func (r gateRun) String() string {
	return fmt.Sprintf("%s (%s, pid %d, since %s)", r.Path, r.Command, r.PID, r.Since.Local().Format("15:04:05"))
}

// lockStaleAfter is when a lock whose pid still exists is taken over anyway:
// no e2e run takes this long, so the pid was reused.
const lockStaleAfter = 3 * time.Hour

// lockPoll is how often a waiting run looks at the lock again.
const lockPoll = 2 * time.Second

// lockDenied is how long takeE2ELock retries when the lock can't be opened
// for lack of permission. On Windows creating a file whose removal is still
// pending answers "Access is denied", not "exists" (AIO-71); a folder that
// really can't be written still fails.
const lockDenied = 2 * time.Second

// gatesDir is NUCLEUS_GATES_DIR, else <user cache dir>/nucleus/gates.
func gatesDir() (string, error) {
	if d := os.Getenv("NUCLEUS_GATES_DIR"); d != "" {
		return d, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "gates"), nil
}

func lockFile(dir string) string { return filepath.Join(dir, "e2e.lock") }

// readRun reads a lock or run file; raw is its content, for a compare
// before removing it.
func readRun(p string) (gateRun, []byte, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return gateRun{}, nil, err
	}
	var r gateRun
	if err := json.Unmarshal(raw, &r); err != nil || r.PID == 0 {
		return gateRun{}, raw, fmt.Errorf("%s: not a gate run", p)
	}
	return r, raw, nil
}

// stale says whether a holder is gone: its process ended, or it is older
// than any run.
func (r gateRun) stale(now time.Time) bool {
	return !processAlive(r.PID) || now.Sub(r.Since) > lockStaleAfter
}

// removeIfSame removes p only while it still holds raw, so a run doesn't
// remove the lock another run has just taken.
func removeIfSame(p string, raw []byte) {
	if now, err := os.ReadFile(p); err == nil && string(now) == string(raw) {
		_ = removeRetry(p)
	}
}

// removeRetry removes p, retrying a few times: on Windows a file can't be
// removed while another process (a waiting run reading the lock) has it
// open. A file already gone is not an error.
func removeRetry(p string) error {
	var err error
	for i := 0; i < 5; i++ {
		if err = os.Remove(p); err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}

// takeE2ELock takes the machine-wide e2e lock for me. When another live run
// holds it, it prints one waiting line and waits, or with noWait returns
// errStopped naming the holder. A lock whose process is gone is taken over.
// The returned func releases the lock.
func takeE2ELock(dir string, me gateRun, noWait bool, poll time.Duration, out io.Writer) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	p := lockFile(dir)
	mine, err := json.Marshal(me)
	if err != nil {
		return nil, err
	}
	waited := false
	var denied time.Time // when opening the lock was first refused; zero: it wasn't
	for {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, werr := f.Write(mine)
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				_ = removeRetry(p)
				return nil, werr
			}
			return func() { removeIfSame(p, mine) }, nil
		}
		if errors.Is(err, fs.ErrPermission) {
			if denied.IsZero() {
				denied = time.Now()
			}
			if time.Since(denied) < lockDenied {
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		denied = time.Time{}
		held, raw, err := readRun(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue // released between the two calls
		case err != nil:
			// Being written, or garbage: garbage is taken over once it is old.
			if info, serr := os.Stat(p); serr == nil && time.Since(info.ModTime()) > 10*time.Second {
				removeIfSame(p, raw)
				continue
			}
		case held.PID == me.PID:
			// This process's own lock, left by an earlier gate of the same
			// command whose release failed (or by a run whose pid this one
			// reused): taking it back can't collide with another run.
			fmt.Fprintf(out, "taking back the e2e lock this process held: %s\n", held)
			removeIfSame(p, raw)
			continue
		case held.stale(time.Now()):
			fmt.Fprintf(out, "taking over the e2e lock of a run that ended: %s\n", held)
			removeIfSame(p, raw)
			continue
		case noWait:
			return nil, fmt.Errorf("%w: e2e is running in %s (--no-wait)", errStopped, held)
		case !waited:
			fmt.Fprintf(out, "waiting for e2e in %s\n", held)
			waited = true
		}
		time.Sleep(poll)
	}
}

// e2eLockHolder is the live run holding the e2e lock, if any.
func e2eLockHolder(dir string, now time.Time) (gateRun, bool) {
	r, _, err := readRun(lockFile(dir))
	if err != nil || r.stale(now) {
		return gateRun{}, false
	}
	return r, true
}

// registerRun records r in dir until the returned func is called.
func registerRun(dir string, r gateRun) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	p := filepath.Join(dir, "run-"+strconv.Itoa(r.PID)+".json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		return nil, err
	}
	return func() { removeIfSame(p, raw) }, nil
}

// gateRuns lists the runs in progress in dir, oldest first, and removes the
// files of runs that ended.
func gateRuns(dir string, now time.Time) []gateRun {
	matches, _ := filepath.Glob(filepath.Join(dir, "run-*.json"))
	var runs []gateRun
	for _, p := range matches {
		r, raw, err := readRun(p)
		if err != nil {
			continue
		}
		if r.stale(now) {
			removeIfSame(p, raw)
			continue
		}
		runs = append(runs, r)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].Since.Before(runs[j].Since) })
	return runs
}

// runOptions sets the gate-run fields of a command's checkOptions: where
// runs and the e2e lock live (none when the folder can't be found: the
// gates still run), and the command's name for other agents.
func runOptions(o checkOptions, command string, noWait bool) checkOptions {
	if dir, err := gatesDir(); err == nil {
		o.lockDir = dir
	}
	o.command, o.noWait = command, noWait
	return o
}

// --- per-run Playwright folders (AIO-22) ---

// newRunDir makes test-results/runs/<pid>-<time> for one Playwright run, so
// runs from one checkout never clear or rewrite each other's traces, data
// and session, and removes the folders of runs whose process has ended (as
// Playwright cleared its single folder before).
func newRunDir(root string, pid int, now time.Time) (string, error) {
	base := filepath.Join(root, "test-results", "runs")
	if entries, err := os.ReadDir(base); err == nil {
		for _, e := range entries {
			owner, _, _ := strings.Cut(e.Name(), "-")
			if n, err := strconv.Atoi(owner); err == nil && n != pid && !processAlive(n) {
				_ = os.RemoveAll(filepath.Join(base, e.Name()))
			}
		}
	}
	name := fmt.Sprintf("%d-%s", pid, now.UTC().Format("20060102T150405Z"))
	dir := filepath.Join(base, name)
	for n := 2; ; n++ {
		if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
			break
		}
		dir = filepath.Join(base, fmt.Sprintf("%s-%d", name, n))
	}
	return dir, os.MkdirAll(dir, 0o755)
}
