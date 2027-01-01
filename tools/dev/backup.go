package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// tmpPath is what `mktemp -d` prints on the VM; only such a path is
	// ever deleted there.
	tmpPath = regexp.MustCompile(`^/tmp/tmp\.[A-Za-z0-9]+$`)
	// setName is a backup set: its UTC creation time.
	setName = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2}$`)
)

func cmdBackup(args []string, out io.Writer) error {
	fs := newFlags("backup", "backup [FOLDER]   (default: NUCLEUS_BACKUP_DIR)", out)
	if err := parse(fs, args); err != nil {
		return helpOK(err)
	}
	if fs.NArg() > 1 {
		return usageError{"want at most one folder"}
	}
	cfg, err := loadConfig(configPath(), os.Getenv)
	if err != nil {
		return err
	}
	if fs.NArg() == 1 {
		cfg.BackupDir = fs.Arg(0)
	}
	if err := cfg.need("NUCLEUS_SSH", "NUCLEUS_BACKUP_DIR"); err != nil {
		return err
	}
	defer catchInterrupt()()
	_, err = backup(cfg, out)
	return err
}

// catchInterrupt keeps Ctrl-C from killing the tool before its cleanup runs:
// the child ssh or scp gets the signal, fails, and the deferred cleanup
// deletes what was made. The returned func restores the default.
func catchInterrupt() func() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	return func() { signal.Stop(c) }
}

// remote runs one command on the VM and returns its last output line.
func (c config) remote(command string) (string, error) {
	out, err := output("", "ssh", append(c.sshArgs(), c.SSH, command)...)
	if err != nil {
		return "", err
	}
	return lastLine(strings.ReplaceAll(out, "\r", "")), nil
}

// backup takes an online backup on the VM as the nucleus user, copies the
// set into cfg.BackupDir/<set name>, verifies every SHA-256 against the
// manifest, and always deletes the VM copy. Nothing is installed on the VM.
// It returns the local set folder.
func backup(cfg config, out io.Writer) (set string, err error) {
	if err := os.MkdirAll(cfg.BackupDir, 0o700); err != nil {
		return "", err
	}
	dest, err := filepath.Abs(cfg.BackupDir)
	if err != nil {
		return "", err
	}

	fmt.Fprintf(out, "==> taking the backup on %s\n", cfg.SSH)
	tmp, err := cfg.remote("sudo mktemp -d")
	if err != nil {
		return "", err
	}
	if !tmpPath.MatchString(tmp) {
		return "", fmt.Errorf("the VM answered mktemp with an unexpected path; nothing deleted: %q", tmp)
	}
	defer func() {
		if _, rerr := cfg.remote("sudo rm -rf " + tmp); rerr != nil {
			err = errors.Join(err, fmt.Errorf("could not delete %s on the VM; remove it by hand: %w", tmp, rerr))
		}
	}()

	// Written as nucleus (the data folder's owner), then handed to the SSH
	// user so scp can read it.
	setPath, err := cfg.remote(fmt.Sprintf("sudo chown nucleus:nucleus %[1]s && sudo chmod 0700 %[1]s && "+
		"sudo -u nucleus /usr/local/bin/nucleus backup --data /var/lib/nucleus --out %[1]s && "+
		"sudo chown -R $(id -un) %[1]s", tmp))
	if err != nil {
		return "", err
	}
	name := setPath[strings.LastIndex(setPath, "/")+1:]
	if setPath != tmp+"/"+name || !setName.MatchString(name) {
		return "", fmt.Errorf("nucleus backup did not print a set path: %q", setPath)
	}
	local := filepath.Join(dest, name)
	if _, err := os.Stat(local); err == nil {
		return "", fmt.Errorf("%s already exists", local)
	}

	fmt.Fprintf(out, "==> copying %s to %s\n", name, dest)
	verified := false
	defer func() {
		if _, serr := os.Stat(local); !verified && serr == nil {
			if rerr := os.RemoveAll(local); rerr == nil {
				fmt.Fprintf(out, "removed the unverified local copy %s\n", local)
			}
		}
	}()
	scpArgs := append(append([]string{"-q", "-r", "-p"}, cfg.sshArgs()...), cfg.SSH+":"+setPath, local)
	if _, err := output("", "scp", scpArgs...); err != nil {
		return "", err
	}
	if err := privatise(local); err != nil {
		return "", err
	}

	fmt.Fprintln(out, "==> checking every file against the manifest")
	n, missing, err := verifySet(local)
	if err != nil {
		return "", err
	}
	verified = true
	fmt.Fprintf(out, "==> ok: %s (%d files verified)\n", local, n)
	if missing > 0 {
		fmt.Fprintf(out, "pages without a Markdown copy: %d (pages/README.md in the set names them, its databases hold them)\n", missing)
	}
	return local, nil
}

// privatise makes the copy readable by its owner only (folders 0700,
// files 0600), as on the VM.
func privatise(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if d.IsDir() {
			mode = 0o700
		}
		return os.Chmod(p, mode)
	})
}

// verifySet checks that the set holds exactly the files its manifest lists,
// each with the listed SHA-256. It returns the number of files, and how many
// pages the manifest says have no Markdown copy.
func verifySet(dir string) (files, pagesMissing int, err error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return 0, 0, errors.New("the copy has no manifest.json")
	}
	var m struct {
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
		PagesMissing int `json:"pages_missing"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0, 0, fmt.Errorf("manifest.json: %w", err)
	}
	present := map[string]bool{}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err == nil && rel != "manifest.json" {
			present[filepath.ToSlash(rel)] = true
		}
		return err
	})
	if err != nil {
		return 0, 0, err
	}
	if len(m.Files) == 0 || len(m.Files) != len(present) {
		return 0, 0, fmt.Errorf("the manifest lists %d files but the copy holds %d", len(m.Files), len(present))
	}
	var bad []string
	for _, f := range m.Files {
		if !present[f.Path] {
			bad = append(bad, f.Path+": missing")
			continue
		}
		sum, err := fileSHA256(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if err != nil {
			return 0, 0, err
		}
		if sum != f.SHA256 {
			bad = append(bad, f.Path+": SHA-256 differs")
		}
	}
	if len(bad) > 0 {
		return 0, 0, fmt.Errorf("the copy does not match its manifest:\n%s", strings.Join(bad, "\n"))
	}
	return len(m.Files), m.PagesMissing, nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
