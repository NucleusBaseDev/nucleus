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

func cmdDeploy(args []string, out io.Writer) error {
	fs := newFlags("deploy", "deploy", out)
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
	root, err := repoRoot()
	if err != nil {
		return err
	}
	defer catchInterrupt()()
	return deploy(root, cfg, out)
}

// deploy backs up production, builds linux/amd64, uploads, installs and
// restarts, then checks /healthz over HTTPS. When the new binary does not
// come up, it restores the previous one and says so. It installs no
// packages on the VM.
func deploy(root string, cfg config, out io.Writer) error {
	if _, err := backup(cfg, out); err != nil {
		return fmt.Errorf("backup failed, nothing deployed: %w", err)
	}

	const bin = "bin/nucleus-linux-amd64"
	fmt.Fprintln(out, "==> building linux/amd64")
	logPath := filepath.Join(root, "test-results", "dev", "deploy-build.log")
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	var buildLog bytes.Buffer
	berr := webDeps(root, &buildLog)
	if berr == nil {
		berr = webBuild(root, &buildLog)
	}
	if berr == nil {
		berr = goBuild(root, bin, []string{"GOOS=linux", "GOARCH=amd64"}, &buildLog)
	}
	_ = os.WriteFile(logPath, buildLog.Bytes(), 0o644)
	if berr != nil {
		for _, line := range tail(buildLog.Bytes(), 20) {
			fmt.Fprintln(out, "  | "+line)
		}
		return fmt.Errorf("build failed, nothing deployed (log: test-results/dev/deploy-build.log): %w", berr)
	}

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
		filepath.Join(root, filepath.FromSlash(bin)), filepath.Join(root, "deploy", "nucleus.service"), cfg.SSH+":"+stage+"/")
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
		return fmt.Errorf("deploy failed (%v) and the rollback failed too: %w; check: ssh %s sudo journalctl -u nucleus -n 50", ierr, rerr, cfg.SSH)
	}
	return fmt.Errorf("deploy failed and was rolled back; production runs the previous binary: %w", ierr)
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
