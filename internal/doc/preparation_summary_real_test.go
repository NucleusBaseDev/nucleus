package doc_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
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

func TestPreparedSummaryReleasesWriterAndResolvesCurrentReferences(t *testing.T) {
	e := newRealEnv(t)
	target := uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": target, "name": "Target"}, ""); err != nil {
		t.Fatal(err)
	}
	otherOrg := uuid.NewV7().String()
	raw, err := e.run(org.CmdCreateOrg, map[string]any{"orgId": otherOrg, "name": "Other"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var other org.CreateOrgResult
	if err := json.Unmarshal(raw, &other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": otherOrg, "folderId": other.Workspaces[0].HomeFolderID, "pageId": uuid.NewV7().String(), "name": "Theirs"}, ""); err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var calls atomic.Int64
	var workers sync.WaitGroup
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetSummaryParseHookForTest(func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	})
	done := make(chan error, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		_, err := e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "<details>\n<summary>[old](nucleus://page/Target) [new](nucleus://page/Future) [foreign](nucleus://page/Theirs)</summary>\nbody\n</details>\n"}, "")
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); workers.Wait(); restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("summary parse not reached")
	}
	future := uuid.NewV7().String()
	otherDone := make(chan error, 1)
	workers.Add(1)
	go func() {
		defer workers.Done()
		_, err := e.run(kb.CmdRenamePage, map[string]any{"orgId": e.org, "pageId": target, "name": "Renamed"}, "")
		if err == nil {
			_, err = e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": future, "name": "Future"}, "")
		}
		otherDone <- err
	}()
	select {
	case err := <-otherDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("competing write did not finish while summary parsing was paused")
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("write did not finish")
	}
	if calls.Load() != 1 {
		t.Fatalf("summary parsed %d times", calls.Load())
	}
	reader := kb.NewReader(sqlite.NewKBStore(e.m))
	page, ok, err := reader.Page(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok {
		t.Fatalf("page: %v %v", ok, err)
	}
	tree, err := doc.ParseJSON(page.Content)
	if err != nil {
		t.Fatal(err)
	}
	if refs := doc.References(tree); len(refs) != 1 || refs[0].TargetID != future {
		t.Fatalf("summary refs: %+v", refs)
	}
	text, ok, err := reader.PageMarkdown(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok || !strings.Contains(text.Markdown, "nucleus://page/Target") || !strings.Contains(text.Markdown, "nucleus://page/Theirs") {
		t.Fatalf("unresolved summary references: %+v %v %v", text, ok, err)
	}
}

func TestPreparedDuplicateBulkSummaryResolvesEachItemInOrder(t *testing.T) {
	e := newRealEnv(t)
	shared := "<details>\n<summary>[BLD-3]</summary>\nbody\n</details>\n"
	var calls atomic.Int64
	restore := doc.SetSummaryParseHookForTest(func() { calls.Add(1) })
	defer restore()
	_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
		map[string]any{"title": "Before", "markdown": shared}, map[string]any{"title": "Target"}, map[string]any{"title": "After", "markdown": shared},
	}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("duplicate summaries parsed %d times", calls.Load())
	}
	reader := issues.NewReader(sqlite.NewIssuesStore(e.m))
	actor := access.RootActor(org.RootUserID)
	first, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-2")
	if err != nil || !ok {
		t.Fatalf("first %v %v", ok, err)
	}
	target, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-3")
	if err != nil || !ok {
		t.Fatalf("target %v %v", ok, err)
	}
	last, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-4")
	if err != nil || !ok {
		t.Fatalf("last %v %v", ok, err)
	}
	firstDoc, err := doc.ParseJSON(first.Issue.Description)
	if err != nil {
		t.Fatal(err)
	}
	lastDoc, err := doc.ParseJSON(last.Issue.Description)
	if err != nil {
		t.Fatal(err)
	}
	if refs := doc.References(firstDoc); len(refs) != 0 {
		t.Fatalf("premature summary ref %+v", refs)
	}
	if refs := doc.References(lastDoc); len(refs) != 1 || refs[0].TargetID != target.Issue.ID {
		t.Fatalf("later summary ref %+v", refs)
	}
}

func TestCanceledBulkSummaryPreparationRollsBackAndReleasesCapacity(t *testing.T) {
	e := newRealEnv(t)
	ctx, cancel := context.WithCancel(e.ctx)
	e.ctx = ctx
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetSummaryParseHookForTest(func() { close(entered); <-resume })
	finished, done := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(finished)
		_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
			map[string]any{"title": "Earlier"},
			map[string]any{"title": "Prepared", "markdown": "<details><summary>paused</summary>\nbody\n</details>\n"},
		}}, "")
		done <- err
	}()
	t.Cleanup(func() { cancel(); release(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bulk summary preparation did not start")
	}
	cancel()
	release()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled batch succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("canceled batch did not finish")
	}
	<-finished
	restore()
	reader := issues.NewReader(sqlite.NewIssuesStore(e.m))
	actor := access.RootActor(org.RootUserID)
	for _, key := range []string{"BLD-2", "BLD-3"} {
		if _, ok, err := reader.IssueByKey(context.Background(), actor, e.org, key); err != nil || ok {
			t.Fatalf("canceled batch committed %s: exists=%v err=%v", key, ok, err)
		}
	}
	check, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	_, release1, err := doc.PrepareMarkdown(check, "first")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := doc.PrepareMarkdown(check, "second")
	if err != nil {
		t.Fatalf("canceled batch leaked a preparation slot: %v", err)
	}
	release2()
}

func TestOverThresholdBulkKeepsLegacySummaryParsing(t *testing.T) {
	e := newRealEnv(t)
	_, r1, err := doc.PrepareMarkdown(context.Background(), "slot 1")
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	_, r2, err := doc.PrepareMarkdown(context.Background(), "slot 2")
	if err != nil {
		t.Fatal(err)
	}
	defer r2()
	// Each document is valid and its raw HTML payload is discarded.
	md := "<details><summary>text</summary>\n<script>\n" + strings.Repeat("x", 3<<20) + "\n</script>\n</details>\n"
	var calls atomic.Int64
	restore := doc.SetSummaryParseHookForTest(func() { calls.Add(1) })
	defer restore()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	e.ctx = ctx
	_, err = e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "One", "markdown": md}, map[string]any{"title": "Two", "markdown": md}, map[string]any{"title": "Three", "markdown": md}}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("legacy batch parsed summaries %d times, want 3", calls.Load())
	}
}
