package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Keep the actual files (including their modes and line endings) in the
// worktree's own Git directory. A Git tree records the original staging.
// The stash stack is shared by all worktrees, so it must stay untouched.
type shipExclusions struct {
	root, dir, head, index string
	paths, tracked, intent []string
	moved                  []string
	ready                  bool
}

// Read NUL-delimited records without trimming spaces in filenames or the
// leading space that distinguishes an unstaged edit from a staged one.
func gitRecords(root string, args ...string) ([]string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	if len(raw) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00"), nil
}

func (s *shipExclusions) selectPaths(paths []string) error {
	records, err := gitRecords(s.root, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return err
	}
	pending := make(map[string]string)
	for _, entry := range records {
		if entry[:2] != "??" || pending[entry[3:]] == "" {
			pending[entry[3:]] = entry[:2]
		}
	}
	for _, path := range paths {
		if !filepath.IsLocal(path) {
			return fmt.Errorf("%w: --exclude needs a repository-relative file: %q", errStopped, path)
		}
		s.paths = append(s.paths, filepath.ToSlash(filepath.Clean(path)))
	}
	s.paths = sortedSet(s.paths)
	for _, path := range s.paths {
		status, ok := pending[path]
		if !ok {
			return fmt.Errorf("%w: --exclude needs an exact changed file: %q", errStopped, path)
		}
		if status != "??" {
			s.tracked = append(s.tracked, path)
		}
		if status == " A" {
			s.intent = append(s.intent, path)
		}
	}
	return nil
}

// An upstream file can also replace an excluded path's parent directory.
func (s *shipExclusions) checkOverlap(span string) error {
	changed, err := gitRecords(s.root, "diff", "--name-only", "--no-renames", "-z", span)
	if err != nil {
		return err
	}
	for _, name := range changed {
		for _, path := range s.paths {
			if name == path || strings.HasPrefix(name, path+"/") || strings.HasPrefix(path, name+"/") {
				return fmt.Errorf("%w: %s changes excluded path %q; reconcile the edits before shipping", errStopped, span, path)
			}
		}
	}
	return nil
}

func newShipExclusions(root string, paths []string, mainRef string) (*shipExclusions, error) {
	s := &shipExclusions{root: root}
	if err := s.selectPaths(paths); err != nil {
		return nil, err
	}
	if err := s.checkParents(); err != nil {
		return nil, err
	}
	if err := s.checkOverlap("HEAD..." + mainRef); err != nil {
		return nil, err
	}
	gitDir, err := output(root, "git", "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	if s.head, err = output(root, "git", "rev-parse", "HEAD"); err != nil {
		return nil, err
	}
	if s.index, err = output(root, "git", "write-tree"); err != nil {
		return nil, err
	}
	if s.dir, err = os.MkdirTemp(gitDir, "dev-ship-"); err != nil {
		return nil, err
	}
	return s, nil
}

// A replaced directory can leave tracked paths marked deleted. Following
// its replacement symlink would move a file outside this checkout.
func (s *shipExclusions) checkParents() error {
	for _, path := range s.paths {
		for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
			info, err := os.Lstat(filepath.Join(s.root, dir))
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("%w: excluded path %q has a non-directory parent %q", errStopped, path, dir)
			}
		}
	}
	return nil
}

func (s *shipExclusions) hide() error {
	if err := saveJSON(filepath.Join(s.dir, "saved.json"), map[string]any{
		"head": s.head, "index": s.index, "paths": s.paths, "intent": s.intent,
	}, false); err != nil {
		return err
	}
	for _, path := range s.paths {
		src := filepath.Join(s.root, path)
		info, err := os.Lstat(src)
		if os.IsNotExist(err) {
			continue // The working copy was deleted.
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%w: --exclude needs a file: %q", errStopped, path)
		}
		dst := filepath.Join(s.dir, "files", path)
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
		s.moved = append(s.moved, path)
	}
	if len(s.tracked) > 0 {
		args := []string{"--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--"}
		if _, err := output(s.root, "git", append(args, s.tracked...)...); err != nil {
			return err
		}
	}
	s.ready = true
	return nil
}

func (s *shipExclusions) safeToRestore() error {
	if err := s.checkParents(); err != nil {
		return err
	}
	if s.ready {
		if err := s.checkOverlap(s.head + "..HEAD"); err != nil {
			return err
		}
		args := []string{"--literal-pathspecs", "status", "--porcelain=v1", "--untracked-files=all", "--ignored", "--"}
		status, err := output(s.root, "git", append(args, s.paths...)...)
		if err != nil {
			return err
		}
		if status != "" {
			return fmt.Errorf("%w: excluded paths changed during ship:\n%s", errStopped, status)
		}
	}
	return nil
}

func (s *shipExclusions) restore() (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("could not restore excluded edits; recover them from %s (saved index tree %s): %w", s.dir, s.index, err)
		}
	}()
	if err := s.safeToRestore(); err != nil {
		return err
	}
	if len(s.tracked) > 0 {
		args := []string{"--literal-pathspecs", "reset", "--quiet", s.index, "--"}
		if _, err := output(s.root, "git", append(args, s.tracked...)...); err != nil {
			return err
		}
	}
	for _, path := range s.moved {
		dst := filepath.Join(s.root, path)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(s.dir, "files", path), dst); err != nil {
			return err
		}
	}
	if s.ready {
		for _, path := range s.tracked {
			if !slices.Contains(s.moved, path) {
				if err := os.Remove(filepath.Join(s.root, path)); err != nil && !os.IsNotExist(err) {
					return err
				}
			}
		}
	}
	if len(s.intent) > 0 {
		if _, err := output(s.root, "git", append([]string{"--literal-pathspecs", "add", "-N", "--"}, s.intent...)...); err != nil {
			return err
		}
	}
	return os.RemoveAll(s.dir)
}
