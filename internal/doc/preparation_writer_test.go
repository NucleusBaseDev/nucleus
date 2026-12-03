package doc

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

type preparationStore struct{ mu sync.Mutex }
type preparationTx struct {
	store *preparationStore
	file  pipeline.FileRef
}

func (s *preparationStore) Begin(_ context.Context, f pipeline.FileRef) (pipeline.Tx, error) {
	s.mu.Lock()
	return &preparationTx{s, f}, nil
}
func (t *preparationTx) File() pipeline.FileRef { return t.file }
func (*preparationTx) LookupResult(context.Context, string) (pipeline.StoredResult, bool, error) {
	return pipeline.StoredResult{}, false, nil
}
func (*preparationTx) SaveResult(context.Context, pipeline.StoredResult) error { return nil }
func (*preparationTx) Port(string) any                                         { return nil }
func (t *preparationTx) Commit() error                                         { t.store.mu.Unlock(); return nil }
func (t *preparationTx) Rollback() error                                       { t.store.mu.Unlock(); return nil }

type documentPreparationCmd struct {
	Org      string `json:"org"`
	Markdown string `json:"markdown"`
	Plain    bool   `json:"plain"`
}

func (c *documentPreparationCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.Org) }
func (c *documentPreparationCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (*documentPreparationCmd) Action() string                                  { return "test.DocumentPreparation" }
func (*documentPreparationCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*documentPreparationCmd) MutatesItem() bool                               { return false }
func (*documentPreparationCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*documentPreparationCmd) Inverse() *pipeline.Inverse                      { return nil }
func (*documentPreparationCmd) Audit() string                                   { return "" }
func (c *documentPreparationCmd) NeedsPreparation() bool                        { return !c.Plain }
func (c *documentPreparationCmd) Prepare(ctx context.Context) (context.Context, func(), error) {
	return PrepareMarkdown(ctx, c.Markdown)
}

func init() {
	pipeline.Register("test.DocumentPreparation", access.RoleEditor, func(ctx context.Context, _ pipeline.Tx, _ access.Actor, c *documentPreparationCmd) (any, error) {
		if !c.Plain {
			if err := pipeline.RequirePreparation(ctx); err != nil {
				return nil, err
			}
			_, _, err := ConvertPreparedWithWarnings(ctx, nil, c.Markdown, nil)
			if err != nil {
				return nil, err
			}
		}
		return "ok", nil
	})
}

func TestMainMarkdownParseDoesNotHoldWriter(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	var resumeOnce sync.Once
	resumeParse := func() { resumeOnce.Do(func() { close(resume) }) }
	old := preparationParser
	preparationParser = func(md string) *parsedMarkdown { close(entered); <-resume; return old(md) }
	var workers sync.WaitGroup
	t.Cleanup(func() { resumeParse(); workers.Wait(); preparationParser = old })
	d := pipeline.New(&preparationStore{}, pipeline.Hooks{}, nil)
	run := func(c documentPreparationCmd) error {
		b, _ := json.Marshal(c)
		_, err := d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: c.Action(), Payload: b, Actor: access.RootActor("root")})
		return err
	}
	result := make(chan error, 1)
	workers.Add(1)
	go func() { defer workers.Done(); result <- run(documentPreparationCmd{Org: "org", Markdown: "# hello"}) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("main parse not reached")
	}
	other := make(chan error, 1)
	workers.Add(1)
	go func() { defer workers.Done(); other <- run(documentPreparationCmd{Org: "org", Plain: true}) }()
	select {
	case err := <-other:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("main parse held the writer")
	}
	resumeParse()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
