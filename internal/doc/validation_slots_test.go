package doc_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Only large trees wait for a slot, and a waiter can give up.
func TestAcquireValidationBoundsLargeTreesOnly(t *testing.T) {
	large := doc.LargeDocumentBytes + 1
	var releases []func()
	for range 4 {
		release, err := doc.AcquireValidation(context.Background(), large)
		if err != nil {
			t.Fatal(err)
		}
		releases = append(releases, release)
	}
	ctx, cancel := context.WithCancel(context.Background())
	release, err := doc.AcquireValidation(ctx, doc.LargeDocumentBytes)
	if err != nil {
		t.Fatalf("a small tree waited: %v", err)
	}
	release()
	cancel()
	if _, err := doc.AcquireValidation(ctx, large); !errors.Is(err, context.Canceled) {
		t.Fatalf("a fifth large tree = %v, want canceled", err)
	}
	for _, r := range releases {
		r()
	}
	release, err = doc.AcquireValidation(context.Background(), large)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

// Reads share the validation slots across organizations and document kinds.
// A section read must parse the whole stored tree, even for a tiny section.
func TestMarkdownReadsWaitForLargeTreesOnly(t *testing.T) {
	e := newRealEnv(t)
	for _, kind := range []string{"page", "issue"} {
		name, key, id := oldUpdate(e, kind)
		_, err := e.run(name, map[string]any{
			"orgId": e.org, key: id, "baseContentRevision": 1,
			"markdown": "## Start\n\nShort\n\n## Rest\n\n" + strings.Repeat("x", doc.LargeDocumentBytes),
		}, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	small := uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{
		"orgId": e.org, "folderId": e.home, "pageId": small, "name": "Small", "markdown": "Tiny",
	}, ""); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		release, err := doc.AcquireValidation(e.ctx, doc.LargeDocumentBytes+1)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	pages := kb.NewReader(sqlite.NewKBStore(e.m))
	tickets := issues.NewReader(sqlite.NewIssuesStore(e.m))
	root := access.RootActor(org.RootUserID)
	ctx, cancel := context.WithTimeout(e.ctx, 3*time.Second)
	defer cancel()
	if p, ok, err := pages.PageMarkdown(ctx, root, e.org, small); err != nil || !ok || p.Markdown != "Tiny\n" {
		t.Fatalf("small page with all slots taken = %q, %v, %v", p.Markdown, ok, err)
	}
	for _, read := range []string{"page", "folder", "page section", "issue", "issue section"} {
		t.Run(read, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(e.ctx, 100*time.Millisecond)
			defer cancel()
			var err error
			switch read {
			case "page":
				_, _, err = pages.PageMarkdown(ctx, root, e.org, e.page)
			case "folder":
				_, _, err = pages.FolderPages(ctx, root, e.org, e.home, "", 10)
			case "page section":
				_, _, err = pages.Section(ctx, root, e.org, e.page, "Start")
			case "issue":
				_, _, err = tickets.IssueMarkdown(ctx, root, e.org, "BLD-1")
			case "issue section":
				_, _, err = tickets.DescriptionSection(ctx, root, e.org, "BLD-1", "Start")
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("read with all slots taken = %v, want deadline exceeded", err)
			}
		})
	}
}
