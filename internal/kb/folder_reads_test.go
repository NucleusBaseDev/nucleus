package kb_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Observe the real store at the boundary where a folder query could pull
// every raw tree into memory, including the page used only for lookahead.
type folderReads struct {
	kb.Store
	bodies   []string
	previous []byte
}

func (s *folderReads) ChildPages(ctx context.Context, orgID, folderID, after string, limit int, content bool) ([]kb.Page, error) {
	if content {
		return nil, fmt.Errorf("folder metadata query requested %d page bodies", limit)
	}
	return s.Store.ChildPages(ctx, orgID, folderID, after, limit, content)
}

func (s *folderReads) Page(ctx context.Context, orgID, pageID string) (kb.Page, bool, bool, error) {
	s.bodies = append(s.bodies, pageID)
	// A reader that collects bodies before parsing will see invalid JSON.
	clear(s.previous)
	p, enabled, found, err := s.Store.Page(ctx, orgID, pageID)
	s.previous = p.Content
	return p, enabled, found, err
}

func TestFolderPagesBoundedReads(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := e.folder(e.home, "Reading")
	var want []string
	for i := range 23 {
		p := id()
		want = append(want, p)
		e.must(kb.CmdCreatePage, map[string]any{"folderId": f, "pageId": p, "name": fmt.Sprintf("%02d", i), "markdown": strings.Repeat("x", 4096)})
	}
	store := &folderReads{Store: sqlite.NewKBStore(e.m)}
	r := kb.NewReader(store)
	var got []string
	after := ""
	for _, end := range []int{20, 23} {
		batch, ok, err := r.FolderPages(t.Context(), root, e.org, f, after, 20)
		if err != nil || !ok {
			t.Fatalf("read after %q: ok=%v err=%v", after, ok, err)
		}
		for _, p := range batch.Pages {
			got = append(got, p.ID)
			after = p.ID
		}
		if !slices.Equal(got, want[:end]) || batch.More != (end < len(want)) {
			t.Fatalf("through %d: pages=%v more=%v", end, got, batch.More)
		}
		// Resuming also reads the cursor page to check its folder membership.
		if end == 20 && !slices.Equal(store.bodies, want[:end]) {
			t.Fatalf("first batch loaded %d bodies, want only its own 20 in order", len(store.bodies))
		}
	}
}
