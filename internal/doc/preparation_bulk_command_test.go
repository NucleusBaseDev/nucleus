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

func TestBulkPreparationReusesParseAndResolvesEachItemInOrder(t *testing.T) {
	e := newRealEnv(t)
	// Existing fixture issue is BLD-1; the second batch item will be BLD-3.
	shared := "See [BLD-3]"
	payload := map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
		map[string]any{"title": "Before", "markdown": shared},
		map[string]any{"title": "Target", "markdown": "unique target"},
		map[string]any{"title": "After", "markdown": shared},
	}}
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var calls atomic.Int64
	var workers sync.WaitGroup
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-resume
	})
	t.Cleanup(func() { release(); e.cancel(); workers.Wait(); restore() })
	done := make(chan error, 1)
	workers.Add(1)
	go func() { defer workers.Done(); _, err := e.run(issues.CmdCreateIssues, payload, ""); done <- err }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bulk parse not reached")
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
		t.Fatal("bulk parse held organization writer")
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("bulk write did not finish")
	}
	if calls.Load() != 2 {
		t.Fatalf("main parser ran %d times for two unique sources", calls.Load())
	}
	reader := issues.NewReader(sqlite.NewIssuesStore(e.m))
	actor := access.RootActor(org.RootUserID)
	before, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-2")
	if err != nil || !ok {
		t.Fatalf("first: %v %v", ok, err)
	}
	target, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-3")
	if err != nil || !ok {
		t.Fatalf("target: %v %v", ok, err)
	}
	after, ok, err := reader.IssueByKey(context.Background(), actor, e.org, "BLD-4")
	if err != nil || !ok {
		t.Fatalf("last: %v %v", ok, err)
	}
	first, err := doc.ParseJSON(before.Issue.Description)
	if err != nil {
		t.Fatal(err)
	}
	last, err := doc.ParseJSON(after.Issue.Description)
	if err != nil {
		t.Fatal(err)
	}
	if refs := doc.References(first); len(refs) != 0 {
		t.Fatalf("premature reference: %+v", refs)
	}
	if refs := doc.References(last); len(refs) != 1 || refs[0].TargetID != target.Issue.ID {
		t.Fatalf("later reference: %+v target=%s", refs, target.Issue.ID)
	}
}

func TestBulkAbovePreparationThresholdUsesExistingPath(t *testing.T) {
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
	// Raw HTML is dropped, so these individually valid inputs do not exceed the stored-content limit.
	md := "<script>\n" + strings.Repeat("x", 3<<20) + "\n</script>\n"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	e.ctx = ctx
	raw, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
		map[string]any{"title": "One", "markdown": md}, map[string]any{"title": "Two", "markdown": md}, map[string]any{"title": "Three", "markdown": md},
	}}, "")
	if err != nil {
		t.Fatalf("oversized aggregate changed behavior: %v", err)
	}
	var got issues.IssuesCreated
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Issues) != 3 {
		t.Fatalf("bulk result: %+v %v", got, err)
	}
}

type bulkGuard struct{ deny *atomic.Bool }

func (g bulkGuard) Check(_ context.Context, _ pipeline.Tx, c *pipeline.Call) error {
	if c.Name == issues.CmdCreateIssues && g.deny.Load() {
		return pipeline.Errorf(pipeline.CodeForbidden, "denied")
	}
	return nil
}

func TestBulkPreparationRechecksGuardAndRollsBack(t *testing.T) {
	e := newRealEnv(t)
	var deny atomic.Bool
	e.d = pipeline.New(e.m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}, bulkGuard{&deny}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() { close(entered); <-resume })
	done, finished := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(finished)
		_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "Denied", "markdown": "x"}}}, "")
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bulk parse not reached")
	}
	deny.Store(true)
	release()
	select {
	case err := <-done:
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeForbidden {
			t.Fatalf("guard result %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("guarded bulk did not finish")
	}
	_, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, "BLD-2")
	if err != nil || ok {
		t.Fatalf("partially committed: %v %v", ok, err)
	}
}

func TestBulkReplayDuringPreparation(t *testing.T) {
	e := newRealEnv(t)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	var calls atomic.Int64
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	})
	payload := map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "One", "markdown": "same"}}}
	id := uuid.NewV7().String()
	type response struct {
		raw json.RawMessage
		err error
	}
	done := make(chan response, 1)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		raw, err := e.run(issues.CmdCreateIssues, payload, id)
		done <- response{raw, err}
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("parse not reached")
	}
	expected, err := e.run(issues.CmdCreateIssues, payload, id)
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
	if _, err := e.run(issues.CmdCreateIssues, payload, id); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("subsequent replay parsed input: calls=%d", calls.Load())
	}
}

func TestBulkInvalidMarkdownAndWorkLimitStayAtomic(t *testing.T) {
	t.Run("per-item refusal", func(t *testing.T) {
		e := newRealEnv(t)
		input := strings.Repeat("x", doc.MaxMarkdownBytes+1)
		_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "Valid", "markdown": "text"}, map[string]any{"title": "Too big", "markdown": input}}}, "")
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeTooLarge || pipeline.AsError(err).Details["reason"] != "items" {
			t.Fatalf("refusal: %v", err)
		}
		_, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, "BLD-2")
		if err != nil || ok {
			t.Fatalf("batch partially committed: %v %v", ok, err)
		}
	})
	t.Run("aggregate work", func(t *testing.T) {
		e := newRealEnv(t)
		md := strings.Repeat("*", 24000)
		cost, err := doc.MarkdownWork(md)
		if err != nil || 3*cost <= doc.MaxMarkdownWork {
			t.Fatalf("fixture work=%d err=%v", cost, err)
		}
		var parsed atomic.Int64
		restore := doc.SetPreparationHookForTest(func() { parsed.Add(1) })
		defer restore()
		_, err = e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "One", "markdown": md}, map[string]any{"title": "Two", "markdown": md}, map[string]any{"title": "Three", "markdown": md}}}, "")
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeTooLarge || pipeline.AsError(err).Details["reason"] != "markdown_complexity" {
			t.Fatalf("aggregate work: %v", err)
		}
		if parsed.Load() != 0 {
			t.Fatal("aggregate refusal parsed Markdown")
		}
	})
}

func TestBulkRefusalsPreserveItemOrderAndDetailsAroundPreparedItem(t *testing.T) {
	e := newRealEnv(t)
	_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
		map[string]any{"clientId": "before", "title": ""},
		map[string]any{"clientId": "prepared", "title": "Prepared", "markdown": "valid"},
		map[string]any{"clientId": "status", "title": "Invalid status", "status": "missing"},
		map[string]any{"clientId": "markdown", "title": "Invalid Markdown", "markdown": strings.Repeat("(", 300)},
		map[string]any{"clientId": "too-large", "title": "Oversized", "markdown": strings.Repeat("x", doc.MaxMarkdownBytes+1)},
	}}, "")
	if err == nil || pipeline.AsError(err).Code != pipeline.CodeValidation || pipeline.AsError(err).Details["reason"] != "items" {
		t.Fatalf("batch refusal: %v", err)
	}
	items, ok := pipeline.AsError(err).Details["items"].([]map[string]any)
	if !ok || len(items) != 4 {
		t.Fatalf("refusal items: %#v", pipeline.AsError(err).Details["items"])
	}
	for i, want := range []struct {
		index            int
		clientID, reason string
		code             pipeline.Code
	}{{0, "before", "title_empty", pipeline.CodeValidation}, {2, "status", "status", pipeline.CodeValidation}, {3, "markdown", "markdown", pipeline.CodeValidation}, {4, "too-large", "", pipeline.CodeTooLarge}} {
		item := items[i]
		details, ok := item["details"].(map[string]any)
		if item["index"] != want.index || item["clientId"] != want.clientID || item["code"] != want.code || (want.reason != "" && (!ok || details["reason"] != want.reason)) || (want.reason == "" && ok) {
			t.Fatalf("item %d = %#v; want index=%d clientId=%s code=%s reason=%s", i, item, want.index, want.clientID, want.code, want.reason)
		}
		if want.clientID == "status" && details["valid"] == nil {
			t.Fatalf("status options missing: %#v", details)
		}
	}
	_, ok, err = issues.NewReader(sqlite.NewIssuesStore(e.m)).IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, "BLD-2")
	if err != nil || ok {
		t.Fatalf("prepared item was not rolled back: %v %v", ok, err)
	}
}

type changedChildGuard struct {
	deny           *atomic.Bool
	earlierPresent *atomic.Bool
}

func (g changedChildGuard) Check(ctx context.Context, tx pipeline.Tx, c *pipeline.Call) error {
	if c.Parent != nil && c.Name == issues.CmdCreateIssue && g.deny.Load() {
		if child, ok := c.Command.(*issues.CreateIssue); ok && child.Title == "Denied" {
			_, found, err := tx.Port(issues.PortIssues).(issues.Port).IssueIDByKey(ctx, "BLD-2")
			if err != nil {
				return err
			}
			g.earlierPresent.Store(found)
			return pipeline.Errorf(pipeline.CodeForbidden, "child denied")
		}
	}
	return nil
}

func TestBulkChildGuardRecheckedAfterPreparation(t *testing.T) {
	e := newRealEnv(t)
	var deny atomic.Bool
	var earlierPresent atomic.Bool
	e.d = pipeline.New(e.m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}, changedChildGuard{&deny, &earlierPresent}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil)
	entered, resume := make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() { close(entered); <-resume })
	done, finished := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(finished)
		_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
			map[string]any{"clientId": "earlier", "title": "Earlier"},
			map[string]any{"clientId": "denied", "title": "Denied", "markdown": "x"},
		}}, "")
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("bulk parse not reached")
	}
	deny.Store(true)
	release()
	select {
	case err := <-done:
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeForbidden || pipeline.AsError(err).Details["reason"] != "items" {
			t.Fatalf("child guard refusal: %v", err)
		}
		items, ok := pipeline.AsError(err).Details["items"].([]map[string]any)
		if !ok || len(items) != 1 || items[0]["clientId"] != "denied" || items[0]["code"] != pipeline.CodeForbidden {
			t.Fatalf("child refusal: %#v", pipeline.AsError(err).Details["items"])
		}
	case <-time.After(10 * time.Second):
		t.Fatal("guarded batch did not finish")
	}
	if !earlierPresent.Load() {
		t.Fatal("earlier item was not visible in the final transaction before the child refusal")
	}
	reader := issues.NewReader(sqlite.NewIssuesStore(e.m))
	for _, key := range []string{"BLD-2", "BLD-3"} {
		if _, ok, err := reader.IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, key); err != nil || ok {
			t.Fatalf("partial batch %s: %v %v", key, ok, err)
		}
	}
}

type probeEarlierGuard struct{ seen *atomic.Bool }

func (g probeEarlierGuard) Check(ctx context.Context, tx pipeline.Tx, c *pipeline.Call) error {
	if c.Parent != nil && c.Name == issues.CmdCreateIssue {
		if child, ok := c.Command.(*issues.CreateIssue); ok && child.Title == "Panic" {
			_, found, err := tx.Port(issues.PortIssues).(issues.Port).IssueIDByKey(ctx, "BLD-2")
			if err != nil {
				return err
			}
			g.seen.Store(found)
		}
	}
	return nil
}

func TestRealBulkParserPanicRollsBackProbeAndReleasesWriter(t *testing.T) {
	e := newRealEnv(t)
	var sawEarlier atomic.Bool
	e.d = pipeline.New(e.m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}, probeEarlierGuard{&sawEarlier}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil)
	restore := doc.SetPreparationHookForTest(func() { panic("forced batch parser panic") })
	func() {
		defer func() {
			if recover() == nil {
				t.Error("expected parser panic")
			}
		}()
		_, _ = e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{
			map[string]any{"title": "Earlier"},
			map[string]any{"title": "Panic", "markdown": "x"},
		}}, "")
	}()
	restore()
	if !sawEarlier.Load() {
		t.Fatal("earlier item was not visible in the probe transaction before the parser panic")
	}
	reader := issues.NewReader(sqlite.NewIssuesStore(e.m))
	for _, key := range []string{"BLD-2", "BLD-3"} {
		if _, ok, err := reader.IssueByKey(context.Background(), access.RootActor(org.RootUserID), e.org, key); err != nil || ok {
			t.Fatalf("probe partially committed %s: %v %v", key, ok, err)
		}
	}
	if _, err := e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.org, "parentId": e.home, "folderId": uuid.NewV7().String(), "name": "After panic"}, ""); err != nil {
		t.Fatalf("writer unavailable after panic: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, first, err := doc.PrepareMarkdown(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	_, second, err := doc.PrepareMarkdown(ctx, "second")
	if err != nil {
		t.Fatalf("panic leaked permit: %v", err)
	}
	second()
}

type finalBulkGuard struct {
	seen    atomic.Int64
	entered chan struct{}
	resume  chan struct{}
}

func (g *finalBulkGuard) Check(ctx context.Context, _ pipeline.Tx, c *pipeline.Call) error {
	if c.Name == issues.CmdCreateIssues && g.seen.Add(1) == 2 {
		close(g.entered)
		select {
		case <-g.resume:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func TestPreparedBulkRetainsPermitThroughFinalTransaction(t *testing.T) {
	e := newRealEnv(t)
	guard := &finalBulkGuard{entered: make(chan struct{}), resume: make(chan struct{})}
	e.d = pipeline.New(e.m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}, guard}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{}}, nil)
	var once sync.Once
	releaseBulk := func() { once.Do(func() { close(guard.resume) }) }
	done, finished := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(finished)
		_, err := e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "Held", "markdown": "held"}}}, "")
		done <- err
	}()
	t.Cleanup(func() { releaseBulk(); e.cancel(); <-finished })
	select {
	case <-guard.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("final transaction not reached")
	}
	_, releaseOther, err := doc.PrepareMarkdown(context.Background(), "other slot")
	if err != nil {
		t.Fatal(err)
	}
	defer releaseOther()
	waitCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := doc.PrepareMarkdown(waitCtx, "waiting"); err == nil || waitCtx.Err() == nil {
		t.Fatalf("preparation did not wait for held bulk permit: %v", err)
	}
	releaseBulk()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("bulk did not finish")
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	_, releaseWaiter, err := doc.PrepareMarkdown(ctx, "after bulk")
	if err != nil {
		t.Fatalf("bulk did not release its permit: %v", err)
	}
	releaseWaiter()
}

func TestBulkPreparationCapacityWaitCancels(t *testing.T) {
	e := newRealEnv(t)
	_, release1, err := doc.PrepareMarkdown(context.Background(), "slot 1")
	if err != nil {
		t.Fatal(err)
	}
	_, release2, err := doc.PrepareMarkdown(context.Background(), "slot 2")
	if err != nil {
		release1()
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	e.ctx = ctx
	_, err = e.run(issues.CmdCreateIssues, map[string]any{"orgId": e.org, "projectId": e.project, "issues": []any{map[string]any{"title": "Waiting", "markdown": "x"}}}, "")
	release1()
	release2()
	if err == nil || ctx.Err() == nil {
		t.Fatalf("capacity waiter did not cancel: %v", err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	_, done1, err := doc.PrepareMarkdown(ctx2, "new 1")
	if err != nil {
		t.Fatal(err)
	}
	defer done1()
	_, done2, err := doc.PrepareMarkdown(ctx2, "new 2")
	if err != nil {
		t.Fatal(err)
	}
	defer done2()
}
