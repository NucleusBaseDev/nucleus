package files_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// A page made from a template serves the files its copied content refers
// to (FR-36, AD-20): the current content of the new page references them.
func TestTemplateCopyServesItsFiles(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	editor, reader, stranger := e.user(access.RoleEditor), e.user(access.RoleReadOnly), e.user(access.RoleNone)
	info, err := e.upload(editor, files.Item{Kind: files.KindPage, ID: e.page}, "chart.png", "image/png", int64(len(png)), png)
	if err != nil {
		t.Fatal(err)
	}
	e.run(e.root, kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1,
		"markdown": "![chart](nucleus://file/" + info.ID + ")\n"})
	e.run(e.root, kb.CmdSetPageTemplate, map[string]any{"orgId": e.org, "pageId": e.page, "isTemplate": true})
	tpl, ok, err := kb.NewReader(sqlite.NewKBStore(e.m)).Page(ctx, e.root, e.org, e.page)
	if err != nil || !ok {
		t.Fatalf("template: %v %v", ok, err)
	}

	copied := uuid.NewV7().String()
	e.run(editor, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": copied, "folderId": tpl.FolderID, "name": "Copy", "templateId": e.page})
	item := files.Item{Kind: files.KindPage, ID: copied}
	if _, err := e.r.Meta(ctx, reader, e.org, info.ID, item); err != nil {
		t.Fatalf("through the copy, to a reader: %v", err)
	}
	_, blob, raster, err := e.r.Open(ctx, reader, e.org, info.ID, item)
	if err != nil || raster != "image/png" {
		t.Fatalf("Open through the copy: %q, %v", raster, err)
	}
	_ = blob.Close()
	if _, err := e.r.Meta(ctx, stranger, e.org, info.ID, item); code(err) != pipeline.CodeNotFound {
		t.Fatalf("stranger: %v", err)
	}
}
