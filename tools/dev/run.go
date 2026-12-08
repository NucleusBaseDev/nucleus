package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// newFlags is a command's flag set: errors are returned, help goes to out.
func newFlags(name, summary string, out io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("dev "+name, flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() {
		fmt.Fprintf(out, "usage: dev %s\n", summary)
		fs.PrintDefaults()
	}
	return fs
}

// parse parses args; help is reported as errHelp so the command returns nil.
func parse(fs *flag.FlagSet, args []string) error {
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return errHelp
	}
	if err != nil {
		return usageError{err.Error()}
	}
	return nil
}

var errHelp = errors.New("help")

// repoRoot is the top of the git checkout the tool runs in.
func repoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", errors.New("not inside the Nucleus git checkout")
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

// step is one external command of a gate.
type step struct {
	dir  string   // relative to the repo root
	name string   // the program
	args []string // its arguments
	env  []string // extra KEY=value pairs
}

func (s step) String() string { return strings.TrimSpace(s.name + " " + strings.Join(s.args, " ")) }

// exec runs the step in root/dir, writing its combined output to w.
func (s step) exec(root string, w io.Writer) error {
	cmd := exec.Command(s.name, s.args...)
	cmd.Dir = filepath.Join(root, filepath.FromSlash(s.dir))
	cmd.Env = append(os.Environ(), s.env...)
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// output runs a program in dir and returns its trimmed stdout.
func output(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), msg)
	}
	return strings.TrimSpace(string(out)), nil
}

// tail is the last n lines of b.
func tail(b []byte, n int) []string {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// exe is name with ".exe" on Windows.
func exe(name, goos string) string {
	if goos == "windows" {
		return name + ".exe"
	}
	return name
}
