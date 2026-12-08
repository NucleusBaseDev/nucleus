package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// claim is one In progress issue and who claimed it, as the skill read it
// from Nucleus (the tool never calls the Nucleus API).
type claim struct{ key, by string }

func cmdParallel(args []string, out io.Writer) error {
	fs := newFlags("parallel", "parallel --me <claimant> [--claims FILE|-]", out)
	me := fs.String("me", "", "this agent's claimant text, e.g. \"Claude Code on vk-mac, main\"")
	claimsPath := fs.String("claims", "", "file of claims, one \"KEY claimant\" per line; - reads stdin")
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
	return reportParallel(root, *me, claims, out)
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
// verdict last: "parallel: yes" means ship with --pr.
func reportParallel(root, me string, claims []claim, out io.Writer) error {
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
		if ok && !samePath(path, root) {
			signals = append(signals, "worktree: "+path)
		}
	}

	current, _ := output(root, "git", "rev-parse", "--abbrev-ref", "HEAD")
	branches, err := output(root, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return err
	}
	for _, b := range strings.Fields(branches) {
		if b == "main" || b == current {
			continue
		}
		// Only branches with work not on main count.
		if n, err := output(root, "git", "rev-list", "--count", "main.."+b); err == nil && n != "0" {
			signals = append(signals, fmt.Sprintf("branch: %s (%s commit(s) not on main)", b, n))
		}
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
