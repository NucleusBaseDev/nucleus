package doc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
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

func logRealDispatch(e *realEnv, out *bytes.Buffer) {
	e.d = pipeline.New(e.m, pipeline.Hooks{
		Guards: []pipeline.Guard{kb.NonAIGuard{}}, Auditor: sqlite.AuditHook{}, Versions: history.Versions{},
	}, slog.New(slog.NewJSONHandler(out, nil)))
}

func requireTwoPreparationSlots(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r1, err := doc.AcquirePreparation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := doc.AcquirePreparation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2()
}

func TestRealUpdatesReusePreparedOldTree(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			name, key, id := oldUpdate(e, kind)
			raw, err := json.Marshal(contentTree("uniquely identifiable previous content"))
			if err != nil {
				t.Fatal(err)
			}
			setStoredContent(t, e, kind, id, raw)
			var oldParses atomic.Int64
			restore := doc.SetParseJSONHookForTest(func(data []byte) {
				if bytes.Equal(data, raw) {
					oldParses.Add(1)
				}
			})
			defer restore()
			if _, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "updated content"}, ""); err != nil {
				t.Fatal(err)
			}
			if got := oldParses.Load(); got != 1 {
				t.Fatalf("old tree was canonicalized %d times; want one preparation and no final reparse", got)
			}
		})
	}
}

func TestCancelDuringOldPreparationReleasesDispatcherCapacity(t *testing.T) {
	e := newRealEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.ctx = ctx
	name, key, id := oldUpdate(e, "page")
	old := append([]byte(nil), storedContent(t, e, "page", id)...)
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	var oldParses atomic.Int64
	restoreParse := doc.SetParseJSONHookForTest(func(raw []byte) {
		if bytes.Equal(raw, old) {
			oldParses.Add(1)
		}
	})
	restorePrep := doc.SetOldPreparationHookForTest(func() { close(entered); <-resume })
	done := make(chan error, 1)
	go func() {
		defer close(finished)
		_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "cancelled"}, "")
		done <- err
	}()
	t.Cleanup(func() { cancel(); release(); <-finished; restorePrep(); restoreParse() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("old preparation not reached")
	}
	cancel()
	release()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled request succeeded")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("canceled request did not finish")
	}
	if oldParses.Load() != 0 {
		t.Fatal("old parse started after cancellation")
	}
	if !bytes.Equal(storedContent(t, e, "page", id), old) {
		t.Fatal("canceled request changed content")
	}
	check, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	r1, err := doc.AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := doc.AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	r2()
	e.ctx = context.Background()
	if _, err := e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.org, "parentId": e.home, "folderId": uuid.NewV7().String(), "name": "after cancel"}, ""); err != nil {
		t.Fatal(err)
	}
}

func TestCancelDuringNewMarkdownPreparationReturnsWithoutPanic(t *testing.T) {
	e := newRealEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	e.ctx = ctx
	old := append([]byte(nil), storedContent(t, e, "page", e.page)...)
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetPreparationHookForTest(func() { close(entered); <-resume })
	type result struct {
		err        error
		panicValue any
	}
	done := make(chan result, 1)
	go func() {
		var r result
		defer func() { r.panicValue = recover(); done <- r; close(finished) }()
		_, r.err = e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "cancel during new parse"}, "")
	}()
	t.Cleanup(func() { cancel(); release(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("new Markdown preparation not reached")
	}
	cancel()
	release()
	select {
	case r := <-done:
		if r.panicValue != nil || r.err == nil {
			t.Fatalf("canceled dispatch: panic=%v err=%v", r.panicValue, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("canceled dispatch did not finish")
	}
	if !bytes.Equal(storedContent(t, e, "page", e.page), old) {
		t.Fatal("canceled dispatch changed content")
	}
	requireTwoPreparationSlots(t)
}

func TestReplayFoundDuringSecondSnapshotProbeReleasesPermit(t *testing.T) {
	e := newRealEnv(t)
	name, key, id := oldUpdate(e, "page")
	payload := map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "replayed update"}
	commandID := uuid.NewV7().String()
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	var acquisitions, oldPrepares atomic.Int64
	restoreAcquire := doc.SetAcquirePreparationHookForTest(func() {
		if acquisitions.Add(1) == 1 {
			close(entered)
			<-resume
		}
	})
	restoreOld := doc.SetOldPreparationHookForTest(func() { oldPrepares.Add(1) })
	type response struct {
		result json.RawMessage
		err    error
	}
	done := make(chan response, 1)
	go func() {
		defer close(finished)
		result, err := e.run(name, payload, commandID)
		done <- response{result, err}
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restoreOld(); restoreAcquire() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("first request did not reach capacity")
	}
	committed, err := e.run(name, payload, commandID)
	if err != nil {
		t.Fatal(err)
	}
	if oldPrepares.Load() != 1 {
		t.Fatalf("competing request prepared %d times", oldPrepares.Load())
	}
	release()
	select {
	case got := <-done:
		if got.err != nil || !bytes.Equal(got.result, committed) {
			t.Fatalf("second probe replay: %s %v", got.result, got.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("replay did not finish")
	}
	if oldPrepares.Load() != 1 {
		t.Fatal("replay parsed the old tree again")
	}
	check, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r1, err := doc.AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := doc.AcquirePreparation(check)
	if err != nil {
		t.Fatal(err)
	}
	r2()
}

func setStoredContent(t *testing.T, e *realEnv, kind, id string, raw []byte) {
	t.Helper()
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(e.org))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if kind == "page" {
		err = tx.Port(kb.PortKB).(kb.Port).SetPageContent(context.Background(), id, raw)
	} else {
		err = tx.Port(issues.PortIssues).(issues.Port).SetDescription(context.Background(), id, raw)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func storedContent(t *testing.T, e *realEnv, kind, id string) []byte {
	t.Helper()
	tx, err := e.m.Begin(context.Background(), pipeline.OrgFile(e.org))
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var raw json.RawMessage
	if kind == "page" {
		raw, _, _, err = tx.Port(kb.PortKB).(kb.Port).PageContent(context.Background(), id)
	} else {
		raw, _, _, err = tx.Port(issues.PortIssues).(issues.Port).Description(context.Background(), id)
	}
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func oldUpdate(e *realEnv, kind string) (string, string, string) {
	if kind == "page" {
		return kb.CmdUpdatePageContent, "pageId", e.page
	}
	return issues.CmdUpdateDescription, "issueId", e.issue
}

func TestOldTreePreparationReleasesWriterAndRechecksStale(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		for _, stale := range []bool{false, true} {
			t.Run(kind+map[bool]string{false: "/writer", true: "/stale"}[stale], func(t *testing.T) {
				e := newRealEnv(t)
				name, key, id := oldUpdate(e, kind)
				entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
				var once sync.Once
				release := func() { once.Do(func() { close(resume) }) }
				restore := doc.SetOldPreparationHookForTest(func() { close(entered); <-resume })
				done := make(chan error, 1)
				go func() {
					defer close(finished)
					_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "slow"}, "")
					done <- err
				}()
				t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
				select {
				case <-entered:
				case <-time.After(10 * time.Second):
					t.Fatal("old canonicalization not reached")
				}
				other := make(chan error, 1)
				go func() {
					if stale {
						_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "content": contentTree("fast")}, "")
						other <- err
					} else {
						_, err := e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.org, "parentId": e.home, "folderId": uuid.NewV7().String(), "name": "other"}, "")
						other <- err
					}
				}()
				select {
				case err := <-other:
					if err != nil {
						t.Fatal(err)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("old canonicalization held writer")
				}
				release()
				select {
				case err := <-done:
					if stale && (err == nil || pipeline.AsError(err).Code != pipeline.CodeStaleRevision) {
						t.Fatalf("got %v, want stale", err)
					}
					if !stale && err != nil {
						t.Fatal(err)
					}
				case <-time.After(10 * time.Second):
					t.Fatal("update did not finish")
				}
				if stale && !strings.Contains(string(storedContent(t, e, kind, id)), "fast") {
					t.Fatal("stale update overwrote current content")
				}
			})
		}
	}
}

func TestOldTreeSnapshotMismatchUsesCurrentBytes(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			name, key, id := oldUpdate(e, kind)
			entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var once sync.Once
			release := func() { once.Do(func() { close(resume) }) }
			restore := doc.SetOldPreparationHookForTest(func() { close(entered); <-resume })
			done := make(chan error, 1)
			go func() {
				defer close(finished)
				_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "hello"}, "")
				done <- err
			}()
			t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("old canonicalization not reached")
			}
			blockID := uuid.NewV7().String()
			tree := map[string]any{"schemaVersion": 1, "content": []any{map[string]any{"type": "paragraph", "attrs": map[string]any{"id": blockID}, "content": []any{map[string]any{"type": "text", "text": "hello"}}}}}
			raw, _ := json.Marshal(tree)
			// Simulate changed stored bytes without a revision bump to exercise
			// the byte comparison independently of stale-revision protection.
			setStoredContent(t, e, kind, id, raw)
			release()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("update did not finish")
			}
			if got := string(storedContent(t, e, kind, id)); !strings.Contains(got, blockID) {
				t.Fatalf("current ID lost: %s", got)
			}
		})
	}
}

func TestOldTreeBecomingMalformedAfterSnapshotIsRejected(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			var logs bytes.Buffer
			logRealDispatch(e, &logs)
			name, key, id := oldUpdate(e, kind)
			entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var once sync.Once
			release := func() { once.Do(func() { close(resume) }) }
			restore := doc.SetOldPreparationHookForTest(func() { close(entered); <-resume })
			done := make(chan error, 1)
			go func() {
				defer close(finished)
				_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "must not write"}, "")
				done <- err
			}()
			t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("old preparation not reached")
			}
			malformed := []byte(`{"bad":true}`)
			setStoredContent(t, e, kind, id, malformed)
			release()
			select {
			case err := <-done:
				if err == nil || pipeline.AsError(err).Code != pipeline.CodeUnavailable {
					t.Fatalf("malformed current content accepted: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("update did not finish")
			}
			if !strings.Contains(logs.String(), "malformed tree") {
				t.Fatalf("missing current malformed-tree cause: %s", logs.String())
			}
			if !bytes.Equal(storedContent(t, e, kind, id), malformed) {
				t.Fatal("snapshot replaced current malformed bytes")
			}
			requireTwoPreparationSlots(t)
		})
	}
}

func TestMalformedOldContentBeatsCapacityAndNewMarkdown(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		for _, invalid := range []struct{ name, value string }{
			{"complex", strings.Repeat("(", 300)},
			{"oversized", strings.Repeat("x", doc.MaxMarkdownBytes+1)},
		} {
			t.Run(kind+"/"+invalid.name, func(t *testing.T) {
				e := newRealEnv(t)
				var logs bytes.Buffer
				logRealDispatch(e, &logs)
				name, key, id := oldUpdate(e, kind)
				malformed := []byte(`{"bad":true}`)
				if err := doc.CheckJSONStructure(malformed); err == nil || !strings.Contains(err.Error(), "malformed tree") {
					t.Fatalf("fixture must be a malformed stored tree: %v", err)
				}
				setStoredContent(t, e, kind, id, malformed)
				r1, err := doc.AcquirePreparation(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				defer r1()
				r2, err := doc.AcquirePreparation(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				defer r2()
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				e.ctx = ctx
				var attempts atomic.Int64
				restore := doc.SetAcquirePreparationHookForTest(func() { attempts.Add(1) })
				defer restore()
				_, err = e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": invalid.value}, "")
				if err == nil || pipeline.AsError(err).Code != pipeline.CodeUnavailable || ctx.Err() != nil {
					t.Fatalf("old error did not precede preparation: %v", err)
				}
				if !strings.Contains(logs.String(), "malformed tree") {
					t.Fatalf("dispatcher did not report the malformed stored-tree cause: %s", logs.String())
				}
				if attempts.Load() != 0 || !bytes.Equal(storedContent(t, e, kind, id), malformed) {
					t.Fatal("malformed stored tree reached capacity or changed")
				}
			})
		}
	}
}

// A large stored tree is validated only under a preparation permit, never
// under the writer: with both permits taken, the update waits for one.
func TestLargeOldTreeIsNotValidatedInTheWriter(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			name, key, id := oldUpdate(e, kind)
			malformed := []byte(`{"bad":"` + strings.Repeat("x", doc.LargeDocumentBytes) + `"}`)
			setStoredContent(t, e, kind, id, malformed)
			for range 2 {
				release, err := doc.AcquirePreparation(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				defer release()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			e.ctx = ctx
			_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "new"}, "")
			if err == nil || ctx.Err() == nil {
				t.Fatalf("large old tree did not wait for a permit: %v", err)
			}
		})
	}
}

func TestOversizedLegacyOldTreeUsesFallback(t *testing.T) {
	e := newRealEnv(t)
	raw, _ := json.Marshal(contentTree(strings.Repeat("x", doc.MaxPreparedOldBytes)))
	if len(raw) <= doc.MaxPreparedOldBytes {
		t.Fatal("fixture not oversized")
	}
	setStoredContent(t, e, "page", e.page, raw)
	var count atomic.Int64
	restore := doc.SetOldPreparationHookForTest(func() { count.Add(1) })
	defer restore()
	if _, err := e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "new"}, ""); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 0 {
		t.Fatal("oversized snapshot was prepared")
	}
}

func TestOldTreeGrowingBeyondLimitBetweenProbesUsesFallback(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			e := newRealEnv(t)
			name, key, id := oldUpdate(e, kind)
			tree := contentTree(strings.Repeat("x", doc.MaxPreparedOldBytes))
			raw, err := json.Marshal(tree)
			if err != nil || len(raw) <= doc.MaxPreparedOldBytes {
				t.Fatalf("oversized fixture: %d %v", len(raw), err)
			}
			entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var once sync.Once
			release := func() { once.Do(func() { close(resume) }) }
			var oldPreparations, fallbackParses atomic.Int64
			restoreAcquire := doc.SetAcquirePreparationHookForTest(func() { close(entered); <-resume })
			restoreOld := doc.SetOldPreparationHookForTest(func() { oldPreparations.Add(1) })
			restoreParse := doc.SetParseJSONHookForTest(func(data []byte) {
				if bytes.Equal(data, raw) {
					fallbackParses.Add(1)
				}
			})
			done := make(chan error, 1)
			go func() {
				defer close(finished)
				_, err := e.run(name, map[string]any{"orgId": e.org, key: id, "baseContentRevision": 1, "markdown": "after growth"}, "")
				done <- err
			}()
			t.Cleanup(func() {
				release()
				e.cancel()
				<-finished
				restoreParse()
				restoreOld()
				restoreAcquire()
			})
			select {
			case <-entered:
			case <-time.After(10 * time.Second):
				t.Fatal("slot acquisition not reached")
			}
			// Directly modify stored bytes without a revision bump to isolate the size race.
			setStoredContent(t, e, kind, id, raw)
			release()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(15 * time.Second):
				t.Fatal("fallback did not finish")
			}
			if oldPreparations.Load() != 0 || fallbackParses.Load() != 1 {
				t.Fatalf("oversized snapshot prepared=%d fallback parses=%d", oldPreparations.Load(), fallbackParses.Load())
			}
			if !strings.Contains(string(storedContent(t, e, kind, id)), "after growth") {
				t.Fatal("fallback update did not commit")
			}
			restoreAcquire()
			requireTwoPreparationSlots(t)
		})
	}
}

func TestOldPreparationGuardChangeRefusesWrite(t *testing.T) {
	e := newRealEnv(t)
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetOldPreparationHookForTest(func() { close(entered); <-resume })
	done := make(chan error, 1)
	actor := access.AgentActor(org.RootUserID, "root", "test")
	actor.Root = true
	go func() {
		defer close(finished)
		_, err := e.runAs(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "must not persist"}, "", actor)
		done <- err
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("old canonicalization not reached")
	}
	if _, err := e.run(kb.CmdSetNonAITag, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.page}, ""); err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err == nil || pipeline.AsError(err).Code != pipeline.CodeNonAI {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("update did not finish")
	}
	if strings.Contains(string(storedContent(t, e, "page", e.page)), "must not persist") {
		t.Fatal("guarded update persisted")
	}
}

func TestOldPreparationReplayDuringCanonicalization(t *testing.T) {
	e := newRealEnv(t)
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	var calls atomic.Int64
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetOldPreparationHookForTest(func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
	})
	payload := map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "same"}
	commandID := uuid.NewV7().String()
	type response struct {
		raw json.RawMessage
		err error
	}
	done := make(chan response, 1)
	go func() {
		defer close(finished)
		raw, err := e.run(kb.CmdUpdatePageContent, payload, commandID)
		done <- response{raw, err}
	}()
	t.Cleanup(func() { release(); e.cancel(); <-finished; restore() })
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("old canonicalization not reached")
	}
	other := make(chan response, 1)
	go func() { raw, err := e.run(kb.CmdUpdatePageContent, payload, commandID); other <- response{raw, err} }()
	var want response
	select {
	case want = <-other:
		if want.err != nil {
			t.Fatal(want.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("competing replay held writer")
	}
	release()
	select {
	case got := <-done:
		if got.err != nil || string(got.raw) != string(want.raw) {
			t.Fatalf("got %s %v, want %s", got.raw, got.err, want.raw)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("replay did not finish")
	}
}

func TestOldPreparationPanicReleasesCapacityAndWriter(t *testing.T) {
	e := newRealEnv(t)
	restore := doc.SetOldPreparationHookForTest(func() { panic("old parse panic") })
	func() {
		defer func() {
			if recover() == nil {
				t.Error("old preparation did not panic")
			}
		}()
		_, _ = e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "new"}, "")
	}()
	restore()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r1, err := doc.AcquirePreparation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := doc.AcquirePreparation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r2()
	if _, err := e.run(kb.CmdCreateFolder, map[string]any{"orgId": e.org, "parentId": e.home, "folderId": uuid.NewV7().String(), "name": "after panic"}, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(storedContent(t, e, "page", e.page)), "new") {
		t.Fatal("panicking update persisted")
	}
}

func TestOldPreparationCapacityWaitCancels(t *testing.T) {
	e := newRealEnv(t)
	r1, err := doc.AcquirePreparation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer r1()
	r2, err := doc.AcquirePreparation(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer r2()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	e.ctx = ctx
	var calls atomic.Int64
	restore := doc.SetOldPreparationHookForTest(func() { calls.Add(1) })
	defer restore()
	_, err = e.run(kb.CmdUpdatePageContent, map[string]any{"orgId": e.org, "pageId": e.page, "baseContentRevision": 1, "markdown": "new"}, "")
	if err == nil || ctx.Err() == nil || calls.Load() != 0 {
		t.Fatalf("wait result %v, context %v, parses %d", err, ctx.Err(), calls.Load())
	}
}
