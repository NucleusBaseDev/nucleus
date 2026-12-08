package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{nil, 2},
		{[]string{"help"}, 0},
		{[]string{"nope"}, 2},
		{[]string{"check", "--only", "lint,typo"}, 2},
		{[]string{"check", "-h"}, 0},
		{[]string{"release-notes", "HEAD"}, 2},
		{[]string{"parallel"}, 2},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		if got := run(c.args, &out, &errOut); got != c.want {
			t.Errorf("run(%q) = %d, want %d (stderr %q)", c.args, got, c.want, errOut.String())
		}
	}
}

func TestIdentity(t *testing.T) {
	a, c := identity(agents["claude"], "EG-IN-029.local", "feature/x")
	if a != "Claude:EG-IN-029" || c != "Claude Code on EG-IN-029, feature/x" {
		t.Errorf("identity = %q, %q", a, c)
	}
	var out, errOut bytes.Buffer
	if got := run([]string{"whoami", "--agent", "gpt"}, &out, &errOut); got != 2 {
		t.Errorf("unknown agent: exit %d", got)
	}
}

func TestTail(t *testing.T) {
	if got := tail([]byte("a\r\nb\nc\n"), 2); !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("tail = %q", got)
	}
	if got := tail(nil, 3); got != nil {
		t.Errorf("tail(nil) = %q", got)
	}
}

func TestLoadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.env")
	writeFile(t, path, "# prod\nNUCLEUS_SSH=opc@host\nexport NUCLEUS_DOMAIN=\"n.example.com\"\nNUCLEUS_SSH_KEY=~/k\nNUCLEUS_SSH_OPTS=-o Port=2222\n")
	env := map[string]string{"NUCLEUS_DOMAIN": "override.example.com"}
	cfg, err := loadConfig(path, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if cfg.SSH != "opc@host" || cfg.Domain != "override.example.com" || cfg.Key != filepath.Join(home, "k") || cfg.Source != path {
		t.Errorf("cfg = %+v", cfg)
	}
	want := []string{"-o", "BatchMode=yes", "-i", filepath.Join(home, "k"), "-o", "Port=2222"}
	if got := cfg.sshArgs(); !slices.Equal(got, want) {
		t.Errorf("sshArgs = %q, want %q", got, want)
	}
	err = cfg.need("NUCLEUS_SSH", "NUCLEUS_BACKUP_DIR")
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(ue.msg, "NUCLEUS_BACKUP_DIR") || strings.Contains(ue.msg, "NUCLEUS_SSH,") {
		t.Errorf("need = %v", err)
	}

	missing, err := loadConfig(filepath.Join(t.TempDir(), "none.env"), func(string) string { return "" })
	if err != nil || missing.SSH != "" || missing.Source != "" {
		t.Errorf("missing file: %+v, %v", missing, err)
	}
	writeFile(t, path, "not a pair\n")
	if _, err := loadConfig(path, func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("bad file error = %v", err)
	}
}

func TestPickGates(t *testing.T) {
	got, err := pickGates("", "e2e")
	if err != nil || !slices.Equal(got, []string{"lint", "unit", "build"}) {
		t.Errorf("skip e2e = %q, %v", got, err)
	}
	got, err = pickGates("unit, lint", "")
	if err != nil || !slices.Equal(got, []string{"lint", "unit"}) {
		t.Errorf("only = %q, %v", got, err)
	}
	if _, err := pickGates("lint", "lint"); err == nil {
		t.Error("no gates left: want an error")
	}
}

func TestRunCheck(t *testing.T) {
	root := t.TempDir()
	ok := task{label: "ok", run: func(string, io.Writer) error { return nil }}
	ran := map[string]bool{}
	fail := func(gate string) task {
		return task{label: "boom", run: func(_ string, w io.Writer) error {
			ran[gate] = true
			for i := 1; i <= 50; i++ {
				fmt.Fprintf(w, "line %d\n", i)
			}
			return errors.New("exit status 1")
		}}
	}
	never := task{label: "never", run: func(string, io.Writer) error { t.Error("ran a task after a failure"); return nil }}
	tasks := map[string][]task{
		"lint":  {ok},
		"unit":  {fail("unit"), never},
		"build": {fail("build")},
		"e2e":   {never},
	}
	var out bytes.Buffer
	err := runCheck(root, tasks, checkOptions{gates: gateNames, tail: 3, logDir: filepath.Join(root, "logs")}, &out)
	if err == nil || err.Error() != "FAIL (unit, build, e2e)" {
		t.Errorf("err = %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.HasPrefix(lines[0], "PASS lint ") || !strings.HasPrefix(lines[1], "FAIL unit ") || !strings.HasSuffix(lines[1], "log: logs/unit.log") {
		t.Errorf("output:\n%s", out.String())
	}
	// Three tail lines: the last output line, then the FAILED note.
	if lines[2] != "  | line 49" || lines[3] != "  | line 50" || !strings.HasPrefix(lines[4], "  | FAILED: boom") {
		t.Errorf("tail:\n%s", out.String())
	}
	if lines[len(lines)-1] != "SKIP e2e (build failed)" {
		t.Errorf("last line = %q", lines[len(lines)-1])
	}
	log, err := os.ReadFile(filepath.Join(root, "logs", "unit.log"))
	if err != nil || !bytes.Contains(log, []byte("line 1\n")) || !bytes.HasPrefix(log, []byte("$ boom\n")) {
		t.Errorf("unit.log = %q, %v", log, err)
	}

	out.Reset()
	if err := runCheck(root, map[string][]task{"lint": {ok}}, checkOptions{gates: []string{"lint"}, tail: 3, logDir: filepath.Join(root, "logs")}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "check: PASS\n") {
		t.Errorf("output = %q", out.String())
	}
}

func TestIssueKeys(t *testing.T) {
	log := "a1 BEN-20, BEN-21: priority\nCloses FEN-36.\n\x00\nb2 fix: no key here, utf-8 and X-1 are not keys\n\x00\nc3 AIO-2: dev tool\nSee BEN-20\n\x00\n"
	keys, commits := issueKeys(log)
	if commits != 3 || !slices.Equal(keys, []string{"BEN-20", "BEN-21", "FEN-36", "AIO-2"}) {
		t.Errorf("keys = %q, commits = %d", keys, commits)
	}
}

func TestReleaseNotesCommand(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "a.txt", "1", "BEN-1: first")
	from := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "a.txt", "2", "FEN-2, BEN-1: second\n\nAlso AIO-3.")
	t.Chdir(repo)
	var out bytes.Buffer
	if err := cmdReleaseNotes([]string{from + "..HEAD"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "commits: 1\nFEN-2\nBEN-1\nAIO-3\n" {
		t.Errorf("output = %q", out.String())
	}
}

func TestSyncSkills(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".agents/skills/nucleus-fix/SKILL.md"), "fix\n")
	writeFile(t, filepath.Join(root, ".agents/skills/nucleus-fix/refs/a.md"), "a\n")
	writeFile(t, filepath.Join(root, ".agents/skills/bmad-build/SKILL.md"), "bmad\n")
	writeFile(t, filepath.Join(root, ".claude/skills/bmad-build/SKILL.md"), "bmad, Claude copy\n")
	writeFile(t, filepath.Join(root, ".claude/skills/nucleus-old/SKILL.md"), "stale\n")

	var out bytes.Buffer
	if err := syncSkills(root, true, &out); err == nil {
		t.Fatal("check: want drift")
	}
	if !strings.Contains(out.String(), "differs: .claude/skills/nucleus-fix/refs/a.md") ||
		!strings.Contains(out.String(), "differs: .claude/skills/nucleus-old/SKILL.md (not in .agents/skills)") {
		t.Errorf("check output:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/skills/nucleus-fix")); !os.IsNotExist(err) {
		t.Error("check changed the target")
	}

	out.Reset()
	if err := syncSkills(root, false, &out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".claude/skills/nucleus-fix/refs/a.md")); string(b) != "a\n" {
		t.Errorf("copied file = %q", b)
	}
	if _, err := os.Stat(filepath.Join(root, ".claude/skills/nucleus-old")); !os.IsNotExist(err) {
		t.Error("the stale skill folder is still there")
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".claude/skills/bmad-build/SKILL.md")); string(b) != "bmad, Claude copy\n" {
		t.Error("a non-Nucleus skill was changed")
	}

	// CRLF in a copy (a Windows checkout) is still in step.
	writeFile(t, filepath.Join(root, ".claude/skills/nucleus-fix/SKILL.md"), "fix\r\n")
	out.Reset()
	if err := syncSkills(root, true, &out); err != nil || out.String() != "skills: in step (2 files)\n" {
		t.Errorf("after sync: %q, %v", out.String(), err)
	}
}

func TestParallel(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "a.txt", "1", "init")
	claims, err := readClaims(strings.NewReader("# In progress\nAIO-2 Claude Code on vk-mac, main\n\nBEN-9 Codex on vk-mac, feature/ben-9\n"))
	if err != nil || len(claims) != 2 {
		t.Fatalf("claims = %v, %v", claims, err)
	}
	var out bytes.Buffer
	if err := reportParallel(repo, "claude code on vk-mac", claims[:1], &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "parallel: no (ship to main)\n" {
		t.Errorf("alone: %q", out.String())
	}

	out.Reset()
	git(t, repo, "branch", "merged")
	git(t, repo, "checkout", "-q", "-b", "feature/x")
	commit(t, repo, "b.txt", "1", "work")
	git(t, repo, "checkout", "-q", "main")
	if err := reportParallel(repo, "Claude Code on vk-mac", claims, &out); err != nil {
		t.Fatal(err)
	}
	want := "claim: BEN-9 by Codex on vk-mac, feature/ben-9\nbranch: feature/x (1 commit(s) not on main)\nparallel: yes (ship with --pr)\n"
	if out.String() != want {
		t.Errorf("busy:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestVerifySet(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "orgs/a.db"), "data")
	writeFile(t, filepath.Join(dir, "root.db"), "root")
	manifest := func(sumA string) {
		writeFile(t, filepath.Join(dir, "manifest.json"), fmt.Sprintf(`{"version":"x","files":[
  {"path": "orgs/a.db", "size": 4, "sha256": %q},
  {"path": "root.db", "size": 4, "sha256": %q}]}`, sumA, sha("root")))
	}
	manifest(sha("data"))
	if n, err := verifySet(dir); err != nil || n != 2 {
		t.Errorf("good set: %d, %v", n, err)
	}
	manifest(sha("other"))
	if _, err := verifySet(dir); err == nil || !strings.Contains(err.Error(), "orgs/a.db: SHA-256 differs") {
		t.Errorf("bad sum: %v", err)
	}
	manifest(sha("data"))
	writeFile(t, filepath.Join(dir, "extra"), "x")
	if _, err := verifySet(dir); err == nil || !strings.Contains(err.Error(), "lists 2 files but the copy holds 3") {
		t.Errorf("extra file: %v", err)
	}
	if _, err := verifySet(t.TempDir()); err == nil {
		t.Error("no manifest: want an error")
	}
}

func TestShip(t *testing.T) {
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	repo := gitRepo(t)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")

	other := filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	commit(t, other, "a.txt", "theirs\n", "their change")
	git(t, other, "push", "-q", "origin", "main")

	checks := 0
	check := func() error { checks++; return nil }
	var out bytes.Buffer

	// A conflict stops before the check and leaves the branch as it was.
	commit(t, repo, "a.txt", "mine\n", "AIO-2: my change")
	before := git(t, repo, "rev-parse", "HEAD")
	err := ship(repo, shipOptions{}, check, &out)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("conflict: %v", err)
	}
	if after := git(t, repo, "rev-parse", "HEAD"); after != before || checks != 0 {
		t.Errorf("conflict changed HEAD (%s → %s) or ran the check (%d)", before, after, checks)
	}
	if st := git(t, repo, "status", "--porcelain"); st != "" {
		t.Errorf("conflict left the tree dirty: %q", st)
	}

	// A dirty tree is refused.
	git(t, repo, "reset", "-q", "--hard", "HEAD~1")
	writeFile(t, filepath.Join(repo, "a.txt"), "edited\n")
	if err := ship(repo, shipOptions{}, check, &out); !errors.Is(err, errStopped) {
		t.Errorf("dirty tree: %v", err)
	}
	git(t, repo, "checkout", "-q", "--", "a.txt")

	// A failing check pushes nothing.
	commit(t, repo, "b.txt", "new\n", "AIO-2: add b")
	if err := ship(repo, shipOptions{}, func() error { return errors.New("FAIL (unit)") }, &out); err == nil {
		t.Error("failing check: want an error")
	}
	if remote := git(t, repo, "rev-parse", "origin/main"); remote != git(t, other, "rev-parse", "HEAD") {
		t.Error("a failing check pushed")
	}

	// Success rebases and pushes.
	if err := ship(repo, shipOptions{}, check, &out); err != nil {
		t.Fatalf("ship: %v\n%s", err, out.String())
	}
	if got := git(t, "", "--git-dir", origin, "log", "--format=%s", "-3"); got != "AIO-2: add b\ntheir change\ninit" {
		t.Errorf("origin log:\n%s", got)
	}
	if err := ship(repo, shipOptions{}, check, &out); !errors.Is(err, errStopped) {
		t.Errorf("nothing to ship: %v", err)
	}
	if err := ship(repo, shipOptions{pr: true}, check, &out); !errors.Is(err, errStopped) {
		t.Errorf("--pr from main: %v", err)
	}
}

// --- helpers ---

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sha(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// gitRepo is an empty repository on main with a fixed identity, isolated
// from the user's git configuration.
func gitRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "Test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "test@example.com")
	}
	dir := filepath.Join(t.TempDir(), "repo")
	git(t, "", "init", "-q", "-b", "main", dir)
	git(t, dir, "config", "core.autocrlf", "false")
	return dir
}

func commit(t *testing.T, repo, file, body, msg string) {
	t.Helper()
	writeFile(t, filepath.Join(repo, file), body)
	git(t, repo, "add", file)
	git(t, repo, "commit", "-q", "-m", msg)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := output(dir, "git", args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
