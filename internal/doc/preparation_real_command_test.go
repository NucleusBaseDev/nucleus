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
	e := &realEnv{ctx: ctx, cancel: cancel, m: m, d: pipeline.New(m, pipeline.Hooks{Actors: org.NewReader(sqlite.NewOrgStore(m)), Guards: []pipeline.Guard{kb.NonAIGuard{}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil), org: uuid.NewV7().String(), project: uuid.NewV7().String(), page: uuid.NewV7().String(), issue: uuid.NewV7().String()}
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

// foreignPage creates a page in another organization.
func (e *realEnv) foreignPage(t *testing.T, name string) {
	t.Helper()
	orgID := uuid.NewV7().String()
	raw, err := e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Other"}, "")
	if err != nil {
		t.Fatal(err)
	}
	var created org.CreateOrgResult
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatal(err)
	}
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": orgID, "folderId": created.Workspaces[0].HomeFolderID, "pageId": uuid.NewV7().String(), "name": name}, ""); err != nil {
		t.Fatal(err)
	}
}

// issueTree is the id and the description of the issue with the key.
func (e *realEnv) issueTree(t *testing.T, key string) (string, *doc.Doc) {
	t.Helper()
	i, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, key)
	if err != nil || !ok {
		t.Fatalf("%s: %v %v", key, ok, err)
	}
	d, err := doc.ParseJSON(i.Issue.Description)
	if err != nil {
		t.Fatal(err)
	}
	return i.Issue.ID, d
}

// checkOnlyReference checks that the page refers to the page want alone, and
// that the links to Target and Theirs stayed plain links.
func checkOnlyReference(t *testing.T, e *realEnv, want string) {
	t.Helper()
	reader := kb.NewReader(sqlite.NewKBStore(e.m))
	page, ok, err := reader.Page(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok {
		t.Fatalf("read page: %v %v", ok, err)
	}
	tree, err := doc.ParseJSON(page.Content)
	if err != nil {
		t.Fatal(err)
	}
	if refs := doc.References(tree); len(refs) != 1 || refs[0].TargetID != want {
		t.Fatalf("references = %+v, want only newly created accessible page %s", refs, want)
	}
	text, ok, err := reader.PageMarkdown(context.Background(), access.RootActor(org.RootUserID), e.org, e.page)
	if err != nil || !ok || !strings.Contains(text.Markdown, "nucleus://page/Target") || !strings.Contains(text.Markdown, "nucleus://page/Theirs") {
		t.Fatalf("unresolved old or foreign reference: %+v %v %v", text, ok, err)
	}
}

func waitFor(t *testing.T, ch <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(10 * time.Second):
		t.Fatal(failure)
	}
}

func waitDone(t *testing.T, done <-chan error, failure string) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal(failure)
	}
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
	target := uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": target, "name": "Target"}, ""); err != nil {
		t.Fatal(err)
	}
	e.foreignPage(t, "Theirs")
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
	waitFor(t, entered, "parse not reached")
	if _, err := e.run(kb.CmdRenamePage, map[string]any{"orgId": e.org, "pageId": target, "name": "Renamed"}, ""); err != nil {
		t.Fatal(err)
	}
	future := uuid.NewV7().String()
	if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": e.org, "folderId": e.home, "pageId": future, "name": "Future"}, ""); err != nil {
		t.Fatal(err)
	}
	release()
	waitDone(t, done, "write did not finish")
	checkOnlyReference(t, e, future)
}
