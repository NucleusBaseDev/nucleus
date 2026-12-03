package pipeline_test

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

type preparationWaitKey struct{}
type preparationWait struct{ entered, resume chan struct{} }

var preparationCalls atomic.Int64
var handlerCalls atomic.Int64
var preparationRevision atomic.Int64

type prepareTestCmd struct {
	OrgID string `json:"orgId"`
	Base  int64  `json:"base,omitempty"`
}

func (c *prepareTestCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *prepareTestCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.OrgID, OrgID: c.OrgID}
}
func (*prepareTestCmd) Action() string                                  { return "test.PreparationIntegration" }
func (*prepareTestCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*prepareTestCmd) MutatesItem() bool                               { return false }
func (*prepareTestCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*prepareTestCmd) Inverse() *pipeline.Inverse                      { return nil }
func (*prepareTestCmd) Audit() string                                   { return "" }
func (*prepareTestCmd) NeedsPreparation() bool                          { return true }
func (*prepareTestCmd) Prepare(ctx context.Context) (context.Context, func(), error) {
	preparationCalls.Add(1)
	if w, ok := ctx.Value(preparationWaitKey{}).(*preparationWait); ok {
		close(w.entered)
		select {
		case <-w.resume:
		case <-ctx.Done():
			return ctx, nil, ctx.Err()
		}
	}
	return ctx, func() {}, nil
}

func init() {
	pipeline.Register("test.PreparationIntegration", access.RoleEditor, func(ctx context.Context, _ pipeline.Tx, _ access.Actor, _ *prepareTestCmd) (any, error) {
		if err := pipeline.RequirePreparation(ctx); err != nil {
			return nil, err
		}
		handlerCalls.Add(1)
		preparationRevision.Add(1)
		return "ok", nil
	})
}

type preparationRevisionHook struct{}

func (preparationRevisionHook) Check(_ context.Context, _ pipeline.Tx, c *pipeline.Call) error {
	if cmd, ok := c.Command.(*prepareTestCmd); ok && cmd.Base != 0 && cmd.Base != preparationRevision.Load() {
		return pipeline.Errorf(pipeline.CodeStaleRevision, "stale")
	}
	return nil
}
func (preparationRevisionHook) Bump(context.Context, pipeline.Tx, *pipeline.Call, pipeline.ItemRef) error {
	return nil
}

func TestPreparationRechecksRevisionAfterCompetingWrite(t *testing.T) {
	ctx := context.Background()
	m, err := sqlite.Open(ctx, t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	orgID := uuid.NewV7().String()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	d := pipeline.New(m, pipeline.Hooks{Revisions: preparationRevisionHook{}}, nil)
	preparationRevision.Store(1)
	payload, _ := json.Marshal(prepareTestCmd{OrgID: orgID, Base: 1})
	env := pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: "test.PreparationIntegration", Payload: payload, Actor: access.RootActor("root")}
	wait := &preparationWait{entered: make(chan struct{}), resume: make(chan struct{})}
	var resumeOnce sync.Once
	resume := func() { resumeOnce.Do(func() { close(wait.resume) }) }
	defer resume()
	result := make(chan error, 1)
	go func() { _, err := d.Dispatch(context.WithValue(ctx, preparationWaitKey{}, wait), env); result <- err }()
	select {
	case <-wait.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("preparation did not start")
	}
	other := env
	other.CommandID = uuid.NewV7().String()
	if _, err := d.Dispatch(ctx, other); err != nil {
		t.Fatal(err)
	}
	resume()
	if err := <-result; err == nil || pipeline.AsError(err).Code != pipeline.CodeStaleRevision {
		t.Fatalf("stale request: %v", err)
	}
}

func TestPreparationDoesNotHoldWriterAndRechecksReplay(t *testing.T) {
	ctx := context.Background()
	m, err := sqlite.Open(ctx, t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	orgID := uuid.NewV7().String()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	actor := access.RootActor("root")
	payload, _ := json.Marshal(prepareTestCmd{OrgID: orgID})
	commandID := uuid.NewV7().String()
	env := pipeline.Envelope{CommandID: commandID, Name: "test.PreparationIntegration", Payload: payload, Actor: actor}
	prepStart, handleStart := preparationCalls.Load(), handlerCalls.Load()
	wait := &preparationWait{entered: make(chan struct{}), resume: make(chan struct{})}
	var resumeOnce sync.Once
	resume := func() { resumeOnce.Do(func() { close(wait.resume) }) }
	defer resume()
	result := make(chan error, 1)
	go func() { _, err := d.Dispatch(context.WithValue(ctx, preparationWaitKey{}, wait), env); result <- err }()
	select {
	case <-wait.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("preparation did not start")
	}
	// The same command commits while the first request is in preparation.
	second := make(chan error, 1)
	go func() { _, err := d.Dispatch(ctx, env); second <- err }()
	select {
	case err := <-second:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("preparation held the writer")
	}
	resume()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if got := handlerCalls.Load() - handleStart; got != 1 {
		t.Fatalf("handler ran %d times", got)
	}
	if got := preparationCalls.Load() - prepStart; got != 2 {
		t.Fatalf("preparation count %d", got)
	}
	if _, err := d.Dispatch(ctx, env); err != nil {
		t.Fatal(err)
	}
	if got := preparationCalls.Load() - prepStart; got != 2 {
		t.Fatal("replay repeated preparation")
	}
	unauthorized := env
	unauthorized.CommandID = uuid.NewV7().String()
	unauthorized.Actor = access.Actor{}
	if _, err := d.Dispatch(ctx, unauthorized); pipeline.AsError(err).Code != pipeline.CodeUnauthenticated {
		t.Fatalf("unauthorized: %v", err)
	}
	if got := preparationCalls.Load() - prepStart; got != 2 {
		t.Fatal("unauthorized request prepared")
	}
}
