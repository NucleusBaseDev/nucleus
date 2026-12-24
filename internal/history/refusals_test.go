package history_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// refusal checks the whole error a client sees: code, message and details.
func refusal(t *testing.T, err error, want pipeline.Code, message string, details map[string]any) {
	t.Helper()
	pe := code(t, err, want)
	if pe.Message != message || !reflect.DeepEqual(pe.Details, details) {
		t.Fatalf("err = %q %v, want %q %v", pe.Message, pe.Details, message, details)
	}
}

// Keeping an unsaved copy accepts exactly what a page or description write
// accepts, so the three refuse the same tree in the same words.
func TestOversizeContentIsRefusedAlike(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	i := e.issue(e.project().ID)
	content := docOf(strings.Repeat("x", 2<<20))
	for _, c := range []struct {
		name, cmd string
		payload   map[string]any
	}{
		{"write page", kb.CmdUpdatePageContent, map[string]any{"pageId": p, "baseContentRevision": 1, "content": content}},
		{"write description", issues.CmdUpdateDescription, map[string]any{"issueId": i.ID, "baseContentRevision": 1, "content": content}},
		{"keep page", history.CmdKeepAsVersion, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": 1, "content": content}},
		{"keep issue", history.CmdKeepAsVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "baseContentRevision": 1, "content": content}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := e.as(root, id(), c.cmd, c.payload)
			refusal(t, err, pipeline.CodeTooLarge, "content is over 2097152 bytes", nil)
		})
	}
}

func TestBadIDsAreRefused(t *testing.T) {
	e := newEnv(t)
	p := e.page("Spec")
	bad := strings.ToUpper(id())
	dispatch := func(name string, payload map[string]any) func() error {
		return func() error {
			_, err := e.as(root, id(), name, payload)
			return err
		}
	}
	feed := func(f history.ActivityFilter) func() error {
		return func() error {
			_, _, err := e.r.Activity(context.Background(), root, e.org, e.ws, f, "", 10)
			return err
		}
	}
	for _, c := range []struct {
		name, field string
		run         func() error
	}{
		{"save", "itemId", dispatch(history.CmdSaveVersion, map[string]any{"itemKind": "page", "itemId": bad})},
		{"restore version", "versionId", dispatch(history.CmdRestoreVersion, map[string]any{"itemKind": "page", "itemId": p, "versionId": bad, "baseRevision": 1})},
		{"trash", "itemId", dispatch(history.CmdTrashItem, map[string]any{"itemKind": "page", "itemId": bad})},
		{"restore container", "itemId", dispatch(history.CmdRestoreItem, map[string]any{"itemKind": "project", "itemId": bad})},
		{"feed actor", "actorId", feed(history.ActivityFilter{ActorID: bad})},
		{"feed project", "projectId", feed(history.ActivityFilter{ProjectID: bad})},
		{"feed folder", "folderId", feed(history.ActivityFilter{FolderID: bad})},
		{"trash unit", "trashUnitId", func() error {
			_, err := e.r.TrashedItem(context.Background(), root, e.org, e.ws, bad)
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			refusal(t, c.run(), pipeline.CodeValidation, c.field+" must be a lowercase UUIDv7", map[string]any{"reason": c.field})
		})
	}
	if err := feed(history.ActivityFilter{})(); err != nil {
		t.Errorf("empty filter ids: %v", err)
	}
}
