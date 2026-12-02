package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// ---- fake store -----------------------------------------------------------

type fakeStore struct {
	mu      sync.Mutex
	log     *[]string
	results map[FileRef]map[string]StoredResult
	begins  []FileRef
}

func newFakeStore(log *[]string) *fakeStore {
	return &fakeStore{log: log, results: map[FileRef]map[string]StoredResult{}}
}

func (s *fakeStore) Begin(_ context.Context, f FileRef) (Tx, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.begins = append(s.begins, f)
	return &fakeTx{s: s, file: f, pending: map[string]StoredResult{}}, nil
}

type fakeTx struct {
	s       *fakeStore
	file    FileRef
	pending map[string]StoredResult
	done    bool
}

func (t *fakeTx) File() FileRef { return t.file }
func (t *fakeTx) LookupResult(_ context.Context, id string) (StoredResult, bool, error) {
	*t.s.log = append(*t.s.log, "idempotency")
	r, ok := t.s.results[t.file][id]
	return r, ok, nil
}
func (t *fakeTx) SaveResult(_ context.Context, r StoredResult) error {
	t.pending[r.CommandID] = r
	return nil
}
func (t *fakeTx) Port(string) any { return nil }
func (t *fakeTx) Commit() error {
	*t.s.log = append(*t.s.log, "commit")
	if t.s.results[t.file] == nil {
		t.s.results[t.file] = map[string]StoredResult{}
	}
	for k, v := range t.pending {
		t.s.results[t.file][k] = v
	}
	t.done = true
	return nil
}
func (t *fakeTx) Rollback() error {
	if !t.done {
		*t.s.log = append(*t.s.log, "rollback")
		t.done = true
	}
	return nil
}

// ---- recording hooks ------------------------------------------------------

type rec struct{ log *[]string }

func (r rec) add(s string) { *r.log = append(*r.log, s) }

type recGuard struct{ rec }

func (g recGuard) Check(context.Context, Tx, *Call) error { g.add("guard"); return nil }

type recRevisions struct{ rec }

func (r recRevisions) Check(context.Context, Tx, *Call) error { r.add("revision"); return nil }
func (r recRevisions) Bump(_ context.Context, _ Tx, _ *Call, it ItemRef) error {
	r.add("bump:" + it.ID)
	return nil
}

type recVersions struct{ rec }

func (r recVersions) PreWrite(context.Context, Tx, *Call) error { r.add("prewrite"); return nil }
func (r recVersions) Record(_ context.Context, _ Tx, _ *Call, it ItemRef) error {
	r.add("version:" + it.ID)
	return nil
}

type recOutbox struct{ rec }

func (r recOutbox) Append(_ context.Context, _ Tx, _ *Call, it ItemRef) error {
	r.add("outbox:" + it.ID)
	return nil
}
func (r recOutbox) AppendInstance(context.Context, Tx, *Call) error {
	r.add("instance_outbox")
	return nil
}

type recActivity struct{ rec }

func (r recActivity) Record(context.Context, Tx, *Call, []ItemRef) error {
	r.add("activity")
	return nil
}

type recDerived struct{ rec }

func (r recDerived) Update(context.Context, Tx, *Call, []ItemRef) error {
	r.add("derived")
	return nil
}

type recAuditor struct{ rec }

func (r recAuditor) Record(_ context.Context, _ Tx, _ *Call, kind string) error {
	r.add("audit:" + kind)
	return nil
}

func recHooks(log *[]string) Hooks {
	r := rec{log}
	return Hooks{
		Guards:    []Guard{recGuard{r}},
		Revisions: recRevisions{r},
		Versions:  recVersions{r},
		Outbox:    recOutbox{r},
		Activity:  recActivity{r},
		Derived:   recDerived{r},
		Auditor:   recAuditor{r},
	}
}

// ---- test commands --------------------------------------------------------

var handlerLog *[]string

type testOrgCmd struct {
	Org   string `json:"org"`
	Value string `json:"value"`
	Fail  bool   `json:"fail,omitempty"`
}

func (c *testOrgCmd) File() FileRef { return OrgFile(c.Org) }
func (c *testOrgCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.Org, OrgID: c.Org}
}
func (c *testOrgCmd) Action() string { return "test.OrgCmd" }
func (c *testOrgCmd) Affects(Tx) ([]ItemRef, error) {
	return []ItemRef{{Kind: "page", ID: "a"}, {Kind: "page", ID: "b"}}, nil
}
func (c *testOrgCmd) MutatesItem() bool      { return true }
func (c *testOrgCmd) History() HistoryPolicy { return HistoryNone }
func (c *testOrgCmd) Inverse() *Inverse      { return nil }
func (c *testOrgCmd) Audit() string          { return "" }

type testInstanceCmd struct{}

func (c *testInstanceCmd) File() FileRef                 { return InstanceFile() }
func (c *testInstanceCmd) Target() access.Target         { return access.Target{Kind: "instance"} }
func (c *testInstanceCmd) Action() string                { return "test.InstanceCmd" }
func (c *testInstanceCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (c *testInstanceCmd) MutatesItem() bool             { return false }
func (c *testInstanceCmd) History() HistoryPolicy        { return HistoryNone }
func (c *testInstanceCmd) Inverse() *Inverse             { return nil }
func (c *testInstanceCmd) Audit() string                 { return "test_event" }

func init() {
	Register("test.OrgCmd", access.RoleEditor, func(_ context.Context, _ Tx, _ access.Actor, c *testOrgCmd) (any, error) {
		if handlerLog != nil {
			*handlerLog = append(*handlerLog, "handler")
		}
		if c.Fail {
			return nil, Errorf(CodeConflict, "boom")
		}
		return map[string]string{"echo": c.Value}, nil
	})
	Register("test.CrossOrg", access.RoleEditor, func(context.Context, Tx, access.Actor, *crossOrgCmd) (any, error) {
		return nil, nil
	})
	Register("test.EphemeralCmd", access.RolePublic, func(context.Context, Tx, access.Actor, *testEphemeralCmd) (any, error) {
		return "ok", nil
	})
	Register("test.PublicCmd", access.RolePublic, func(context.Context, Tx, access.Actor, *testPublicCmd) (any, error) {
		return "ok", nil
	})
	Register("test.InstanceCmd", access.RoleRoot, func(context.Context, Tx, access.Actor, *testInstanceCmd) (any, error) {
		if handlerLog != nil {
			*handlerLog = append(*handlerLog, "handler")
		}
		return "done", nil
	})
}

// ---- helpers --------------------------------------------------------------

var root = access.Actor{UserID: "root", Kind: access.KindUser, Root: true}

const orgID = "0198c9a0-0000-7000-8000-000000000001"

func setup(t *testing.T) (*Dispatcher, *fakeStore, *[]string) {
	t.Helper()
	log := &[]string{}
	handlerLog = log
	t.Cleanup(func() { handlerLog = nil })
	st := newFakeStore(log)
	return New(st, recHooks(log), nil), st, log
}

func env(name string, payload any, actor access.Actor) Envelope {
	b, _ := json.Marshal(payload)
	return Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: actor}
}

func code(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// ---- tests ----------------------------------------------------------------

func TestOrgStepOrder(t *testing.T) {
	d, st, log := setup(t)
	res, err := d.Dispatch(context.Background(), env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "x"}, root))
	if err != nil {
		t.Fatal(err)
	}
	if string(res) != `{"echo":"x"}` {
		t.Fatalf("result = %s", res)
	}
	want := []string{
		"idempotency", "guard", "revision", "prewrite", "handler",
		"bump:a", "version:a", "outbox:a",
		"bump:b", "version:b", "outbox:b",
		"activity", "derived", "commit",
	}
	if !reflect.DeepEqual(*log, want) {
		t.Fatalf("steps\n got %v\nwant %v", *log, want)
	}
	if len(st.begins) != 1 || st.begins[0] != OrgFile(orgID) {
		t.Fatalf("begins = %v, want exactly one on the org file", st.begins)
	}
}

func TestInstanceStepOrder(t *testing.T) {
	d, st, log := setup(t)
	if _, err := d.Dispatch(context.Background(), env("test.InstanceCmd", struct{}{}, root)); err != nil {
		t.Fatal(err)
	}
	want := []string{"idempotency", "guard", "handler", "audit:test_event", "instance_outbox", "commit"}
	if !reflect.DeepEqual(*log, want) {
		t.Fatalf("steps\n got %v\nwant %v", *log, want)
	}
	if len(st.begins) != 1 || st.begins[0] != InstanceFile() {
		t.Fatalf("begins = %v, want exactly one on instance", st.begins)
	}
}

func TestReplayReturnsStoredResult(t *testing.T) {
	d, _, log := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "x"}, root)
	first, err := d.Dispatch(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	*log = (*log)[:0]
	// Same payload, different whitespace and key order: same canonical hash.
	e.Payload = json.RawMessage(`{ "value":"x", "org":"` + orgID + `" }`)
	again, err := d.Dispatch(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(first) {
		t.Fatalf("replay = %s, want %s", again, first)
	}
	if want := []string{"idempotency", "rollback"}; !reflect.DeepEqual(*log, want) {
		t.Fatalf("replay steps = %v, want %v (handler must not run)", *log, want)
	}
}

func TestMismatchedReplayIsValidation(t *testing.T) {
	d, _, log := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "x"}, root)
	if _, err := d.Dispatch(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	*log = (*log)[:0]
	e.Payload, _ = json.Marshal(testOrgCmd{Org: orgID, Value: "y"})
	_, err := d.Dispatch(context.Background(), e)
	if code(err) != CodeValidation {
		t.Fatalf("err = %v, want validation", err)
	}
	for _, s := range *log {
		if s == "handler" {
			t.Fatal("handler ran on mismatched replay")
		}
	}
}

func TestUnregisteredIsValidation(t *testing.T) {
	d, st, _ := setup(t)
	_, err := d.Dispatch(context.Background(), env("nope.Missing", struct{}{}, root))
	if code(err) != CodeValidation {
		t.Fatalf("err = %v, want validation", err)
	}
	if len(st.begins) != 0 {
		t.Fatal("transaction opened for an unregistered command")
	}
}

func TestBadCommandIDAndPayloadAreValidation(t *testing.T) {
	d, _, _ := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID}, root)
	e.CommandID = uuid.NewV4().String()
	if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
		t.Fatalf("v4 command_id: err = %v, want validation", err)
	}
	e = env("test.OrgCmd", nil, root)
	e.Payload = json.RawMessage(`{"org":"x","unknown":1}`)
	if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
		t.Fatalf("unknown field: err = %v, want validation", err)
	}
}

func TestTrailingPayloadDataIsValidation(t *testing.T) {
	d, st, _ := setup(t)
	for _, p := range []string{`{"org":"` + orgID + `"} {"org":"x"}`, `{"org":"` + orgID + `"}x`} {
		e := env("test.OrgCmd", nil, root)
		e.Payload = json.RawMessage(p)
		if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
			t.Fatalf("payload %q: err = %v, want validation", p, err)
		}
	}
	if len(st.begins) != 0 {
		t.Fatal("transaction opened for a bad payload")
	}
}

func TestCommandIDVariantBitsRequired(t *testing.T) {
	d, _, _ := setup(t)
	id := uuid.NewV7()
	id[8] = id[8]&0x3f | 0xc0 // Microsoft variant, version nibble still 7
	e := env("test.OrgCmd", testOrgCmd{Org: orgID}, root)
	e.CommandID = id.String()
	if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
		t.Fatalf("non-RFC variant: err = %v, want validation", err)
	}
}

func TestCommandIDIsCanonicalized(t *testing.T) {
	d, st, log := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "x"}, root)
	canonical := e.CommandID
	if _, err := d.Dispatch(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.results[OrgFile(orgID)][canonical]; !ok {
		t.Fatal("result not stored under the canonical id")
	}
	for _, spelling := range []string{strings.ToUpper(canonical), "{" + canonical + "}", "urn:uuid:" + canonical} {
		*log = (*log)[:0]
		e.CommandID = spelling
		if _, err := d.Dispatch(context.Background(), e); err != nil {
			t.Fatalf("%s: %v", spelling, err)
		}
		for _, s := range *log {
			if s == "handler" {
				t.Fatalf("%s re-ran the handler", spelling)
			}
		}
	}
}

func TestReplayByAnotherActorIsValidation(t *testing.T) {
	d, _, log := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "x"}, root)
	if _, err := d.Dispatch(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	for _, other := range []access.Actor{
		{UserID: "root2", Kind: access.KindUser, Root: true},
		{UserID: "root", Kind: access.KindAgent, Root: true},
	} {
		*log = (*log)[:0]
		e.Actor = other
		if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
			t.Fatalf("replay by %+v: err = %v, want validation", other, err)
		}
		for _, s := range *log {
			if s == "handler" {
				t.Fatal("handler ran on another actor's replay")
			}
		}
	}
}

type crossOrgCmd struct {
	TargetOrg string `json:"targetOrg"`
	FileOrg   string `json:"fileOrg"`
}

func (c *crossOrgCmd) File() FileRef { return OrgFile(c.FileOrg) }
func (c *crossOrgCmd) Target() access.Target {
	return access.Target{Kind: "org", ID: c.TargetOrg, OrgID: c.TargetOrg}
}
func (c *crossOrgCmd) Action() string                { return "test.CrossOrg" }
func (c *crossOrgCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (c *crossOrgCmd) MutatesItem() bool             { return false }
func (c *crossOrgCmd) History() HistoryPolicy        { return HistoryNone }
func (c *crossOrgCmd) Inverse() *Inverse             { return nil }
func (c *crossOrgCmd) Audit() string                 { return "" }

func TestTargetOrgMustMatchFileOrg(t *testing.T) {
	d, st, _ := setup(t)
	other := "0198c9a0-0000-7000-8000-000000000002"
	e := env("test.CrossOrg", crossOrgCmd{TargetOrg: orgID, FileOrg: other}, root)
	if _, err := d.Dispatch(context.Background(), e); code(err) != CodeValidation {
		t.Fatalf("err = %v, want validation", err)
	}
	if len(st.begins) != 0 {
		t.Fatal("transaction opened for a cross-org command")
	}
}

type fixedAuthz struct{ can, read bool }

func (f fixedAuthz) Can(access.Actor, access.Action, access.Target) bool { return f.can }
func (f fixedAuthz) CanRead(access.Actor, access.Target) bool            { return f.read }

func TestReplayRequiresCurrentAuthorization(t *testing.T) {
	d, _, log := setup(t)
	d.authz = fixedAuthz{can: true, read: true}
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Value: "private"}, root)
	if _, err := d.Dispatch(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		authz fixedAuthz
		want  Code
	}{
		{fixedAuthz{can: false, read: true}, CodeForbidden},
		{fixedAuthz{can: false, read: false}, CodeNotFound},
	} {
		*log = (*log)[:0]
		d.authz = tc.authz
		result, err := d.Dispatch(context.Background(), e)
		if code(err) != tc.want || len(result) != 0 {
			t.Fatalf("result %s, err %v; want %s", result, err, tc.want)
		}
		if !reflect.DeepEqual(*log, []string{"idempotency", "rollback"}) {
			t.Fatalf("replay ran write steps: %v", *log)
		}
	}
}

func TestDenied(t *testing.T) {
	cases := []struct {
		name  string
		authz authorizer
		want  Code
	}{
		{"unreadable is not_found", accessAuthorizer{}, CodeNotFound},
		{"readable but lacking action is forbidden", fixedAuthz{can: false, read: true}, CodeForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, st, log := setup(t)
			d.authz = tc.authz
			nobody := access.Actor{UserID: "u1", Kind: access.KindUser}
			e := env("test.OrgCmd", testOrgCmd{Org: orgID}, nobody)
			if _, err := d.Dispatch(context.Background(), e); code(err) != tc.want {
				t.Fatalf("err = %v, want %s", err, tc.want)
			}
			for _, s := range *log {
				if s == "handler" || s == "commit" {
					t.Fatalf("%s ran for a denied command: %v", s, *log)
				}
			}
			if len(st.results[OrgFile(orgID)]) != 0 {
				t.Fatal("denied command stored a result")
			}
		})
	}
}

func TestRootOnlyCommandDeniedToNonRoot(t *testing.T) {
	d, _, _ := setup(t)
	d.authz = fixedAuthz{can: false, read: true}
	_, err := d.Dispatch(context.Background(), env("test.InstanceCmd", struct{}{}, access.Actor{UserID: "u"}))
	if code(err) != CodeForbidden {
		t.Fatalf("err = %v, want forbidden", err)
	}
}

func TestAnonymousNeedsPublicRole(t *testing.T) {
	d, st, log := setup(t)
	_, err := d.Dispatch(context.Background(), env("test.InstanceCmd", struct{}{}, access.Anonymous()))
	if code(err) != CodeUnauthenticated {
		t.Fatalf("err = %v, want unauthenticated", err)
	}
	for _, s := range *log {
		if s == "handler" || s == "commit" {
			t.Fatalf("%s ran for an anonymous actor", s)
		}
	}
	if len(st.results[InstanceFile()]) != 0 {
		t.Fatal("stored a result")
	}
	if _, err := d.Dispatch(context.Background(), env("test.PublicCmd", struct{}{}, access.Anonymous())); err != nil {
		t.Fatalf("public command: %v", err)
	}
	if r, ok := Lookup("test.PublicCmd"); !ok || r.MinRole != access.RolePublic {
		t.Fatalf("Lookup = %+v, %v", r, ok)
	}
	if _, ok := Lookup("nope.Missing"); ok {
		t.Fatal("Lookup found an unregistered command")
	}
}

type testPublicCmd struct{}

type testEphemeralCmd struct{ testPublicCmd }

func (c *testEphemeralCmd) Action() string  { return "test.EphemeralCmd" }
func (c *testEphemeralCmd) NoStoredResult() {}

func TestNoStoredResultIsNeitherLookedUpNorSaved(t *testing.T) {
	d, st, log := setup(t)
	e := env("test.EphemeralCmd", struct{}{}, access.Anonymous())
	for range 2 {
		if _, err := d.Dispatch(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	if len(st.results[InstanceFile()]) != 0 {
		t.Fatal("stored a result")
	}
	for _, s := range *log {
		if s == "idempotency" {
			t.Fatal("looked up a result")
		}
	}
}

func (c *testPublicCmd) File() FileRef                 { return InstanceFile() }
func (c *testPublicCmd) Target() access.Target         { return access.Target{Kind: "instance"} }
func (c *testPublicCmd) Action() string                { return "test.PublicCmd" }
func (c *testPublicCmd) Affects(Tx) ([]ItemRef, error) { return nil, nil }
func (c *testPublicCmd) MutatesItem() bool             { return false }
func (c *testPublicCmd) History() HistoryPolicy        { return HistoryNone }
func (c *testPublicCmd) Inverse() *Inverse             { return nil }
func (c *testPublicCmd) Audit() string                 { return "" }

func TestHandlerErrorRollsBack(t *testing.T) {
	d, st, log := setup(t)
	e := env("test.OrgCmd", testOrgCmd{Org: orgID, Fail: true}, root)
	if _, err := d.Dispatch(context.Background(), e); code(err) != CodeConflict {
		t.Fatalf("err = %v, want conflict", err)
	}
	if got := (*log)[len(*log)-1]; got != "rollback" {
		t.Fatalf("last step = %s, want rollback (%v)", got, *log)
	}
	if len(st.results[OrgFile(orgID)]) != 0 {
		t.Fatal("failed command stored a result")
	}
	// Retrying the same command_id runs the handler again: nothing was stored.
	*log = (*log)[:0]
	_, _ = d.Dispatch(context.Background(), e)
	found := false
	for _, s := range *log {
		found = found || s == "handler"
	}
	if !found {
		t.Fatal("retry after rollback did not run the handler")
	}
}

func TestNonErrorTypesBecomeUnavailable(t *testing.T) {
	if got := AsError(errors.New("disk")).Code; got != CodeUnavailable {
		t.Fatalf("code = %s", got)
	}
}

func TestRegisterRejectsMismatchedName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	Register("test.Wrong", access.RoleEditor, func(context.Context, Tx, access.Actor, *testOrgCmd) (any, error) { return nil, nil })
}

func TestCommandsListsRegistry(t *testing.T) {
	got := map[string]access.Role{}
	for _, c := range Commands() {
		got[c.Name] = c.MinRole
	}
	if got["test.OrgCmd"] != access.RoleEditor || got["test.InstanceCmd"] != access.RoleRoot {
		t.Fatalf("Commands() = %v", got)
	}
}
