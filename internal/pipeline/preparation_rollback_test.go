package pipeline

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

type rollbackProbeStore struct {
	err    error
	rolled atomic.Int64
}
type rollbackProbeTx struct {
	s    *rollbackProbeStore
	file FileRef
}

func (s *rollbackProbeStore) Begin(_ context.Context, file FileRef) (Tx, error) {
	return &rollbackProbeTx{s, file}, nil
}
func (t *rollbackProbeTx) File() FileRef { return t.file }
func (*rollbackProbeTx) LookupResult(context.Context, string) (StoredResult, bool, error) {
	return StoredResult{}, false, nil
}
func (*rollbackProbeTx) SaveResult(context.Context, StoredResult) error { return nil }
func (*rollbackProbeTx) Port(string) any                                { return nil }
func (*rollbackProbeTx) Commit() error                                  { return nil }
func (t *rollbackProbeTx) Rollback() error                              { t.s.rolled.Add(1); return t.s.err }

var rollbackPreparations atomic.Int64

type rollbackProbeCmd struct {
	Org string `json:"org"`
}

func (c *rollbackProbeCmd) File() FileRef { return OrgFile(c.Org) }
func (c *rollbackProbeCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (*rollbackProbeCmd) Action() string                { return "test.RollbackPreparation" }
func (*rollbackProbeCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (*rollbackProbeCmd) MutatesItem() bool             { return false }
func (*rollbackProbeCmd) History() HistoryPolicy        { return HistoryNone }
func (*rollbackProbeCmd) Inverse() *Inverse             { return nil }
func (*rollbackProbeCmd) Audit() string                 { return "" }
func (*rollbackProbeCmd) NeedsPreparation() bool        { return true }
func (*rollbackProbeCmd) Prepare(ctx context.Context) (context.Context, func(), error) {
	rollbackPreparations.Add(1)
	return ctx, func() {}, nil
}
func init() {
	Register("test.RollbackPreparation", access.RoleEditor, func(ctx context.Context, _ Tx, _ access.Actor, _ *rollbackProbeCmd) (any, error) {
		if err := RequirePreparation(ctx); err != nil {
			return nil, err
		}
		return "ok", nil
	})
}
func rollbackEnv() Envelope {
	return Envelope{CommandID: uuid.NewV7().String(), Name: "test.RollbackPreparation", Payload: []byte(`{"org":"org"}`), Actor: access.RootActor("root")}
}
func TestPreparationRollbackFailurePreventsParsing(t *testing.T) {
	s := &rollbackProbeStore{err: errors.New("rollback failed")}
	d := New(s, Hooks{}, nil)
	before := rollbackPreparations.Load()
	_, err := d.Dispatch(context.Background(), rollbackEnv())
	if err == nil || AsError(err).Code != CodeUnavailable {
		t.Fatalf("rollback failure: %v", err)
	}
	if s.rolled.Load() != 1 || rollbackPreparations.Load() != before {
		t.Fatalf("rolled %d preparations %d", s.rolled.Load(), rollbackPreparations.Load()-before)
	}
}

type panicPreparationGuard struct{}

func (panicPreparationGuard) Check(context.Context, Tx, *Call) error { panic("guard panic") }

type refusingPreparationGuard struct{}

func (refusingPreparationGuard) Check(context.Context, Tx, *Call) error {
	return Errorf(CodeForbidden, "guard denied")
}

func TestPreparationRollbackFailureOverridesEarlierPipelineError(t *testing.T) {
	s := &rollbackProbeStore{err: errors.New("rollback failed")}
	d := New(s, Hooks{Guards: []Guard{refusingPreparationGuard{}}}, nil)
	before := rollbackPreparations.Load()
	_, err := d.Dispatch(context.Background(), rollbackEnv())
	if err == nil || AsError(err).Code != CodeUnavailable {
		t.Fatalf("rollback failure should override guard refusal: %v", err)
	}
	if s.rolled.Load() != 1 || rollbackPreparations.Load() != before {
		t.Fatalf("rolled %d preparations %d", s.rolled.Load(), rollbackPreparations.Load()-before)
	}
}
func TestPreparationPreflightRollsBackOnPanic(t *testing.T) {
	s := &rollbackProbeStore{}
	d := New(s, Hooks{Guards: []Guard{panicPreparationGuard{}}}, nil)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("guard did not panic")
			}
		}()
		_, _ = d.Dispatch(context.Background(), rollbackEnv())
	}()
	if s.rolled.Load() != 1 {
		t.Fatalf("rollbacks=%d", s.rolled.Load())
	}
}

type snapshotRollbackStore struct {
	begun, rolled, released, prepared atomic.Int64
	beginErrAt                        int64
}
type snapshotRollbackTx struct {
	s     *snapshotRollbackStore
	file  FileRef
	index int64
}

func (s *snapshotRollbackStore) Begin(_ context.Context, f FileRef) (Tx, error) {
	index := s.begun.Add(1)
	if index == s.beginErrAt {
		return nil, errors.New("second probe begin failed")
	}
	return &snapshotRollbackTx{s: s, file: f, index: index}, nil
}
func (t *snapshotRollbackTx) File() FileRef { return t.file }
func (*snapshotRollbackTx) LookupResult(context.Context, string) (StoredResult, bool, error) {
	return StoredResult{}, false, nil
}
func (*snapshotRollbackTx) SaveResult(context.Context, StoredResult) error { return nil }
func (*snapshotRollbackTx) Port(string) any                                { return nil }
func (*snapshotRollbackTx) Commit() error                                  { return nil }
func (t *snapshotRollbackTx) Rollback() error {
	t.s.rolled.Add(1)
	if t.index == 2 {
		return errors.New("second probe rollback failed")
	}
	return nil
}

var currentSnapshotTestStore *snapshotRollbackStore

type snapshotRollbackCmd struct {
	Org string `json:"org"`
}

func (c *snapshotRollbackCmd) File() FileRef { return OrgFile(c.Org) }
func (c *snapshotRollbackCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (*snapshotRollbackCmd) Action() string                { return "test.SnapshotRollback" }
func (*snapshotRollbackCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (*snapshotRollbackCmd) MutatesItem() bool             { return false }
func (*snapshotRollbackCmd) History() HistoryPolicy        { return HistoryNone }
func (*snapshotRollbackCmd) Inverse() *Inverse             { return nil }
func (*snapshotRollbackCmd) Audit() string                 { return "" }
func (*snapshotRollbackCmd) NeedsPreparation() bool        { return true }
func (*snapshotRollbackCmd) Prepare(ctx context.Context) (context.Context, func(), error) {
	panic("non-snapshot preparation called")
}
func (*snapshotRollbackCmd) AcquirePreparation(context.Context) (func(), error) {
	return func() { currentSnapshotTestStore.released.Add(1) }, nil
}
func (*snapshotRollbackCmd) PrepareWithSnapshot(ctx context.Context, _ []byte, _ bool) (context.Context, error) {
	currentSnapshotTestStore.prepared.Add(1)
	return ctx, nil
}
func init() {
	Register("test.SnapshotRollback", access.RoleEditor, func(ctx context.Context, _ Tx, _ access.Actor, _ *snapshotRollbackCmd) (any, error) {
		if PreparingStoredSnapshot(ctx) {
			return nil, RequirePreparationWithSnapshot(ctx, []byte("old"), 1024)
		}
		return "ok", nil
	})
}

func TestSnapshotProbeRollbackFailureReleasesPermitWithoutPreparing(t *testing.T) {
	s := &snapshotRollbackStore{}
	currentSnapshotTestStore = s
	t.Cleanup(func() { currentSnapshotTestStore = nil })
	d := New(s, Hooks{}, nil)
	env := Envelope{CommandID: uuid.NewV7().String(), Name: "test.SnapshotRollback", Payload: []byte(`{"org":"org"}`), Actor: access.RootActor("root")}
	_, err := d.Dispatch(context.Background(), env)
	if err == nil || AsError(err).Code != CodeUnavailable {
		t.Fatalf("rollback failure: %v", err)
	}
	if s.begun.Load() != 2 || s.rolled.Load() != 2 || s.released.Load() != 1 || s.prepared.Load() != 0 {
		t.Fatalf("begun %d rolled %d released %d prepared %d", s.begun.Load(), s.rolled.Load(), s.released.Load(), s.prepared.Load())
	}
}

func TestSnapshotProbeBeginFailureReleasesPermitWithoutPreparing(t *testing.T) {
	s := &snapshotRollbackStore{beginErrAt: 2}
	currentSnapshotTestStore = s
	t.Cleanup(func() { currentSnapshotTestStore = nil })
	d := New(s, Hooks{}, nil)
	env := Envelope{CommandID: uuid.NewV7().String(), Name: "test.SnapshotRollback", Payload: []byte(`{"org":"org"}`), Actor: access.RootActor("root")}
	_, err := d.Dispatch(context.Background(), env)
	if err == nil || AsError(err).Code != CodeUnavailable {
		t.Fatalf("begin failure: %v", err)
	}
	if s.begun.Load() != 2 || s.rolled.Load() != 1 || s.released.Load() != 1 || s.prepared.Load() != 0 {
		t.Fatalf("begun %d rolled %d released %d prepared %d", s.begun.Load(), s.rolled.Load(), s.released.Load(), s.prepared.Load())
	}
}

type oversizedProbeStore struct {
	begun, rolled, acquired, released, prepared atomic.Int64
}

type oversizedProbeTx struct {
	s    *oversizedProbeStore
	file FileRef
}

func (s *oversizedProbeStore) Begin(_ context.Context, f FileRef) (Tx, error) {
	s.begun.Add(1)
	return &oversizedProbeTx{s: s, file: f}, nil
}
func (t *oversizedProbeTx) File() FileRef { return t.file }
func (*oversizedProbeTx) LookupResult(context.Context, string) (StoredResult, bool, error) {
	return StoredResult{}, false, nil
}
func (*oversizedProbeTx) SaveResult(context.Context, StoredResult) error { return nil }
func (*oversizedProbeTx) Port(string) any                                { return nil }
func (*oversizedProbeTx) Commit() error                                  { return nil }
func (t *oversizedProbeTx) Rollback() error                              { t.s.rolled.Add(1); return nil }

var oversizedTestStore *oversizedProbeStore

type oversizedProbeCmd struct {
	Org string `json:"org"`
}

func (c *oversizedProbeCmd) File() FileRef { return OrgFile(c.Org) }
func (c *oversizedProbeCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (*oversizedProbeCmd) Action() string                { return "test.OversizedSnapshot" }
func (*oversizedProbeCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (*oversizedProbeCmd) MutatesItem() bool             { return false }
func (*oversizedProbeCmd) History() HistoryPolicy        { return HistoryNone }
func (*oversizedProbeCmd) Inverse() *Inverse             { return nil }
func (*oversizedProbeCmd) Audit() string                 { return "" }
func (*oversizedProbeCmd) NeedsPreparation() bool        { return true }
func (*oversizedProbeCmd) Prepare(ctx context.Context) (context.Context, func(), error) {
	oversizedTestStore.prepared.Add(1)
	return ctx, func() { oversizedTestStore.released.Add(1) }, nil
}
func (*oversizedProbeCmd) AcquirePreparation(context.Context) (func(), error) {
	oversizedTestStore.acquired.Add(1)
	return func() {}, nil
}
func (*oversizedProbeCmd) PrepareWithSnapshot(context.Context, []byte, bool) (context.Context, error) {
	panic("oversized snapshot should use the legacy path")
}
func init() {
	Register("test.OversizedSnapshot", access.RoleEditor, func(ctx context.Context, _ Tx, _ access.Actor, _ *oversizedProbeCmd) (any, error) {
		if PreparingStoredSnapshot(ctx) {
			return nil, RequirePreparationWithSnapshot(ctx, []byte("oversized"), 4)
		}
		return "ok", nil
	})
}

func TestOversizedSnapshotSkipsSecondStructuralProbe(t *testing.T) {
	s := &oversizedProbeStore{}
	oversizedTestStore = s
	t.Cleanup(func() { oversizedTestStore = nil })
	d := New(s, Hooks{}, nil)
	env := Envelope{CommandID: uuid.NewV7().String(), Name: "test.OversizedSnapshot", Payload: []byte(`{"org":"org"}`), Actor: access.RootActor("root")}
	if _, err := d.Dispatch(context.Background(), env); err != nil {
		t.Fatal(err)
	}
	if s.begun.Load() != 2 || s.rolled.Load() != 1 || s.acquired.Load() != 0 || s.prepared.Load() != 1 || s.released.Load() != 1 {
		t.Fatalf("begun=%d rolled=%d snapshot acquisitions=%d prepared=%d released=%d", s.begun.Load(), s.rolled.Load(), s.acquired.Load(), s.prepared.Load(), s.released.Load())
	}
}
