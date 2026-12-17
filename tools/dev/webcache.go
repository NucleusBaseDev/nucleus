package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Web build reuse (AIO-37): the web app is built once per commit. `dev
// check`'s build gate (on a clean tree) and `dev deploy`'s own web build keep
// the result in the user cache folder, stamped with the commit, and a deploy
// of that exact commit copies it instead of running npm ci and the build.

// Tested-code stamps (AIO-48) use the same folders: a tree hash names the exact
// code `dev check` tested, and its stamp lists the gates that passed. A web
// build kept for that tree is promoted to the commit when ship skips its gates.

// webCacheKeep is how many builds (commits' and trees') are kept.
const webCacheKeep = 6

// fullSHA is a full commit id; only such a name is used as a cache path.
var fullSHA = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// webStamp says which commit a kept web build is from, and whether the tree
// it was built from was clean (only a clean one is reused).
type webStamp struct {
	Commit  string    `json:"commit"` // the commit or tree hash the folder is named by
	Clean   bool      `json:"clean"`
	BuiltAt time.Time `json:"builtAt"`
	// Gates passed `dev check` on the tree this folder is named by; empty for
	// a commit's stamp (AIO-48).
	Gates     []string  `json:"gates,omitempty"`
	CheckedAt time.Time `json:"checkedAt,omitempty"`
}

// webCacheDir is NUCLEUS_WEB_CACHE_DIR, else <user cache dir>/nucleus/web-build.
func webCacheDir() (string, error) {
	if d := os.Getenv("NUCLEUS_WEB_CACHE_DIR"); d != "" {
		return d, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "web-build"), nil
}

// webDist is the folder Vite writes and the binary embeds.
func webDist(root string) string {
	return filepath.Join(root, "internal", "adapter", "http", "dist")
}

func readStamp(dir string) (webStamp, error) {
	var s webStamp
	raw, err := os.ReadFile(filepath.Join(dir, "stamp.json"))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(raw, &s)
}

// cachedWebBuild is the kept dist folder for commit, when its stamp parses,
// names that commit and a clean tree, and the folder holds index.html.
func cachedWebBuild(cache, commit string) (string, bool) {
	if !fullSHA.MatchString(commit) {
		return "", false
	}
	dir := filepath.Join(cache, commit)
	s, err := readStamp(dir)
	if err != nil || s.Commit != commit || !s.Clean {
		return "", false
	}
	dist := filepath.Join(dir, "dist")
	if fi, err := os.Stat(filepath.Join(dist, "index.html")); err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return dist, true
}

// saveWebBuild keeps a copy of dist for commit. It copies into a temporary
// folder, writes the stamp last and renames, so a half-written copy is never
// taken for a build; then it keeps only the newest webCacheKeep builds.
func saveWebBuild(cache, commit, dist string, clean bool, now time.Time) (err error) {
	if !fullSHA.MatchString(commit) {
		return fmt.Errorf("not a full commit id: %q", commit)
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(cache, ".tmp-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmp)
		}
	}()
	if err := copyTree(dist, filepath.Join(tmp, "dist")); err != nil {
		return err
	}
	dst := filepath.Join(cache, commit)
	stamp := webStamp{Commit: commit, Clean: clean, BuiltAt: now.UTC()}
	if old, err := readStamp(dst); err == nil && old.Commit == commit {
		stamp.Gates, stamp.CheckedAt = old.Gates, old.CheckedAt // a record of the same tree survives a rebuild
	}
	raw, err := json.Marshal(stamp)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "stamp.json"), raw, 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	return pruneWebCache(cache, webCacheKeep)
}

// pruneWebCache keeps the keep newest builds; one with no readable stamp
// counts as the oldest.
func pruneWebCache(cache string, keep int) error {
	entries, err := os.ReadDir(cache)
	if err != nil {
		return err
	}
	type build struct {
		name string
		at   time.Time
	}
	var builds []build
	for _, e := range entries {
		if !e.IsDir() || !fullSHA.MatchString(e.Name()) {
			continue
		}
		s, _ := readStamp(filepath.Join(cache, e.Name()))
		builds = append(builds, build{e.Name(), s.BuiltAt})
	}
	sort.Slice(builds, func(a, b int) bool { return builds[a].at.After(builds[b].at) })
	for _, b := range builds[min(keep, len(builds)):] {
		if err := os.RemoveAll(filepath.Join(cache, b.name)); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies the folder src to dst, which it creates.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type().IsRegular():
			return copyFile(p, target)
		default:
			return fmt.Errorf("%s: not a regular file", p)
		}
	})
}

// webBuildFor puts the web build for commit into the worktree wt: the kept
// one when there is a clean one for that commit, else build's (whose output
// goes to log), which it then keeps. Failing to keep it is only a note.
func webBuildFor(wt, commit, cache string, build func(string, io.Writer) error, log, out io.Writer) error {
	dist := webDist(wt)
	if kept, ok := cachedWebBuild(cache, commit); ok {
		fmt.Fprintf(out, "==> reusing web build from %s\n", commit[:7])
		err := copyTree(kept, dist)
		if err == nil {
			return nil
		}
		fmt.Fprintf(out, "  note: could not copy the kept web build: %v\n", err)
	}
	fmt.Fprintln(out, "==> building web")
	if err := build(wt, log); err != nil {
		return err
	}
	status, err := output(wt, "git", "status", "--porcelain")
	clean := err == nil && status == ""
	if err := saveWebBuild(cache, commit, dist, clean, time.Now()); err != nil {
		fmt.Fprintf(out, "  note: could not keep the web build: %v\n", err)
	}
	return nil
}

// treeState is HEAD and whether the tree is clean.
func treeState(root string) (head string, clean bool, err error) {
	head, err = output(root, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", false, err
	}
	status, err := output(root, "git", "status", "--porcelain")
	if err != nil {
		return "", false, err
	}
	return head, status == "", nil
}

// keptWebBuild is the build gate's web task: it runs build, then keeps the
// result for HEAD when HEAD and a clean tree are the same before and after.
// A failure to keep it is a note in the gate's log, never a gate failure.
func keptWebBuild(build func(string, io.Writer) error) func(string, io.Writer) error {
	return func(root string, w io.Writer) error {
		head, clean, serr := treeState(root)
		tree, terr := treeHash(root)
		if err := build(root, w); err != nil {
			return err
		}
		// Keyed by the tree, the build is reusable whether or not the work is
		// committed yet: a fix batch checks before it commits (AIO-48).
		if treeAfter, err := treeHash(root); terr == nil && err == nil && treeAfter == tree {
			if err := keepTreeWebBuild(root, tree); err != nil {
				fmt.Fprintf(w, "note: could not keep the web build for the tree: %v\n", err)
			}
		}
		after, cleanAfter, aerr := treeState(root)
		if serr != nil || aerr != nil || !clean || !cleanAfter || head != after {
			return nil
		}
		if err := keepCheckWebBuild(root, head); err != nil {
			fmt.Fprintf(w, "note: could not keep the web build for deploy: %v\n", err)
		}
		return nil
	}
}

// keepTreeWebBuild keeps root's web build for the tree hash of the code it was
// built from, so a ship that skips its gates can promote it to the commit.
func keepTreeWebBuild(root, tree string) error {
	cache, err := webCacheDir()
	if err != nil {
		return err
	}
	return saveWebBuild(cache, tree, webDist(root), true, time.Now())
}

// promoteWebBuild keeps the web build kept for tree as the clean build of
// commit, which has that tree. No kept build for the tree is not an error.
func promoteWebBuild(cache, tree, commit string, now time.Time) error {
	dist, ok := cachedWebBuild(cache, tree)
	if !ok {
		return nil
	}
	return saveWebBuild(cache, commit, dist, true, now)
}

// markChecked records that gates passed dev check on tree. It updates the
// tree's stamp in place, keeping a kept web build, or writes a stamp alone.
func markChecked(cache, tree string, gates []string, now time.Time) error {
	if !fullSHA.MatchString(tree) {
		return fmt.Errorf("not a full tree id: %q", tree)
	}
	dir := filepath.Join(cache, tree)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	s, err := readStamp(dir)
	if err != nil || s.Commit != tree {
		s = webStamp{Commit: tree, BuiltAt: now.UTC()}
	}
	s.Gates, s.CheckedAt, s.BuiltAt = gates, now.UTC(), now.UTC() // newest, so pruning keeps it
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "stamp.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, "stamp.json")); err != nil {
		return err
	}
	return pruneWebCache(cache, webCacheKeep)
}

// checkedGates is the gates that passed dev check on tree, and when.
func checkedGates(cache, tree string) ([]string, time.Time, bool) {
	if !fullSHA.MatchString(tree) {
		return nil, time.Time{}, false
	}
	s, err := readStamp(filepath.Join(cache, tree))
	if err != nil || s.Commit != tree || len(s.Gates) == 0 {
		return nil, time.Time{}, false
	}
	return s.Gates, s.CheckedAt, true
}

// treeHash is the hash of the tree a commit of everything would have: every
// tracked and untracked, non-ignored file of the worktree as it is now. It
// uses a temporary index; the real one is untouched.
func treeHash(root string) (string, error) {
	idxPath, err := output(root, "git", "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "dev-index-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	idx := filepath.Join(tmp, "index")
	if raw, err := os.ReadFile(idxPath); err == nil { // a warm stat cache
		if err := os.WriteFile(idx, raw, 0o600); err != nil {
			return "", err
		}
	}
	run := func(args ...string) (string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+idx)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if _, err := run("add", "-A"); err != nil {
		return "", err
	}
	return run("write-tree")
}

// keepCheckWebBuild keeps root's web build as the clean build of commit.
func keepCheckWebBuild(root, commit string) error {
	cache, err := webCacheDir()
	if err != nil {
		return err
	}
	return saveWebBuild(cache, commit, webDist(root), true, time.Now())
}
