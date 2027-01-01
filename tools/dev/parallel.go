package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// claim is a claimed issue and its claim's holder and place ("Claude Code on
// vk-mac, main"; a person's may have no place), as the skill read them from
// Nucleus: the tool never calls the Nucleus API.
type claim struct{ key, by string }

func cmdParallel(args []string, out io.Writer) error {
	fs := newFlags("parallel", "parallel --me <claimant> [--claims FILE|-]", out)
	me := fs.String("me", "", "this agent's claimant text, e.g. \"Claude Code on vk-mac, main\"")
	claimsPath := fs.String("claims", "", "file of claims, one \"KEY holder, place\" per line; - reads stdin")
	staleDays := fs.Int("stale-days", 2, "a branch whose newest commit is older than this many days is stale, not a signal")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if *me == "" {
		return usageError{"--me is required"}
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
		var err error
		if claims, err = readClaims(r); err != nil {
			return err
		}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	if err := reportGateRuns(root, time.Now(), out); err != nil {
		return err
	}
	return reportParallel(root, *me, claims, time.Duration(*staleDays)*24*time.Hour, time.Now(), out)
}

// reportGateRuns lists the gate runs in progress on this machine (AIO-16),
// so nobody needs ps or lsof to see whether e2e is running.
func reportGateRuns(root string, now time.Time, out io.Writer) error {
	dir, err := gatesDir()
	if err != nil {
		return nil
	}
	return listGateRuns(dir, root, now, out)
}

// listGateRuns prints one line per gate run in progress in dir; the one
// holding the e2e lock is marked.
func listGateRuns(dir, root string, now time.Time, out io.Writer) error {
	holder, locked := e2eLockHolder(dir, now)
	for _, r := range gateRuns(dir, now) {
		where := "gate run"
		if samePath(r.Path, root) {
			where = "gate run (this checkout)"
		}
		e2e := ""
		if locked && holder.PID == r.PID {
			e2e = ", running e2e"
		}
		fmt.Fprintf(out, "%s: %s%s\n", where, r, e2e)
	}
	return nil
}

func readClaims(r io.Reader) ([]claim, error) {
	var claims []claim
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, by, _ := strings.Cut(line, " ")
		claims = append(claims, claim{key: key, by: strings.TrimSpace(by)})
	}
	return claims, sc.Err()
}

// reportParallel prints what suggests another agent is working, and the
// verdict last: "parallel: yes" means ship with --pr. A branch counts only
// when it holds work that is not on main by patch (so a rebased and merged
// branch doesn't) and its newest commit is younger than staleAfter. Merged
// and stale branches are listed as notes for the owner to delete (AIO-15).
func reportParallel(root, me string, claims []claim, staleAfter time.Duration, now time.Time, out io.Writer) error {
	var signals []string
	for _, c := range claims {
		if c.by == "" || !strings.Contains(strings.ToLower(c.by), strings.ToLower(me)) {
			by := c.by
			if by == "" {
				by = "unknown claimant"
			}
			signals = append(signals, fmt.Sprintf("claim: %s by %s", c.key, by))
		}
	}

	wt, err := output(root, "git", "worktree", "list", "--porcelain")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(wt, "\n") {
		path, ok := strings.CutPrefix(line, "worktree ")
		if ok && !samePath(path, root) && !isDeployBuild(path) && !isE2EAtTree(path) {
			signals = append(signals, "worktree: "+path)
		}
	}

	current, _ := output(root, "git", "rev-parse", "--abbrev-ref", "HEAD")
	branches, err := output(root, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return err
	}
	var notes []string
	for _, b := range strings.Fields(branches) {
		if b == "main" || b == current {
			continue
		}
		n, err := output(root, "git", "rev-list", "--count", "main.."+b)
		if err != nil || n == "0" {
			continue
		}
		// git cherry marks a commit "-" when an equal patch is on main.
		cherry, err := output(root, "git", "cherry", "main", b)
		if err != nil {
			return err
		}
		unmerged := 0
		for _, line := range strings.Split(cherry, "\n") {
			if strings.HasPrefix(line, "+") {
				unmerged++
			}
		}
		if unmerged == 0 {
			notes = append(notes, fmt.Sprintf("merged branch: %s (its commits are on main; delete it)", b))
			continue
		}
		ct, err := output(root, "git", "log", "-1", "--format=%ct", b)
		if err != nil {
			return err
		}
		secs, err := strconv.ParseInt(strings.TrimSpace(ct), 10, 64)
		if err != nil {
			return fmt.Errorf("branch %s: commit time %q: %w", b, ct, err)
		}
		if age := now.Sub(time.Unix(secs, 0)); age > staleAfter {
			notes = append(notes, fmt.Sprintf("stale branch: %s (%d commit(s) not on main, newest %d day(s) old; delete it if abandoned)", b, unmerged, int(age.Hours()/24)))
			continue
		}
		signals = append(signals, fmt.Sprintf("branch: %s (%d commit(s) not on main)", b, unmerged))
	}

	for _, n := range notes {
		fmt.Fprintln(out, "note: "+n)
	}
	for _, s := range signals {
		fmt.Fprintln(out, s)
	}
	if len(signals) > 0 {
		fmt.Fprintln(out, "parallel: yes (ship with --pr)")
	} else {
		fmt.Fprintln(out, "parallel: no (ship to main)")
	}
	return nil
}

// isDeployBuild says whether path is one of dev deploy's temporary build
// worktrees, which are no other agent's work.
func isDeployBuild(path string) bool {
	parent, err := deployBuildDir()
	if err != nil {
		return false
	}
	return samePath(filepath.Dir(filepath.FromSlash(path)), parent) && strings.HasPrefix(filepath.Base(path), "build-")
}

// samePath compares two paths after resolving links; case is ignored, as on
// the macOS and Windows file systems.
func samePath(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return strings.EqualFold(resolve(filepath.FromSlash(a)), resolve(b))
}
