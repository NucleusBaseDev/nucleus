package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestPutBlobLimitAndAtomicName(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	s := NewFilesStore(e.m)
	ctx := context.Background()

	sha, n, err := s.PutBlob(ctx, o.id, strings.NewReader("hello"), 5)
	if err != nil || n != 5 || sha != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("PutBlob = %s, %d, %v", sha, n, err)
	}
	if b, err := os.ReadFile(filepath.Join(e.dir, "orgs", o.id, "files", sha)); err != nil || string(b) != "hello" {
		t.Fatalf("blob = %q, %v", b, err)
	}
	// Over the limit, streamed: too_large with the limit, and nothing left.
	_, _, err = s.PutBlob(ctx, o.id, strings.NewReader("hello!"), 5)
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeTooLarge || pe.Details["limit"] != int64(5) {
		t.Fatalf("over the limit: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(e.dir, "orgs", o.id, "files"))
	if len(entries) != 1 {
		t.Fatalf("files/ holds %d entries, want only the first blob", len(entries))
	}
	if _, _, err := s.PutBlob(ctx, uuid.NewV7().String(), strings.NewReader("x"), 5); err == nil {
		t.Fatal("PutBlob into an unknown organization succeeded")
	}
}

func TestCreateFileNeedsAnUpload(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	// Through /api/v1/cmd there is no prepared blob: refused, whatever the payload.
	_, err := e.run(files.CmdCreateFile, map[string]any{"orgId": o.id, "fileId": uuid.NewV7().String(), "itemKind": "page", "itemId": page, "name": "x"})
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != "upload" {
		t.Fatalf("CreateFile without an upload: %v", err)
	}
}

// cleanup runs the file cleanup at a time, with a day's grace, and checks how
// many rows and blobs went.
func (e *backupEnv) cleanup(what string, at time.Time, want int64) {
	e.t.Helper()
	if n, err := e.m.CleanupFiles(context.Background(), at, 24*time.Hour); err != nil || n != want {
		e.t.Fatalf("%s = %d, %v; want %d", what, n, err, want)
	}
}

func TestFileReferencesAndCleanup(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	ctx := context.Background()
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	kept, keptSHA := e.upload(o.id, page, "kept.png", "kept")
	versioned, versionedSHA := e.upload(o.id, page, "versioned.pdf", "versioned")
	orphan, orphanSHA := e.upload(o.id, page, "orphan.txt", "orphan")
	shared, _ := e.upload(o.id, page, "copy.txt", "kept") // same bytes as kept: one blob

	s := NewFilesStore(e.m)
	// The page's content refers to versioned, then to kept; the version of
	// the first content keeps versioned referenced.
	e.must(kb.CmdUpdatePageContent, map[string]any{"orgId": o.id, "pageId": page, "baseContentRevision": 1,
		"markdown": ":::attachment{id=" + versioned.ID + "}\n:::\n"})
	e.must(history.CmdSaveVersion, map[string]any{"orgId": o.id, "itemKind": "page", "itemId": page})
	e.must(kb.CmdUpdatePageContent, map[string]any{"orgId": o.id, "pageId": page, "baseContentRevision": 2,
		"markdown": "![chart](nucleus://file/" + kept.ID + ")\n"})
	for id, want := range map[string]bool{kept.ID: true, versioned.ID: true, orphan.ID: false} {
		if got, err := s.References(ctx, o.id, files.KindPage, page, id); err != nil || got != want {
			t.Errorf("References(%s) = %v, %v; want %v", id, got, err, want)
		}
	}

	// An issue's comment refers to the orphan file.
	var pr issues.ProjectResult
	if err := json.Unmarshal(e.must(issues.CmdCreateProject, map[string]any{"orgId": o.id, "projectId": uuid.NewV7().String(),
		"workspaceId": o.ws, "name": "Board", "keyPrefix": "BAK"}), &pr); err != nil {
		t.Fatal(err)
	}
	issue := uuid.NewV7().String()
	e.must(issues.CmdCreateIssue, map[string]any{"orgId": o.id, "issueId": issue, "projectId": pr.ID, "title": "T"})
	e.must(issues.CmdAddComment, map[string]any{"orgId": o.id, "issueId": issue, "commentId": uuid.NewV7().String(),
		"markdown": "See ![shot](nucleus://file/" + orphan.ID + ")"})
	if got, err := s.References(ctx, o.id, files.KindIssue, issue, orphan.ID); err != nil || !got {
		t.Fatalf("comment reference = %v, %v", got, err)
	}

	// A stray blob and an abandoned temporary file, both old.
	dir := filepath.Join(e.dir, "orgs", o.id, "files")
	old := time.Now().Add(-48 * time.Hour)
	stray := filepath.Join(dir, strings.Repeat("ab", 32))
	tmp := filepath.Join(dir, tmpPrefix+"123")
	for _, p := range []string{stray, tmp} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now()
	// The first run marks shared (referenced nowhere) unreferenced and
	// sweeps the old strays; nothing referenced goes.
	e.cleanup("first cleanup (the 2 strays)", now, 2)
	for _, p := range []string{stray, tmp} {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s not swept", p)
		}
	}
	// Within the grace nothing more goes; past it the shared row goes but
	// its blob stays (kept names it).
	e.cleanup("cleanup within grace", now.Add(time.Hour), 0)
	e.cleanup("cleanup past grace (the shared row only)", now.Add(25*time.Hour), 1)
	if _, found, _ := s.File(ctx, o.id, shared.ID); found {
		t.Fatal("unreferenced row kept past grace")
	}
	for _, sha := range []string{keptSHA, versionedSHA, orphanSHA} {
		if _, err := os.Stat(filepath.Join(dir, sha)); err != nil {
			t.Fatalf("referenced blob %s removed: %v", sha, err)
		}
	}

	// Trashing the comment's issue keeps it: trashed content can come back.
	e.must(history.CmdTrashItem, map[string]any{"orgId": o.id, "itemKind": "issue", "itemId": issue})
	e.cleanup("cleanup with a trashed referrer", now.Add(50*time.Hour), 0)

	// Once nothing refers to the orphan for a day, its row and blob go.
	if _, err := e.m.eachOrgWrite(ctx, func(q Querier, orgID string) (int64, error) {
		_, err := q.ExecContext(ctx, `DELETE FROM comment WHERE org_id = ?`, orgID)
		return 0, err
	}); err != nil {
		t.Fatal(err)
	}
	e.cleanup("marking cleanup", now.Add(51*time.Hour), 0)
	e.cleanup("orphan cleanup (its row and blob)", now.Add(76*time.Hour), 2)
	if _, err := os.Stat(filepath.Join(dir, orphanSHA)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("orphan blob kept")
	}
	// Idempotent.
	e.cleanup("repeat cleanup", now.Add(76*time.Hour), 0)
}

func TestBackupFailsOnAMissingBlob(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	info, sha := e.upload(o.id, page, "plan.pdf", "plan")
	if err := os.Remove(filepath.Join(e.dir, "orgs", o.id, "files", sha)); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	_, err := Backup(context.Background(), e.dir, out, "v-test", time.Now())
	if err == nil || !strings.Contains(err.Error(), info.ID) || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("backup with a missing blob: %v", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("a failed backup left %d entries", len(entries))
	}
}
