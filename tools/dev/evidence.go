package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Evidence of flaky tests (AIO-14): when a test passes on retry, its failed
// attempts' error, trace and screenshots are copied out of the checkout, so
// they outlive the next run (which clears test-results/) and the worktree.

const (
	evidenceMaxAge  = 14 * 24 * time.Hour
	evidenceMaxSets = 50
)

// evidenceDir is NUCLEUS_FLAKY_DIR, else <user cache dir>/nucleus/flaky.
func evidenceDir() (string, error) {
	if d := os.Getenv("NUCLEUS_FLAKY_DIR"); d != "" {
		return d, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "nucleus", "flaky"), nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9.]+`)

// evidenceName is a folder name for a flaky test: time first, so names sort
// by age, then the test's project, spec and line.
func evidenceName(now time.Time, name string) string {
	slug := strings.Trim(unsafeName.ReplaceAllString(name, "-"), "-")
	if len(slug) > 80 {
		slug = slug[:80]
	}
	return now.UTC().Format("20060102T150405Z") + "-" + slug
}

// keepEvidence copies each flaky test's failed attempts to its own folder
// under dir, writes their errors to error.txt, records the folder in the
// test and its warning, and prunes old folders.
func keepEvidence(s *summary, dir string, now time.Time) error {
	if s == nil || len(s.flaky) == 0 {
		return nil
	}
	for i := range s.flaky {
		ft := &s.flaky[i]
		name := evidenceName(now, ft.name)
		dst := filepath.Join(dir, name)
		for n := 2; ; n++ { // two flaky tests with one name in one run
			if _, err := os.Stat(dst); os.IsNotExist(err) {
				break
			}
			dst = filepath.Join(dir, fmt.Sprintf("%s-%d", name, n))
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, "error.txt"), []byte(ft.Title+"\n\n"+ft.Detail), 0o644); err != nil {
			return err
		}
		for _, src := range ft.Attachments {
			// Attempts each have their own folder; keep its name, so a
			// retry's file can't overwrite the first attempt's.
			base := filepath.Base(filepath.Dir(src)) + "-" + filepath.Base(src)
			if err := copyFile(src, filepath.Join(dst, base)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		ft.Evidence = dst
		if ft.warning < len(s.warnings) {
			s.warnings[ft.warning] += "  evidence: " + dst
		}
	}
	return pruneEvidence(dir, now, evidenceMaxAge, evidenceMaxSets)
}

// pruneEvidence removes folders older than maxAge, then the oldest beyond
// maxSets. Folder names start with their UTC time, so they sort by age.
func pruneEvidence(dir string, now time.Time, maxAge time.Duration, maxSets int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var keep []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		at, err := time.Parse("20060102T150405Z", strings.SplitN(e.Name(), "-", 2)[0])
		if err != nil {
			continue // not ours
		}
		if now.Sub(at) > maxAge {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
			continue
		}
		keep = append(keep, e.Name())
	}
	sort.Strings(keep)
	for len(keep) > maxSets {
		if err := os.RemoveAll(filepath.Join(dir, keep[0])); err != nil {
			return err
		}
		keep = keep[1:]
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
