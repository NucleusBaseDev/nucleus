package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The samples are put together at run time: this file is checked too.
const macHome, linuxHome = "/Us" + "ers/", "/ho" + "me/"

func TestFindPrivate(t *testing.T) {
	values := privateValues(config{
		SSH: "opc@vm.nucleus.test", Domain: "Notes.Nucleus.test",
		Key: "/keys/prod-vm.key", BackupDir: "/backups/nucleus/",
	})
	home := "a personal home path"
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"see " + macHome + "alice/work", []string{home}},
		{"see " + linuxHome + "alice", []string{home}},
		{`C:\Us` + `ers\alice\x`, []string{home}},
		{`"c:\\us` + `ers\\alice"`, []string{home}},
		{"C:/Us" + "ers/alice", []string{home}},
		{"/tmp/-Us" + "ers-alice-work/x", []string{home}},
		{macHome + "me/x " + macHome + "alice/x", []string{home}},
		{`C:\Users\me\plan.docx /home/runner/work /home/<name> /home/...`, nil},
		{"Use /home/me. Or /Users/you...", nil},
		{"https://notes.nucleus.test/mcp", []string{"the production value of NUCLEUS_DOMAIN"}},
		{"ssh VM.nucleus.test", []string{"the production value of NUCLEUS_SSH"}},
		{"-i ~/.ssh/prod-vm.key", []string{"the production value of NUCLEUS_SSH_KEY"}},
		{"in /backups/nucleus", []string{"the production value of NUCLEUS_BACKUP_DIR"}},
		{"opc@nucleus.example.com", nil},
	} {
		if got := findPrivate([]byte(tc.text), values); !slices.Equal(got, tc.want) {
			t.Errorf("findPrivate(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
	// A backup folder under the home folder also counts when written with ~.
	home2, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	values = privateValues(config{BackupDir: filepath.Join(home2, "work", "vm-backups")})
	if got := findPrivate([]byte("copy to ~/work/vm-backups/x"), values); len(got) != 1 {
		t.Errorf("a ~ backup folder gives %q", got)
	}
	// Example settings and stock key names say nothing about production.
	if got := privateValues(config{SSH: "me@localhost", Domain: "nucleus.example.com", Key: "/keys/id_ed25519"}); len(got) != 0 {
		t.Errorf("example settings give %d values", len(got))
	}
	if got := privateValues(config{SSH: "nucleus", Key: "/keys/nucleus"}); len(got) != 0 {
		t.Errorf("plain names give %d values", len(got))
	}
	if got := privateValues(config{}); len(got) != 0 {
		t.Errorf("no settings give %d values", len(got))
	}
}

func TestPrivateDetails(t *testing.T) {
	for _, k := range configKeys {
		t.Setenv(k, "")
	}
	dir := t.TempDir()
	t.Setenv("NUCLEUS_DEV_CONFIG", filepath.Join(dir, "dev.env"))
	repo := gitRepo(t)
	commit(t, repo, ".gitignore", "/ignored/\n", "start")
	commit(t, repo, "docs/ok.md", "/home/me/x and notes.nucleus.test\n", "ok")
	commit(t, repo, "gone.md", macHome+"alice\n", "gone")
	if err := os.Remove(filepath.Join(repo, "gone.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "ignored/x.md"), macHome+"alice\n")
	writeFile(t, filepath.Join(repo, "image.png"), "\x00"+macHome+"alice\n")

	// Without a dev.env, as in CI, only home paths count.
	var out bytes.Buffer
	if err := privateDetails(repo, &out); err != nil {
		t.Fatalf("clean repo: %v\n%s", err, out.String())
	}

	// A new file counts before it is committed. The report never quotes.
	writeFile(t, filepath.Join(repo, "new.md"), "one\n"+macHome+"alice\n")
	writeFile(t, filepath.Join(dir, "dev.env"), "NUCLEUS_DOMAIN=notes.nucleus.test\n")
	err := privateDetails(repo, &out)
	want := "docs/ok.md:1: the production value of NUCLEUS_DOMAIN\nnew.md:2: a personal home path\n"
	if err == nil || !strings.HasPrefix(err.Error(), "2 private detail(s)") || out.String() != want {
		t.Errorf("privateDetails: %v\n%s", err, out.String())
	}
	if err == nil {
		t.FailNow()
	}
	if s := out.String() + err.Error(); strings.Contains(s, "alice") || strings.Contains(s, "notes.nucleus") {
		t.Errorf("the report quotes a private detail:\n%s", s)
	}
}

func TestPrivateLinkTarget(t *testing.T) {
	repo := checkRepo(t)
	if err := os.Symlink(macHome+"alice/notes", filepath.Join(repo, "notes")); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	var out bytes.Buffer
	if err := privateDetails(repo, &out); err == nil || out.String() != "notes: a personal home path in the link's target\n" {
		t.Errorf("privateDetails: %v\n%s", err, out.String())
	}
}

// A docs edit after the gates passed reuses lint, so check and ship look for
// private details on their own.
func TestPrivateDetailsWithoutLint(t *testing.T) {
	repo := checkRepo(t)
	writeFile(t, filepath.Join(repo, "README.md"), macHome+"alice\n")
	ran := false
	plan := checkPlan{gates: []string{"unit"}, tasks: map[string][]task{"unit": {{label: "unit", run: func(string, io.Writer) error {
		ran = true
		return nil
	}}}}}
	for _, p := range []checkPlan{{}, plan} {
		err := runPlan(repo, p, checkOptions{command: "dev ship"}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "private detail") || ran {
			t.Errorf("runPlan(%v) = %v, ran %t", p.gates, err, ran)
		}
	}
}
