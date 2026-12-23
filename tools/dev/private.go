package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The repository is public (AIO-78). This check fails on a personal home path
// in any file, and on the production values of the local dev.env when there is
// one. CI has no dev.env, so only a local run can catch those: dev check and
// dev ship run this also when the lint gate's pass is reused (runPlan). What
// it finds is named by place and kind, never quoted: CI logs are public too.

// homePath finds a home folder on macOS, Linux and Windows, also written with
// escaped backslashes or as a dashed folder name (as in Claude Code's temporary folders).
var homePath = regexp.MustCompile(`(?:/Users/|/home/|-Users-|(?i:\b[a-z]:[\\/]+users[\\/]+))([A-Za-z0-9][A-Za-z0-9._-]*)`)

// sampleUsers are user names in paths that are nobody's: test data, examples
// and GitHub's runners.
var sampleUsers = []string{"runner", "me", "dev", "you", "user", "name", "Shared"}

// A privateValue is a production setting that must not be in the repository.
type privateValue struct {
	name  string // the setting it comes from
	value []byte // lower case
}

// privateValues lists cfg's production values. Left out are values too short
// to mean anything, example domains, stock key names, and plain names (an SSH
// alias or a key called nucleus), which tell nothing and match everywhere.
func privateValues(cfg config) []privateValue {
	var list []privateValue
	add := func(name, v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if len(v) < 5 || !strings.ContainsAny(v, `.:/\`) || v == "127.0.0.1" || strings.HasSuffix(v, ".example") ||
			strings.HasSuffix(v, "example.com") || strings.HasSuffix(v, "example.org") {
			return
		}
		list = append(list, privateValue{name, []byte(v)})
	}
	add("NUCLEUS_DOMAIN", cfg.Domain)
	_, host, ok := strings.Cut(cfg.SSH, "@")
	if !ok {
		host = cfg.SSH
	}
	add("NUCLEUS_SSH", host)
	if key := filepath.Base(cfg.Key); !strings.HasPrefix(key, "id_") {
		add("NUCLEUS_SSH_KEY", key)
	}
	// A document may write the folder with other slashes, or with the ~ that
	// loadConfig expanded.
	dir := filepath.Clean(cfg.BackupDir)
	for _, v := range []string{dir, filepath.ToSlash(dir), strings.ReplaceAll(dir, `\`, `\\`)} {
		add("NUCLEUS_BACKUP_DIR", v)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, dir); err == nil && filepath.IsLocal(rel) && rel != "." {
			add("NUCLEUS_BACKUP_DIR", "~/"+filepath.ToSlash(rel))
		}
	}
	return list
}

func cmdPrivateDetails(args []string, out io.Writer) error {
	fs := newFlags("private-details", "private-details", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	root, err := repoRoot()
	if err != nil {
		return err
	}
	return privateDetails(root, out)
}

// privateDetails checks every tracked and new file of the checkout.
func privateDetails(root string, out io.Writer) error {
	cfg, err := loadConfig(configPath(), os.Getenv)
	if err != nil {
		return err
	}
	values := privateValues(cfg)
	list, err := output(root, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	found := 0
	report := func(place, what string) {
		found++
		fmt.Fprintf(out, "%s: %s\n", place, what)
	}
	for _, p := range sortedSet(strings.Split(list, "\x00")) {
		if p == "" {
			continue
		}
		for _, what := range findPrivate([]byte(p), values) {
			report(p, what+" in the file's name")
		}
		full := filepath.Join(root, filepath.FromSlash(p))
		info, err := os.Lstat(full)
		if errors.Is(err, os.ErrNotExist) {
			continue // deleted, not committed yet
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(full)
			if err != nil {
				return err
			}
			for _, what := range findPrivate([]byte(filepath.ToSlash(target)), values) {
				report(p, what+" in the link's target")
			}
		}
		if !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		if bytes.IndexByte(raw[:min(len(raw), 8000)], 0) >= 0 || len(findPrivate(raw, values)) == 0 {
			continue
		}
		n := 0
		for line := range bytes.Lines(raw) {
			n++
			for _, what := range findPrivate(line, values) {
				report(fmt.Sprintf("%s:%d", p, n), what)
			}
		}
	}
	if found > 0 {
		return fmt.Errorf("%d private detail(s) in the repository, which is public: use a relative path, an example user (such as /home/me) or nucleus.example.com", found)
	}
	return nil
}

// findPrivate names the kinds of private detail in text, each once.
func findPrivate(text []byte, values []privateValue) []string {
	var kinds []string
	for _, m := range homePath.FindAllSubmatch(text, -1) {
		if !slices.Contains(sampleUsers, strings.TrimRight(string(m[1]), "._-")) { // "/home/me." ends a sentence
			kinds = append(kinds, "a personal home path")
			break
		}
	}
	if len(values) == 0 {
		return kinds
	}
	lower := bytes.ToLower(text)
	for _, v := range values {
		if what := "the production value of " + v.name; bytes.Contains(lower, v.value) && !slices.Contains(kinds, what) {
			kinds = append(kinds, what)
		}
	}
	return kinds
}
