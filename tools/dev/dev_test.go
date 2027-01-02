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
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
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
		{[]string{"merge"}, 2},
		{[]string{"merge", "abc"}, 2},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		if got := run(c.args, &out, &errOut); got != c.want {
			t.Errorf("run(%q) = %d, want %d (stderr %q)", c.args, got, c.want, errOut.String())
		}
	}
}

func TestIdentity(t *testing.T) {
	id := identify(agents["claude"], "mac-devbox.local", "feature/x")
	if id.attribution != "Claude:mac-devbox" {
		t.Errorf("attribution = %q", id.attribution)
	}
	// The agent and place are what issue_claim takes, the claimant what dev parallel compares.
	if got, want := id.claimLines(), "agent: Claude Code on mac-devbox\nplace: feature/x\nclaimant: Claude Code on mac-devbox, feature/x\n"; got != want {
		t.Errorf("claim lines = %q, want %q", got, want)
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
	if !strings.HasPrefix(lines[0], "FAIL unit ") || !strings.HasSuffix(lines[0], "log: logs/unit.log") || strings.Contains(out.String(), "PASS lint") {
		t.Errorf("output:\n%s", out.String())
	}
	// Three tail lines: the last output line, then the FAILED note.
	if lines[1] != "  | line 49" || lines[2] != "  | line 50" || !strings.HasPrefix(lines[3], "  | FAILED: boom") {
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
	if !strings.HasSuffix(out.String(), "check: ok (gates: lint)\n") {
		t.Errorf("output = %q", out.String())
	}
}

func TestIssueKeys(t *testing.T) {
	log := "BEN-20, BEN-21: priority\nfix: no key here, utf-8 and X-1 are not keys\nAIO-2: dev tool, see BEN-20\nADR-8: not a project\nFEN-36 has no colon\n"
	keys, commits := issueKeys(log)
	if commits != 5 || !slices.Equal(keys, []string{"BEN-20", "BEN-21", "AIO-2"}) {
		t.Errorf("keys = %q, commits = %d", keys, commits)
	}
}

func TestReleaseNotesCommand(t *testing.T) {
	repo := gitRepo(t)
	commit(t, repo, "a.txt", "1", "BEN-1: first")
	from := git(t, repo, "rev-parse", "HEAD")
	commit(t, repo, "a.txt", "2", "FEN-2, BEN-1: second\n\nAlso AIO-3, per AD-12 and ADR-008.\n\nClaude:mac-devbox")
	commit(t, repo, "a.txt", "3", "chore: no key\n\nAIO-4 is only mentioned.")
	t.Chdir(repo)
	var out bytes.Buffer
	if err := cmdReleaseNotes([]string{from + "..HEAD"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "commits: 2\nFEN-2\nBEN-1\n" {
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
	if err := syncSkills(root, true, &out); err != nil || out.String() != "skills: in step (2 files)\nagents: in step (0 roles, 0 files)\n" {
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
	const stale = 48 * time.Hour
	now := time.Now()
	var out bytes.Buffer
	if err := reportParallel(repo, "claude code on vk-mac", claims[:1], stale, now, &out); err != nil {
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
	if err := reportParallel(repo, "Claude Code on vk-mac", claims, stale, now, &out); err != nil {
		t.Fatal(err)
	}
	want := "claim: BEN-9 by Codex on vk-mac, feature/ben-9\nbranch: feature/x (1 commit(s) not on main)\nparallel: yes (ship with --pr)\n"
	if out.String() != want {
		t.Errorf("busy:\n%s\nwant:\n%s", out.String(), want)
	}

	// A person's claim may have no place; it counts all the same.
	out.Reset()
	person, err := readClaims(strings.NewReader("FEN-3 vera\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := reportParallel(repo, "Claude Code on vk-mac", person, stale, now, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "claim: FEN-3 by vera\n") {
		t.Errorf("a person's claim: %q", out.String())
	}

	// The same branch three days later is stale: listed, not a signal. The
	// clock is read after the branch's commit, whose time git keeps in whole
	// seconds: from the earlier now, a commit a second later would be under
	// three days old (AIO-21).
	out.Reset()
	if err := reportParallel(repo, "Claude Code on vk-mac", claims[:1], stale, time.Now().Add(72*time.Hour), &out); err != nil {
		t.Fatal(err)
	}
	want = "note: stale branch: feature/x (1 commit(s) not on main, newest 3 day(s) old; delete it if abandoned)\nparallel: no (ship to main)\n"
	if out.String() != want {
		t.Errorf("stale:\n%s\nwant:\n%s", out.String(), want)
	}

	// Its patch lands on main under another hash (a rebase merge): not a signal.
	out.Reset()
	commit(t, repo, "c.txt", "1", "other work on main")
	git(t, repo, "cherry-pick", "feature/x")
	if err := reportParallel(repo, "Claude Code on vk-mac", claims[:1], stale, now, &out); err != nil {
		t.Fatal(err)
	}
	want = "note: merged branch: feature/x (its commits are on main; delete it)\nparallel: no (ship to main)\n"
	if out.String() != want {
		t.Errorf("merged:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestVerifySet(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "orgs/a.db"), "data")
	writeFile(t, filepath.Join(dir, "root.db"), "root")
	manifest := func(sumA string) {
		writeFile(t, filepath.Join(dir, "manifest.json"), fmt.Sprintf(`{"version":"x","pages_missing":3,"files":[
  {"path": "orgs/a.db", "size": 4, "sha256": %q},
  {"path": "root.db", "size": 4, "sha256": %q}]}`, sumA, sha("root")))
	}
	manifest(sha("data"))
	if n, missing, err := verifySet(dir); err != nil || n != 2 || missing != 3 {
		t.Errorf("good set: %d files, %d pages missing, %v", n, missing, err)
	}
	manifest(sha("other"))
	if _, _, err := verifySet(dir); err == nil || !strings.Contains(err.Error(), "orgs/a.db: SHA-256 differs") {
		t.Errorf("bad sum: %v", err)
	}
	manifest(sha("data"))
	writeFile(t, filepath.Join(dir, "extra"), "x")
	if _, _, err := verifySet(dir); err == nil || !strings.Contains(err.Error(), "lists 2 files but the copy holds 3") {
		t.Errorf("extra file: %v", err)
	}
	if _, _, err := verifySet(t.TempDir()); err == nil {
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

// dev merge refuses a pull request whose CI isn't green, and after a merge
// lists the open pull requests that share files with it (AIO-12). It refuses
// one whose head does not contain origin/main (AIO-25).
func TestMerge(t *testing.T) {
	var calls []string
	head := ""
	view := `{"number":7,"title":"FEN-1: x","state":"OPEN","headRefName":"FEN-1-x","headRefOid":%q,
		"files":[{"path":"web/a.ts"},{"path":"go.mod"}],"statusCheckRollup":%s}`
	checks := `[{"__typename":"CheckRun","name":"e2e","status":"IN_PROGRESS","conclusion":""},
		{"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"SUCCESS"},
		{"__typename":"StatusContext","context":"deploy","state":"FAILURE"}]`
	stub := func(root string, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		switch {
		case args[1] == "view" && args[4] == "mergeCommit":
			return `{"mergeCommit":{"oid":"0123456789abcdef"}}`, nil
		case args[1] == "view":
			return fmt.Sprintf(view, head, checks), nil
		case args[1] == "list":
			return `[{"number":7,"files":[{"path":"web/a.ts"}]},
				{"number":8,"title":"BEN-2: y","headRefName":"BEN-2-y","files":[{"path":"internal/b.go"}]},
				{"number":9,"title":"AIO-3: z","headRefName":"AIO-3-z","files":[{"path":"web/a.ts"},{"path":"go.mod"},{"path":"c"}]}]`, nil
		}
		return "", nil
	}
	old := gh
	gh = stub
	t.Cleanup(func() { gh = old })

	var out bytes.Buffer
	err := mergePR("", 7, &out)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "e2e in_progress, deploy failure") {
		t.Errorf("pending CI: err = %v", err)
	}
	if slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "pr merge") }) {
		t.Errorf("merged with CI not green: %q", calls)
	}

	checks = `[]`
	if err := mergePR("", 7, &out); !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "no checks reported") {
		t.Errorf("no checks: err = %v", err)
	}

	calls = nil
	checks = `[{"__typename":"CheckRun","name":"e2e","status":"COMPLETED","conclusion":"SUCCESS"},
		{"__typename":"CheckRun","name":"docs","status":"COMPLETED","conclusion":"SKIPPED"},
		{"__typename":"StatusContext","context":"deploy","state":"SUCCESS"}]`
	out.Reset()
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, "", "init", "-q", "--bare", "-b", "main", origin)
	repo := gitRepo(t)
	git(t, repo, "remote", "add", "origin", origin)
	commit(t, repo, "a.txt", "base\n", "init")
	git(t, repo, "push", "-q", "origin", "main")
	git(t, repo, "switch", "-q", "-c", "FEN-1-x")
	commit(t, repo, "b.txt", "pr\n", "FEN-1: x")
	git(t, repo, "push", "-q", "origin", "FEN-1-x")
	head = git(t, repo, "rev-parse", "HEAD")

	// Another change lands on main after the pull request's CI: refused.
	other := filepath.Join(t.TempDir(), "other")
	git(t, "", "clone", "-q", origin, other)
	commit(t, other, "c.txt", "theirs\n", "BEN-9: theirs")
	git(t, other, "push", "-q", "origin", "main")
	err = mergePR(repo, 7, &out)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "behind origin/main") ||
		!strings.Contains(err.Error(), "dev ship --pr") {
		t.Errorf("behind main: err = %v", err)
	}
	if slices.ContainsFunc(calls, func(c string) bool { return strings.HasPrefix(c, "pr merge") }) {
		t.Errorf("merged a pull request behind main: %q", calls)
	}
	if !strings.Contains(err.Error(), "check out FEN-1-x, run dev ship --pr") {
		t.Errorf("behind main: no checkout hint: %v", err)
	}

	// A head commit that can't be fetched (not here, no pull/7/head): exit 3.
	pushed := head
	head = "0123456789abcdef0123456789abcdef01234567"
	err = mergePR(repo, 7, &out)
	if !errors.Is(err, errStopped) || !strings.Contains(err.Error(), "could not get its head commit 0123456789ab") {
		t.Errorf("unknown head: err = %v", err)
	}
	head = pushed

	// Rebased on the current main (and green CI): merges that exact head.
	git(t, repo, "fetch", "-q", "origin")
	git(t, repo, "rebase", "-q", "origin/main")
	git(t, repo, "push", "-q", "-f", "origin", "FEN-1-x")
	head = git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "switch", "-q", "main")
	writeFile(t, filepath.Join(repo, "dirty"), "local work")
	if err := mergePR(repo, 7, &out); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(calls, "pr merge 7 --rebase --match-head-commit "+head) {
		t.Errorf("calls = %q", calls)
	}
	want := "merged: #7 FEN-1: x as 0123456789ab\n" +
		"local main was not updated: checkout has uncommitted changes\n" +
		"rebase next: #9 AIO-3: z (AIO-3-z) shares go.mod, web/a.ts\n" +
		"next: update local main, then test the combined code before the next merge\n"
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
}

// AIO-20: every screen dev shots accepts has a route in the embedded spec,
// the settings screens among them; an unknown one is refused with the list.
func TestShotScreens(t *testing.T) {
	for _, s := range []string{"users", "members", "password", "tokens", "accessibility", "settings-menu", "settings", "theme", "projects", "statuses", "project-settings", "organizations", "appearance", "trash"} {
		if !slices.Contains(shotScreens, s) {
			t.Errorf("shotScreens lacks %q", s)
		}
	}
	for _, s := range shotScreens {
		if !strings.Contains(shotsSpec, "\n    "+s+": ") && !strings.Contains(shotsSpec, "\n    '"+s+"': ") {
			t.Errorf("shots.spec.ts has no route for %q", s)
		}
	}
	err := cmdShots([]string{"--screens", "users,nope"}, io.Discard)
	var ue usageError
	if !errors.As(err, &ue) || !strings.Contains(ue.msg, `"nope"`) || !strings.Contains(ue.msg, "accessibility") {
		t.Errorf("unknown screen error = %v", err)
	}
}

// TestWindowsE2EProjects: on Windows the e2e gate names its Playwright
// projects (no WebKit) and says so; elsewhere it runs them all, silently.
func TestWindowsE2EProjects(t *testing.T) {
	label := func(goos string) string {
		tasks := gateTasks(goos, io.Discard)["e2e"]
		return tasks[len(tasks)-1].label
	}
	if l := label("linux"); strings.Contains(l, "--project") {
		t.Errorf("linux e2e = %q, want every project", l)
	}
	if l := label("windows"); !strings.Contains(l, "--project=desktop --project=phone-touch --project=firefox") || strings.Contains(l, "webkit") {
		t.Errorf("windows e2e = %q", l)
	}
	if n := projectsNote("windows", []string{"lint", "e2e"}); !strings.Contains(n, "desktop, phone-touch, firefox") {
		t.Errorf("windows note = %q", n)
	}
	if n := projectsNote("windows", []string{"lint"}); n != "" {
		t.Errorf("note without e2e = %q", n)
	}
	if n := projectsNote("darwin", gateNames); n != "" {
		t.Errorf("darwin note = %q", n)
	}
	if got := e2eWorkers("windows", 32, 0, false, false); got != 6 {
		t.Errorf("windows workers = %d, want 6", got)
	}
	if got := e2eWorkers("linux", 16, 0, false, false); got != 8 {
		t.Errorf("linux workers = %d, want Playwright's default (8)", got)
	}
	if got := projectArgs([]string{" webkit", "", "firefox"}); !slices.Equal(got, []string{"--project=webkit", "--project=firefox"}) {
		t.Errorf("projectArgs = %q", got)
	}
}

// TestGoBuildNamesWindowsBinary: the build gate writes bin/nucleus.exe on
// Windows, which the e2e gate then uses or brings up to date.
func TestGoBuildNamesWindowsBinary(t *testing.T) {
	for goos, want := range map[string]string{"windows": "bin/nucleus.exe", "linux": "bin/nucleus", "darwin": "bin/nucleus"} {
		tasks := gateTasks(goos, io.Discard)
		if got := tasks["build"][len(tasks["build"])-1].label; got != "build "+want {
			t.Errorf("%s build = %q", goos, got)
		}
		if got := tasks["e2e"][1].label; got != "build "+want+" (when the app changed)" {
			t.Errorf("%s e2e check = %q", goos, got)
		}
	}
}

func TestShotOptions(t *testing.T) {
	_, err := shotOptions(nil, io.Discard)
	var usage usageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), strings.Join(shotScreens, ", ")) {
		t.Fatalf("missing screens: %v", err)
	}
	for _, tt := range []struct {
		args                       []string
		screens, themes, viewports []string
	}{
		{[]string{"--screens", "home,issue"}, []string{"home", "issue"}, []string{"light"}, []string{"desktop"}},
		{[]string{"--screens", "all"}, shotScreens, shotThemes, shotViewports},
		{[]string{"--screens", "all", "--themes", "dark", "--viewports", "phone"}, shotScreens, []string{"dark"}, []string{"phone"}},
		{[]string{"--screens", "rail", "--viewports", "tablet"}, []string{"rail"}, []string{"light"}, []string{"tablet"}},
	} {
		opts, err := shotOptions(tt.args, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(opts["screens"].([]string), tt.screens) ||
			!slices.Equal(opts["themes"].([]string), tt.themes) ||
			!slices.Equal(opts["viewports"].([]string), tt.viewports) {
			t.Errorf("%v: got %v", tt.args, opts)
		}
	}
}

func TestBuildAppReuse(t *testing.T) {
	root := gitRepo(t)
	cache := t.TempDir()
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", cache)
	commit(t, root, ".gitignore", "/app\n/internal/\n/test-results/\n", "Ignore build artifacts")
	commit(t, root, "source", "original", "Add source")
	const bin = "app"
	builds := 0
	build := keptWebBuild(func(root string, _ io.Writer) error {
		builds++
		writeFile(t, filepath.Join(webDist(root), "index.html"), "web")
		writeFile(t, filepath.Join(root, bin), fmt.Sprint(builds))
		if err := os.Chmod(filepath.Join(root, bin), 0o755); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	run := func(shots bool, wantBuilds int, wantLine string) {
		t.Helper()
		var out bytes.Buffer
		if err := buildApp(root, bin, build, io.Discard, &out, shots); err != nil {
			t.Fatal(err)
		}
		if builds != wantBuilds || !strings.HasPrefix(out.String(), wantLine) {
			t.Fatalf("shots=%v: %d builds, output %q; want %d builds, prefix %q", shots, builds, out.String(), wantBuilds, wantLine)
		}
	}
	run(true, 1, "building app for screenshots")
	run(false, 1, "reusing build from ")
	writeFile(t, filepath.Join(root, "source"), "edited")
	run(false, 2, "")
	writeFile(t, filepath.Join(root, "new-source"), "untracked")
	run(true, 3, "building app for screenshots")
	run(false, 3, "reusing build from ")
	tree, err := treeHash(root)
	if err != nil {
		t.Fatal(err)
	}
	stamp := filepath.Join(cache, tree, "stamp.json")
	if err := os.Remove(stamp); err != nil {
		t.Fatal(err)
	}
	run(false, 4, "")
	writeFile(t, stamp, "invalid JSON")
	run(false, 5, "")
	writeFile(t, filepath.Join(root, bin), "another build")
	run(true, 6, "building app for screenshots")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, bin), 0o644); err != nil {
			t.Fatal(err)
		}
		run(false, 7, "")
	}
}

// AIO-72: dev e2e rebuilds a binary older than the app's code, and keeps it
// when only specs, docs or the dev tool changed.
func TestFreshApp(t *testing.T) {
	root := gitRepo(t)
	t.Setenv("NUCLEUS_WEB_CACHE_DIR", t.TempDir())
	commit(t, root, ".gitignore", "/app\n/internal/\n/test-results/\n", "Ignore build artifacts")
	commit(t, root, "source", "original", "Add source")
	const bin = "app"
	builds := 0
	build := keptWebBuild(func(root string, _ io.Writer) error {
		builds++
		writeFile(t, filepath.Join(webDist(root), "index.html"), "web")
		writeFile(t, filepath.Join(root, bin), fmt.Sprint(builds))
		return os.Chmod(filepath.Join(root, bin), 0o755)
	})
	run := func(what string, want int) {
		t.Helper()
		before := builds
		var out bytes.Buffer
		if err := freshApp(root, bin, build, io.Discard, &out); err != nil {
			t.Fatal(err)
		}
		if builds != want || strings.Contains(out.String(), "may be older") != (builds > before) {
			t.Fatalf("%s: %d builds, want %d; output %q", what, builds, want, out.String())
		}
	}
	run("no binary", 1)
	run("nothing changed", 1)
	writeFile(t, filepath.Join(root, "web", "e2e", "a.spec.ts"), "test")
	writeFile(t, filepath.Join(root, "tools", "dev", "x.go"), "package main")
	run("only a spec and the dev tool changed", 1)
	writeFile(t, filepath.Join(root, "source"), "edited")
	run("the app changed", 2)
	writeFile(t, filepath.Join(root, bin), "another build")
	run("another binary", 3)

	// A build of the build gate counts, also after a spec is edited.
	writeFile(t, filepath.Join(root, "source"), "edited again")
	if err := buildApp(root, bin, build, io.Discard, io.Discard, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "web", "e2e", "a.spec.ts"), "edited test")
	run("built by dev check", 4)
}

// AIO-73: a failed screenshot run prints what it did take, and dev log shots
// reads its failures; the next pass clears them.
func TestReportShots(t *testing.T) {
	dir := t.TempDir()
	res := gateResult{
		err:      errors.New("exit status 1"),
		log:      []byte("SHOT /s/desktop-light-list.png\n"),
		failures: []failure{{Title: "[shots] web/shots.spec.ts:21 design shots", Detail: "palette (desktop, light): no palette"}},
	}
	var out bytes.Buffer
	err := reportShots(dir, res, &out)
	if err == nil || !strings.Contains(err.Error(), "dev log shots") {
		t.Errorf("err = %v", err)
	}
	for _, want := range []string{filepath.FromSlash("/s/desktop-light-list.png"), "palette (desktop, light): no palette"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	var log bytes.Buffer
	if err := printFailures(dir, "shots", 1, &log); err != nil || !strings.Contains(log.String(), "no palette") {
		t.Errorf("dev log shots: %v\n%s", err, log.String())
	}
	if err := reportShots(dir, gateResult{log: res.log}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "shots.failures.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failures kept after a pass: %v", err)
	}
}

func TestUpdateLocalMain(t *testing.T) {
	for _, name := range []string{"clean", "dirty", "diverged"} {
		t.Run(name, func(t *testing.T) {
			remote := gitRepo(t)
			commit(t, remote, "base", "base", "Base")
			local := filepath.Join(t.TempDir(), "local")
			git(t, "", "clone", "-q", remote, local)
			git(t, local, "config", "remote.origin.fetch", "+refs/heads/topic:refs/remotes/origin/topic")
			commit(t, remote, "merged", "remote work", "Merged PR")
			if name == "diverged" {
				commit(t, local, "local", "local work", "Local commit on main")
			}
			localMain := git(t, local, "rev-parse", "main")
			git(t, local, "switch", "-c", "topic")
			if name == "dirty" {
				writeFile(t, filepath.Join(local, "untracked"), "local work")
			}
			err := updateLocalMain(local)
			switch name {
			case "clean":
				if err != nil || git(t, local, "branch", "--show-current") != "main" ||
					git(t, local, "rev-parse", "HEAD") != git(t, remote, "rev-parse", "HEAD") {
					t.Fatalf("main did not advance: %v", err)
				}
			case "dirty", "diverged":
				want := "uncommitted changes"
				if name == "diverged" {
					want = "cannot fast-forward"
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v", want, err)
				}
				if git(t, local, "branch", "--show-current") != "topic" || git(t, local, "rev-parse", "main") != localMain {
					t.Fatal("checkout or local main changed")
				}
			}
		})
	}
}
