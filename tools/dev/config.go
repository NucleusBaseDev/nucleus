package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// config is the production target. It is never kept in the repository: it
// comes from the environment, then from a local file outside the checkout.
type config struct {
	SSH       string   // NUCLEUS_SSH: user@host
	Domain    string   // NUCLEUS_DOMAIN: nucleus.example.com
	Key       string   // NUCLEUS_SSH_KEY: path to the private key
	SSHOpts   []string // NUCLEUS_SSH_OPTS: extra ssh/scp options, split on spaces
	BackupDir string   // NUCLEUS_BACKUP_DIR: local folder for backup sets
	GHUser    string   // NUCLEUS_GH_USER: the GitHub account dev ship and dev ci act as
	Source    string   // where the file values came from, for messages
}

var configKeys = []string{"NUCLEUS_SSH", "NUCLEUS_DOMAIN", "NUCLEUS_SSH_KEY", "NUCLEUS_SSH_OPTS", "NUCLEUS_BACKUP_DIR", "NUCLEUS_GH_USER"}

// configPath is NUCLEUS_DEV_CONFIG, else <user config dir>/nucleus/dev.env.
func configPath() string {
	if p := os.Getenv("NUCLEUS_DEV_CONFIG"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "nucleus", "dev.env")
}

// loadConfig reads the file (if any) and lets the environment override it.
func loadConfig(path string, getenv func(string) string) (config, error) {
	values := map[string]string{}
	cfg := config{}
	if path != "" {
		f, err := os.Open(path)
		switch {
		case err == nil:
			defer f.Close()
			if err := parseEnvFile(f, values); err != nil {
				return cfg, fmt.Errorf("%s: %w", path, err)
			}
			cfg.Source = path
		case !errors.Is(err, os.ErrNotExist):
			return cfg, err
		}
	}
	for _, k := range configKeys {
		if v := getenv(k); v != "" {
			values[k] = v
		}
	}
	cfg.SSH = values["NUCLEUS_SSH"]
	cfg.Domain = values["NUCLEUS_DOMAIN"]
	cfg.Key = expandHome(values["NUCLEUS_SSH_KEY"])
	cfg.SSHOpts = strings.Fields(values["NUCLEUS_SSH_OPTS"])
	cfg.BackupDir = expandHome(values["NUCLEUS_BACKUP_DIR"])
	cfg.GHUser = values["NUCLEUS_GH_USER"]
	return cfg, nil
}

// githubAccount makes gh, and git through gh's credential helper, act as
// NUCLEUS_GH_USER when it is set, whatever account gh has active.
func githubAccount() error {
	cfg, err := loadConfig(configPath(), os.Getenv)
	if err != nil {
		return err
	}
	return useAccount(cfg.GHUser, os.Getenv, os.Setenv, ghToken)
}

var ghToken = func(user string) (string, error) { return output("", "gh", "auth", "token", "--user", user) }

func useAccount(user string, getenv func(string) string, setenv func(string, string) error, token func(string) (string, error)) error {
	if user == "" || getenv("GH_TOKEN") != "" { // an explicit GH_TOKEN wins
		return nil
	}
	t, err := token(user)
	if err != nil || t == "" {
		return usageError{fmt.Sprintf("NUCLEUS_GH_USER is %s, but gh has no token for it: run gh auth login and sign in as %s", user, user)}
	}
	return setenv("GH_TOKEN", t)
}

// parseEnvFile reads KEY=value lines; blank lines and # comments are skipped,
// and one pair of surrounding quotes is removed from a value.
func parseEnvFile(f *os.File, into map[string]string) error {
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		if !ok || k == "" {
			return fmt.Errorf("line %d: want KEY=value", n)
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		into[k] = v
	}
	return sc.Err()
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[1:])
		}
	}
	return p
}

// sshArgs are the options for every ssh and scp call: the key, batch mode
// (never prompt an agent for a password) and any extras.
func (c config) sshArgs() []string {
	args := []string{"-o", "BatchMode=yes"}
	if c.Key != "" {
		args = append(args, "-i", c.Key)
	}
	return append(args, c.SSHOpts...)
}

// need reports the missing settings by name.
func (c config) need(keys ...string) error {
	var missing []string
	for _, k := range keys {
		var v string
		switch k {
		case "NUCLEUS_SSH":
			v = c.SSH
		case "NUCLEUS_DOMAIN":
			v = c.Domain
		case "NUCLEUS_BACKUP_DIR":
			v = c.BackupDir
		}
		if v == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return usageError{fmt.Sprintf("missing %s: set it in the environment or in %s (see the KB page \"Dev tool / Setup\")",
		strings.Join(missing, ", "), configPath())}
}
