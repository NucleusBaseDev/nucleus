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
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

type realEnv struct {
	ctx                                 context.Context
	cancel                              context.CancelFunc
	d                                   *pipeline.Dispatcher
	m                                   *sqlite.Manager
	org, home, ws, project, page, issue string
}

func newRealEnv(t *testing.T) *realEnv {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); _ = m.Close() })
	e := &realEnv{ctx: ctx, cancel: cancel, m: m, d: pipeline.New(m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil), org: uuid.NewV7().String(), project: uuid.NewV7().String(), page: uuid.NewV7().String(), issue: uuid.NewV7().String()}
	raw, err := e.run(org.CmdCreateOrg, map[string]any{"orgId": e.org, "name": "Acme"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var created org.CreateOrgResult
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	e.home = created.Workspaces[0].HomeFolderID
	e.ws = created.Workspaces[0].ID
	for _, v := range []struct {
		name    string
		payload map[string]any
	}{
		{issues.CmdCreateProject, map[string]any{"orgId": e.org, "workspaceId": e.ws, "projectId": e.project, "name": "Build", "keyPrefix": "BLD"}},
		{kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": e.page, "name": "Existing"}},
		{issues.CmdCreateIssue, map[string]any{"orgId": e.org, "projectId": e.project, "issueId": e.issue, "title": "Existing"}},
	} {
		if _, err := e.run(v.name, v.payload, ""); err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
	}
	return e
}
func (e *realEnv) run(name string, payload any, id string) (json.RawMessage, error) {
	return e.runAs(name, payload, id, access.RootActor(org.RootUserID))
}
func (e *realEnv) runAs(name string, payload any, id string, actor access.Actor) (json.RawMessage, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if id == "" {
		id = uuid.NewV7().String()
	}
	return e.d.Dispatch(e.ctx, pipeline.Envelope{CommandID: id, Name: name, Payload: b, Actor: actor})
}

func TestAllSingleMarkdownCommandsPrepareOnceWithoutHoldingWriter(t *testing.T) {
	for _, kind := range []string{"page create", "page update", "issue create", "issue update"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			var name string
			var payload map[string]any
			switch kind {
			case "page create":
				name = kb.CmdCreatePage
				payload = map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "New", "markdown": "# hello"}
			case "page update":
				name = kb.CmdUpdatePageContent
				payload = map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "# hello"}
			case "issue create":
				name = issues.CmdCreateIssue
				payload = map[string]any{"orgId": e.org, "projectId": e.project, "issueId": uuid.NewV7().String(), "title": "New", "markdown": "# hello"}
			case "issue update":
				name = issues.CmdUpdateDescription
				payload = map[string]any{"orgId": e.org, "issueId": e.issue, "baseContentRevision": 1, "markdown": "# hello"}
			}
			entered, resume := make(chan struct{}), make(chan struct{})
			var once sync.Once
			var calls atomic.Int64
			release := func() { once.Do(func() { close(resume) }) }
			restore := doc.SetPreparationHookForTest(func() {
				if calls.Add(1) == 1 {
					close(entered)
				}
				<-resume
			})
			done := make(chan error, 1)
			var workers sync.WaitGroup
			workers.Add(1)
			go func() { defer workers.Done(); _, err := e.run(name, payload, ""); done <- err }()
			t.Cleanup(func() {
				release()
				e.cancel()
				workers.Wait()
				restore()
			})
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("main parse did not start")
			}
			other := make(chan error, 1)
			workers.Add(1)
			go func() {
				defer workers.Done()
				_, err := e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.org, "parentId": e.home, "folderId": uuid.NewV7().String(), "name": "Other"}, "")
				other <- err
			}()
			select {
			case err := <-other:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("main parse held organization writer")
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
			if got := calls.Load(); got != 1 {
				t.Fatalf("main parser ran %d times, want 1", got)
			}
		})
	}
}

func contentTree(text string) map[string]any {
	return map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "paragraph", "attrs": map[string]any{"id": uuid.NewV7().String()}, "content": []any{map[string]any{"type": "text", "text": text}}}}}
}

func TestRealUpdatesRecheckStaleRevisionAfterParsing(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			var name, key, id string
			if kind == "page" {
				name = kb.CmdUpdatePageContent
				key = "pageId"
				id = e.page
			} else {
				name = issues.CmdUpdateDescription
				key = "issueId"
				id = e.issue
			}
			entered, resume := make(chan struct{}), make(chan struct{})
			var once sync.Once
			var count atomic.Int64
			release := func() { once.Do(func() { close(resume) }) }
			restore := doc.SetPreparationHookForTest(func() {
				if count.Add(1) == 1 {
					close(entered)
					<-resume
				}
			})
			finished := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				defer close(finished)
				_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "slow"}, "")
				done <- err
			}()
			t.Cleanup(func() {
				release()
				e.cancel()
				<-finished
				restore()
			})
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("parse not reached")
			}
			if _, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "content": contentTree("fast")}, ""); err != nil {
				t.Fatal(err)
			}
			release()
			select {
			case err := <-done:
				if err == nil || pipeline.AsError(err).Code != pipeline.CodeStaleRevision {
					t.Fatalf("got %v, want stale", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("stale write did not finish")
			}
		})
	}
}

func TestRealPageReplayDuringPreparation(t *testing.T) {
	e := newRealEnv(t)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var count atomic.Int64
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() {
		if count.Add(1) == 1 {
			close(entered)
			<-resume
		}
	})
	payload := map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "Replay", "markdown": "# same"}
	id := uuid.NewV7().String()
	type response struct {
		raw json.RawMessage
		err error
	}
	done := make(chan response, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		raw, err := e.run(kb.CmdCreatePage, payload, id)
		done <- response{raw, err}
	}()
	t.Cleanup(func() {
		release()
		e.cancel()
		<-finished
		restore()
	})
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("parse not reached")
	}
	expected, err := e.run(kb.CmdCreatePage, payload, id)
	if err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case got := <-done:
		if got.err != nil || string(got.raw) != string(expected) {
			t.Fatalf("replay %s %v, want %s", got.raw, got.err, expected)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("replay did not finish")
	}
	if _, err := e.run(kb.CmdCreatePage, payload, id); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 2 {
		t.Fatalf("replay triggered extra parsing: %d", count.Load())
	}
}

func TestEarlierErrorsAndExistingItemsDoNotWaitForPreparation(t *testing.T) {
	e := newRealEnv(t)
	_, release1, err := doc.PrepareMarkdown(context.Background(), "slot 1")
	if err != nil {
		t.Fatal(err)
	}
	defer release1()
	_, release2, err := doc.PrepareMarkdown(context.Background(), "slot 2")
	if err != nil {
		t.Fatal(err)
	}
	defer release2()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	e.ctx = ctx
	cases := []struct {
		name    string
		payload map[string]any
		want    pipeline.Code
	}{
		{kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "", "markdown": "value"}, pipeline.CodeValidation},
		{kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": e.page, "name": "Existing", "markdown": "value"}, ""},
		{issues.CmdCreateIssue, map[string]any{"orgId": e.org, "projectId": e.project, "issueId": e.issue, "title": "Existing", "markdown": "value"}, ""},
		{issues.CmdCreateIssue, map[string]any{"orgId": e.org, "projectId": e.project, "issueId": uuid.NewV7().String(), "title": "", "markdown": "value"}, pipeline.CodeValidation},
	}
	for _, tc := range cases {
		_, err := e.run(tc.name, tc.payload, "")
		if tc.want == "" {
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
		} else if err == nil || pipeline.AsError(err).Code != tc.want {
			t.Fatalf("%s: got %v, want %s", tc.name, err, tc.want)
		}
	}
	// Bulk continues to use its existing transaction path and does not wait
	// for a single-item preparation slot.
	if _, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "Bulk", "markdown": "bulk text"}}}, ""); err != nil {
		t.Fatalf("bulk while slots full: %v", err)
	}
	body, _ := json.Marshal(map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "Denied", "markdown": "x"})
	_, err = e.d.Dispatch(ctx, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: kb.CmdCreatePage, Payload: body})
	if err == nil || pipeline.AsError(err).Code != pipeline.CodeUnauthenticated {
		t.Fatalf("unauthorized: %v", err)
	}
	if ctx.Err() != nil {
		t.Fatalf("early result waited for preparation: %v", ctx.Err())
	}
	waitCtx, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	e.ctx = waitCtx
	_, err = e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "Waiter", "markdown": "wait"}, "")
	if err == nil || waitCtx.Err() == nil {
		t.Fatalf("blocked waiter did not cancel: %v", err)
	}
}

func TestRealGuardRecheckedAfterPreparation(t *testing.T) {
	e := newRealEnv(t)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() { close(entered); <-resume })
	finished, done := make(chan struct{}), make(chan error, 1)
	agent := access.AgentActor(org.RootUserID, "root", "test")
	agent.Root = true
	go func() {
		defer close(finished)
		_, err := e.runAs(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "must not persist"}, "", agent)
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("parse not reached")
	}
	if _, err := e.run(kb.CmdSetNonAITag, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.page}, ""); err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeNonAI {
			t.Fatalf("guard result: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("guarded write did not finish")
	}
	reader := kb.NewReader(sqlite.NewKBStore(e.m))
	page, ok, err := reader.PageMarkdown(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok || strings.Contains(page.Markdown, "must not persist") {
		t.Fatalf("page after refusal: %+v %v %v", page, ok, err)
	}
	versions, ok, err := history.NewReader(sqlite.NewHistoryStore(e.m)).Versions(context.Background(), access.RootActor(org.RootUserID), e.org, "page", e.page, "", 0)
	if err != nil || !ok || len(versions.Versions) != 0 {
		t.Fatalf("probe persisted a version: %+v %v %v", versions, ok, err)
	}
}

func TestEarlierErrorsAndStaleBeatInvalidMarkdown(t *testing.T) {
	e := newRealEnv(t)
	inputs := []string{strings.Repeat("x", doc.MaxMarkdownBytes+1), strings.Repeat("(", 300)}
	for _, markdown := range inputs {
		_, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": uuid.NewV7().String(), "name": "", "markdown": markdown}, "")
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeValidation || pipeline.AsError(err).Details["reason"] != "name_empty" {
			t.Fatalf("earlier name error: %v", err)
		}
		_, err = e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 42, "markdown": markdown}, "")
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeStaleRevision {
			t.Fatalf("earlier stale revision: %v", err)
		}
	}
}

func TestReferencesResolveAgainstCurrentTransaction(t *testing.T) {
	e := newRealEnv(t)
	target, foreignOrg, foreignPage := uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": target, "name": "Target"}, ""); err != nil {
		t.Fatal(err)
	}
	raw, err := e.run(org.CmdCreateOrg, map[string]any{"orgId": foreignOrg, "name": "Other"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var foreign org.CreateOrgResult
	if err := json.Unmarshal(raw, &foreign); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": foreignOrg, "folderId": foreign.Workspaces[0].HomeFolderID, "pageId": foreignPage, "name": "Theirs"}, ""); err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() { close(entered); <-resume })
	finished, done := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(finished)
		_, err := e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "[old](nucleus://page/Target) [new](nucleus://page/Future) [foreign](nucleus://page/Theirs)"}, "")
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("parse not reached")
	}
	if _, err := e.run(kb.CmdRenamePage, map[string]any{"orgId": e.org, "pageId": target, "name": "Renamed"}, ""); err != nil {
		t.Fatal(err)
	}
	future := uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": future, "name": "Future"}, ""); err != nil {
		t.Fatal(err)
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
	reader := kb.NewReader(sqlite.NewKBStore(e.m))
	page, ok, err := reader.Page(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok {
		t.Fatalf("read page: %v %v", ok, err)
	}
	tree, err := doc.ParseJSON(page.Content)
	if err != nil {
		t.Fatal(err)
	}
	refs := doc.References(tree)
	if len(refs) != 1 || refs[0].TargetID != future {
		t.Fatalf("references = %+v, want only newly created accessible page %s", refs, future)
	}
	text, ok, err := reader.PageMarkdown(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok || !strings.Contains(text.Markdown, "nucleus://page/Target") || !strings.Contains(text.Markdown, "nucleus://page/Theirs") {
		t.Fatalf("unresolved old or foreign reference: %+v %v %v", text, ok, err)
	}
}
