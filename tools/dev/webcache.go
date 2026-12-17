package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// Web build reuse (AIO-37): the web app is built once per commit. `dev
// check`'s build gate (on a clean tree) and `dev deploy`'s own web build keep
// the result in the user cache folder, stamped with the commit, and a deploy
// of that exact commit copies it instead of running npm ci and the build.

// webCacheKeep is how many commits' web builds are kept.
const webCacheKeep = 3

// fullSHA is a full commit id; only such a name is used as a cache path.
var fullSHA = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// webStamp says which commit a kept web build is from, and whether the tree
// it was built from was clean (only a clean one is reused).
type webStamp struct {
	Commit  string    `json:"commit"`
	Clean   bool      `json:"clean"`
	BuiltAt time.Time `json:"builtAt"`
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
	raw, err := json.Marshal(webStamp{Commit: commit, Clean: clean, BuiltAt: now.UTC()})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "stamp.json"), raw, 0o644); err != nil {
		return err
	}
	dst := filepath.Join(cache, commit)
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
		if err := build(root, w); err != nil {
			return err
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

// keepCheckWebBuild keeps root's web build as the clean build of commit.
func keepCheckWebBuild(root, commit string) error {
	cache, err := webCacheDir()
	if err != nil {
		return err
	}
	return saveWebBuild(cache, commit, webDist(root), true, time.Now())
}
