package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	//go:embed remote/install.sh
	installScript string
	//go:embed remote/rollback.sh
	rollbackScript string

	domainName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
)

// deployOptions are dev deploy's flags.
type deployOptions struct {
	ref      string // what to deploy; must be on origin/main
	noCI     bool   // skip the CI gate (a warning says so)
	force    bool   // allow repeats, downgrades and ranges without app changes
	issues   string // JSON issue metadata file, or - for stdin
	planOnly bool   // print the plan and stop
}

func cmdDeploy(args []string, out io.Writer) error {
	fs := newFlags("deploy", "deploy [--ref origin/main] [--no-ci] [--force] [--plan] [--issues FILE]", out)
	var o deployOptions
	fs.StringVar(&o.ref, "ref", "origin/main", "the commit to deploy; it must be on origin/main")
	fs.BoolVar(&o.noCI, "no-ci", false, "deploy without a successful CI run for the commit (prints a warning)")
	fs.BoolVar(&o.force, "force", false, "allow a repeat, downgrade or deployment with no app changes")
	fs.StringVar(&o.issues, "issues", "", "JSON array of issues (key, title, type) for release notes, or - for stdin after the plan")
	fs.BoolVar(&o.planOnly, "plan", false, "print the plan (commits, issues, CI run) and stop")
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() != 0 {
		return usageError{"deploy takes no arguments; the target comes from the configuration"}
	}
	cfg, err := loadConfig(configPath(), os.Getenv)
	if err != nil {
		return err
	}
	if err := cfg.need("NUCLEUS_SSH", "NUCLEUS_DOMAIN", "NUCLEUS_BACKUP_DIR"); err != nil {
		return err
	}
	if !domainName.MatchString(cfg.Domain) {
		return usageError{"NUCLEUS_DOMAIN must be a lowercase DNS name such as nucleus.example.com: " + cfg.Domain}
	}
	if !o.noCI {
		if err := githubAccount(); err != nil {
			return err
		}
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	defer catchInterrupt()()
	return deploy(root, cfg, o, out)
}

// deployPlan is what a deploy will do, decided before anything changes.
type deployPlan struct {
	sha      string // the commit to deploy
	previous string // the version production runs, or "" for none
	ciRun    string // the CI run id, or "skipped"
	issues   []releaseIssue
	skip     bool // no app changes
}

// runningVersionCmd prints the installed binary's version, or nothing.
const runningVersionCmd = "if [ -x /usr/local/bin/nucleus ]; then /usr/local/bin/nucleus version; fi"

// deploy plans the deploy (commit on origin/main, its CI run, what
// production runs), builds that commit linux/amd64 in a clean temporary
// worktree, backs up production, uploads, installs and restarts, then checks
// /healthz over HTTPS. When the new binary does not come up, it restores the
// previous one and says so. It installs no packages on the VM.
func deploy(root string, cfg config, o deployOptions, out io.Writer) error {
	plan, err := planDeploy(root, o, func() (string, error) { return cfg.remote(runningVersionCmd) }, out)
	if err != nil || o.planOnly || plan.skip {
		return err
	}
	if len(plan.issues) > 0 && o.issues != "" {
		if err := readIssueDetails(o.issues, plan.issues, os.Stdin, out); err != nil {
			return fmt.Errorf("release notes: %w", err)
		}
	}
	return withWorktree(root, plan.sha, func(wt string) error {
		version, err := buildIn(root, wt, plan.sha, out)
		if err != nil {
			return err
		}
		set, err := backup(cfg, out)
		if err != nil {
			return fmt.Errorf("backup failed, nothing deployed: %w", err)
		}
		if err := release(wt, cfg, set, out); err != nil {
			return err
		}
		previous := plan.previous
		if previous == "" {
			previous = "none"
		}
		fmt.Fprintf(out, "deployed: %s\nprevious: %s\nbackup: %s\nci run: %s\n", version, previous, filepath.Base(set), plan.ciRun)
		writeReleasePage(out, plan, version, filepath.Base(set), time.Now().UTC())
		return nil
	})
}

// planDeploy fetches origin/main, resolves the commit, reads the running version,
// checks whether a deploy is needed, verifies CI and prints the plan. Every
// refusal comes before anything changes.
func planDeploy(root string, o deployOptions, running func() (string, error), out io.Writer) (deployPlan, error) {
	var p deployPlan
	fmt.Fprintln(out, "==> fetching origin main")
	if _, err := output(root, "git", "fetch", "--quiet", "origin", "main"); err != nil {
		return p, err
	}
	sha, err := resolveRef(root, o.ref)
	if err != nil {
		return p, err
	}
	p.sha = sha
	short := sha[:7]

	v, err := running()
	if err != nil {
		return p, fmt.Errorf("%w: could not read the running version over SSH, nothing changed; check NUCLEUS_SSH, NUCLEUS_SSH_KEY and NUCLEUS_SSH_OPTS (%s) and that the VM answers: %v", errStopped, configPath(), err)
	}
	p.previous = strings.TrimSpace(v)
	from, dirty, known := runningCommit(root, p.previous)
	if known && !dirty && from == sha && !o.force {
		return p, fmt.Errorf("%w: production already runs %s (%s); use --force to deploy it again", errStopped, short, p.previous)
	}

	if known && from != sha {
		if _, err := output(root, "git", "merge-base", "--is-ancestor", from, sha); err != nil {
			back, _ := output(root, "git", "rev-list", "--count", sha+".."+from)
			fmt.Fprintf(out, "==> plan: DOWNGRADE: production runs %s, which %s is not built on; deploying drops %s commit(s) it has\n", p.previous, short, back)
			if !o.force {
				return p, fmt.Errorf("%w: %s would downgrade production from %s; use --force to deploy it anyway", errStopped, short, p.previous)
			}
		}
	}

	if known && !o.force && !dirty {
		changed, err := appChanged(root, from+".."+sha)
		if err != nil {
			return p, err
		}
		if !changed {
			p.skip = true
			fmt.Fprintln(out, "nothing to deploy: no app changes")
			return p, nil
		}
	}

	ciLine := ""
	if o.noCI {
		fmt.Fprintf(out, "warning: CI skipped for %s (--no-ci)\n", short)
		p.ciRun = "skipped"
	} else {
		run, err := ciGate(root, sha)
		if err != nil {
			return p, err
		}
		p.ciRun = strconv.FormatInt(run.ID, 10)
		ciLine = fmt.Sprintf("  CI: run %d %s", run.ID, run.Conclusion)
	}

	switch {
	case p.previous == "":
		fmt.Fprintf(out, "==> plan: deploying none..%s\n", short)
	case !known:
		fmt.Fprintf(out, "==> plan: deploying %s..%s: commit count unknown\n", p.previous, short)
	default:
		span := from + ".." + sha
		log, err := output(root, "git", "log", "--reverse", "--format=%cs%x09%s", span)
		if err != nil {
			return p, err
		}
		notes, n := parseIssues(log, true)
		p.issues = notes
		var keys []string
		for _, issue := range notes {
			keys = append(keys, issue.key)
		}
		fmt.Fprintf(out, "==> plan: deploying %s..%s: %d commit(s)\n", p.previous, short, n)
		issues := "none"
		if len(keys) > 0 {
			issues = strings.Join(keys, ", ")
		}
		fmt.Fprintln(out, "  issues: "+issues)
	}
	if ciLine != "" {
		fmt.Fprintln(out, ciLine)
	}
	return p, nil
}

// Inspect each commit, including both sides of renames and changes later
// reverted. Gate runners require all tests but still ship only in the dev tool.
func appChanged(root, span string) (bool, error) {
	paths, err := output(root, "git", "log", "--format=", "--name-only", "--no-renames", "--diff-merges=first-parent", "-z", span)
	if err != nil {
		return false, err
	}
	for _, path := range strings.Split(paths, "\x00") {
		if path != "" && !strings.HasPrefix(path, "tools/dev/") && pathScope(path) == scopeAll {
			return true, nil
		}
	}
	return false, nil
}

// resolveRef is the full commit id of ref, which must be on origin/main.
func resolveRef(root, ref string) (string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", usageError{fmt.Sprintf("--ref %q is not a commit", ref)}
	}
	sha, err := output(root, "git", "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if err != nil || !fullSHA.MatchString(sha) {
		return "", usageError{fmt.Sprintf("--ref %s is not a commit", ref)}
	}
	if _, err := output(root, "git", "merge-base", "--is-ancestor", sha, "origin/main"); err != nil {
		return "", fmt.Errorf("%w: %s (%s) is not on origin/main; deploy only what is pushed to main", errStopped, ref, sha[:7])
	}
	return sha, nil
}

// ciGate is the commit's CI run; anything but a completed, successful run
// stops the deploy.
func ciGate(root, sha string) (ciRun, error) {
	run, err := findRun(root, sha, false, time.Now(), 0)
	switch {
	case errors.Is(err, errNoRun):
		return run, fmt.Errorf("%w: GitHub has no CI run for %s yet (pushed? dev ci --wait --commit %s; --no-ci skips this check)", errStopped, sha[:7], sha[:7])
	case err != nil:
		return run, fmt.Errorf("%w: could not ask GitHub for the CI run of %s: gh failed (check gh auth status, NUCLEUS_GH_USER and the network): %v", errStopped, sha[:7], err)
	}
	if run.Status != "completed" {
		return run, fmt.Errorf("%w: CI run %d for %s is %s; wait for it: dev ci --wait --commit %s", errStopped, run.ID, sha[:7], run.Status, sha[:7])
	}
	if run.Conclusion != "success" {
		return run, fmt.Errorf("%w: CI run %d for %s ended in %s", errStopped, run.ID, sha[:7], run.Conclusion)
	}
	return run, nil
}

var (
	describeHex = regexp.MustCompile(`-g([0-9a-f]{4,64})$`)
	versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// runningCommit resolves a version that `git describe --tags --always
// --dirty` printed to a commit in root. dirty says the binary was built from
// a changed tree, so it is never the same commit; known is false when the
// version names no commit here (empty, "dev", unknown).
func runningCommit(root, v string) (sha string, dirty, known bool) {
	v, dirty = strings.CutSuffix(v, "-dirty")
	if m := describeHex.FindStringSubmatch(v); m != nil {
		v = m[1]
	}
	if !versionName.MatchString(v) {
		return "", dirty, false
	}
	sha, err := output(root, "git", "rev-parse", "--verify", "--quiet", v+"^{commit}")
	if err != nil || !fullSHA.MatchString(sha) {
		return "", dirty, false
	}
	return sha, dirty, true
}

// deployBuildDir is where the temporary build worktrees go.
var deployBuildDir = func() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "deploy"), nil
}

// withWorktree checks sha out into a temporary worktree, runs fn in it, and
// removes the worktree whatever fn returns. The tool catches Ctrl-C
// (catchInterrupt), so the removal runs then too.
func withWorktree(root, sha string, fn func(wt string) error) (err error) {
	parent, err := deployBuildDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	removeStaleBuilds(root, parent)
	dir, err := os.MkdirTemp(parent, "build-")
	if err != nil {
		return err
	}
	defer func() {
		_, _ = output(root, "git", "worktree", "remove", "--force", dir)
		if aerr := os.RemoveAll(dir); aerr != nil {
			err = errors.Join(err, fmt.Errorf("could not remove the build worktree %s: %w", dir, aerr))
		}
		_, _ = output(root, "git", "worktree", "prune")
	}()
	if _, err := output(root, "git", "worktree", "add", "--quiet", "--detach", dir, sha); err != nil {
		return err
	}
	return fn(dir)
}

// removeStaleBuilds removes the build worktrees a killed run left in parent
// (a deploy never runs twice at once), so dev parallel doesn't report them.
func removeStaleBuilds(root, parent string) {
	entries, _ := os.ReadDir(parent)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "build-") {
			continue
		}
		dir := filepath.Join(parent, e.Name())
		_, _ = output(root, "git", "worktree", "remove", "--force", dir)
		_ = os.RemoveAll(dir)
	}
	_, _ = output(root, "git", "worktree", "prune")
}

const deployBin = "bin/nucleus-linux-amd64"

// webBuildSteps installs the web dependencies and builds the web app.
func webBuildSteps(root string, w io.Writer) error {
	if err := webDeps(root, w); err != nil {
		return err
	}
	return webBuild(root, w)
}

// buildIn builds the linux/amd64 binary in the worktree wt and returns its
// version. The web build is reused when one is kept for sha. The log goes
// to test-results/dev/deploy-build.log in the checkout root.
func buildIn(root, wt, sha string, out io.Writer) (string, error) {
	logPath := filepath.Join(root, "test-results", "dev", "deploy-build.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return "", err
	}
	var buildLog bytes.Buffer
	defer func() { _ = os.WriteFile(logPath, buildLog.Bytes(), 0o644) }()
	fail := func(err error) (string, error) {
		for _, line := range tail(buildLog.Bytes(), 20) {
			fmt.Fprintln(out, "  | "+line)
		}
		return "", fmt.Errorf("build failed, nothing deployed (log: test-results/dev/deploy-build.log): %w", err)
	}
	cache, err := webCacheDir()
	if err != nil {
		return "", err
	}
	if err := webBuildFor(wt, sha, cache, webBuildSteps, &buildLog, out); err != nil {
		return fail(err)
	}
	status, err := output(wt, "git", "status", "--porcelain")
	if err != nil {
		return "", err
	}
	if status != "" {
		return "", fmt.Errorf("%w: the build worktree is not clean after the web build, nothing deployed:\n%s", errStopped, status)
	}
	version, err := output(wt, "git", "describe", "--tags", "--always", "--dirty")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(out, "==> building linux/amd64 %s\n", version)
	if err := goBuild(wt, deployBin, []string{"GOOS=linux", "GOARCH=amd64"}, &buildLog); err != nil {
		return fail(err)
	}
	return version, nil
}

// release uploads the binary and unit from the worktree wt, installs and
// restarts, checks health, and rolls back when the new binary does not come
// up.
func release(wt string, cfg config, set string, out io.Writer) error {
	fmt.Fprintf(out, "==> copying to %s\n", cfg.SSH)
	stage, err := cfg.remote("mktemp -d")
	if err != nil {
		return err
	}
	if !tmpPath.MatchString(stage) {
		return fmt.Errorf("the VM answered mktemp with an unexpected path: %q", stage)
	}
	defer func() { _, _ = cfg.remote("rm -rf " + stage) }()
	scpArgs := append(append([]string{"-q"}, cfg.sshArgs()...),
		filepath.Join(wt, filepath.FromSlash(deployBin)), filepath.Join(wt, "deploy", "nucleus.service"), cfg.SSH+":"+stage+"/")
	if _, err := output("", "scp", scpArgs...); err != nil {
		return err
	}

	fmt.Fprintln(out, "==> installing")
	installOut, ierr := cfg.script(installScript, stage, cfg.Domain)
	printIndented(out, installOut)
	if ierr == nil {
		fmt.Fprintf(out, "==> checking https://%s/healthz\n", cfg.Domain)
		if ierr = healthy(cfg, 12, 5*time.Second); ierr == nil {
			fmt.Fprintf(out, "==> ok: https://%s is serving with a valid certificate\n", cfg.Domain)
			return nil
		}
	}

	if !strings.Contains(installOut, "previous: nucleus ") {
		return fmt.Errorf("deploy failed and there is no previous binary to roll back to: %w", ierr)
	}
	fmt.Fprintln(out, "==> rolling back to the previous binary")
	rbOut, rerr := cfg.script(rollbackScript, cfg.Domain)
	printIndented(out, rbOut)
	if rerr == nil {
		rerr = healthy(cfg, 6, 5*time.Second)
	}
	if rerr != nil {
		return rollbackFailure(ierr, rerr, rbOut, set, cfg.SSH)
	}
	return fmt.Errorf("deploy failed and was rolled back; production runs the previous binary: %w", ierr)
}

// rollbackFailure explains a rollback that did not bring the service back.
// When the previous binary refused data the new binary had already migrated,
// the binary alone cannot recover, so it names the verified backup set and
// the restore steps. It never restores anything: production data stays as it
// is until the owner decides.
func rollbackFailure(ierr, rerr error, rbOut, set, ssh string) error {
	if !strings.HasPrefix(rbOut, "schema-newer:") && !strings.Contains(rbOut, "\nschema-newer:") {
		return fmt.Errorf("deploy failed (%v) and the rollback failed too: %w; check: ssh %s sudo journalctl -u nucleus -n 50", ierr, rerr, ssh)
	}
	return fmt.Errorf("deploy failed (%v) and the rollback FAILED: the new binary already migrated the data, so the previous binary cannot open it. "+
		"Production data was not touched. Verified pre-upgrade backup set (checksums checked before the deploy): %s. "+
		"To recover, once you decide to: stop the service (ssh %s sudo systemctl stop nucleus), copy the set to the VM, "+
		"move the migrated data aside (sudo mv /var/lib/nucleus /var/lib/nucleus.migrated; restore needs an empty folder), run `sudo -u nucleus /usr/local/bin/nucleus restore --data /var/lib/nucleus <set>` with the previous binary, then start the service. "+
		"Restoring discards data written since the backup. Or redeploy a fixed newer binary", ierr, set, ssh)
}

// script runs a bash script on the VM as root with the given arguments and
// returns its combined output. Arguments are checked by the callers (a
// mktemp path, a DNS name), so they need no quoting.
func (c config) script(body string, args ...string) (string, error) {
	cmd := exec.Command("ssh", append(c.sshArgs(), c.SSH, "sudo bash -s -- "+strings.Join(args, " "))...)
	// A Windows checkout may have CRLF line endings; bash needs LF.
	cmd.Stdin = strings.NewReader(strings.ReplaceAll(body, "\r\n", "\n"))
	var b bytes.Buffer
	cmd.Stdout, cmd.Stderr = &b, &b
	err := cmd.Run()
	return strings.ReplaceAll(b.String(), "\r", ""), err
}

// healthy asks the VM itself for https://<domain>/healthz (so local DNS does
// not matter), with a valid certificate, up to tries times.
func healthy(c config, tries int, wait time.Duration) error {
	check := fmt.Sprintf("curl -sf --max-time 20 --resolve %[1]s:443:127.0.0.1 https://%[1]s/healthz >/dev/null", c.Domain)
	var err error
	for i := 0; i < tries; i++ {
		if i > 0 {
			time.Sleep(wait)
		}
		if _, err = c.remote(check); err == nil {
			return nil
		}
	}
	return errors.Join(fmt.Errorf("https://%s/healthz did not answer with a valid certificate", c.Domain), err)
}

func printIndented(out io.Writer, s string) {
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line != "" {
			fmt.Fprintln(out, "  "+line)
		}
	}
}
