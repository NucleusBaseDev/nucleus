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
