package http

import (
	"bufio"
	"context"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// liveEnv is a running server with an open organization and a second, private
// workspace. viewer reads the first workspace only, by grant.
type liveEnv struct {
	*server
	t                 *testing.T
	url, epoch        string
	live              sqlite.EventStore
	shutdown          chan struct{}
	root, viewer      *client
	orgID, wsID, home string
	hiddenWorkspace   string
	grant             map[string]string
}

func newLiveEnv(t *testing.T) *liveEnv {
	t.Helper()
	s := newServer(t, rootPassword)
	live := sqlite.NewEventStore(s.m)
	s.d = pipeline.New(s.m, pipeline.Hooks{Outbox: live}, nil)
	shutdown := make(chan struct{})
	epoch := uuid.NewV7().String()
	s.h = New(Config{DataEpoch: epoch, Org: org.NewReader(sqlite.NewOrgStore(s.m)), Dispatcher: s.d, Events: live, Shutdown: shutdown})
	root := s.client()
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	orgID, wsID, home := root.createOrg("Acme")
	hidden := resultOf(t, root.cmd(org.CmdCreateWorkspace, map[string]string{"orgId": orgID, "workspaceId": uuid.NewV7().String(), "name": "Private"}))
	viewer, userID := newUserClient(t, s, root, "observer", "a password for testing", "192.0.2.7")
	path := "/api/v1/o/" + orgID + "/events"
	if code := s.client().do("GET", path, nil, nil).Code; code != 401 {
		t.Fatalf("anonymous = %d", code)
	}
	if code := viewer.do("GET", path, nil, nil).Code; code != 404 {
		t.Fatalf("denied = %d", code)
	}
	grant := map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}
	resultOf(t, root.cmd(org.CmdGrantRole, grant))

	server := httptest.NewServer(s.h)
	t.Cleanup(server.Close)
	return &liveEnv{
		server: s, t: t, url: server.URL + path, epoch: epoch, live: live, shutdown: shutdown, root: root, viewer: viewer,
		orgID: orgID, wsID: wsID, home: home, hiddenWorkspace: hidden["id"].(string), grant: grant,
	}
}

// open opens the client's stream after the event id.
func (e *liveEnv) open(c *client, id string) (io.ReadCloser, *bufio.Reader) {
	t := e.t
	t.Helper()
	req, err := nethttp.NewRequestWithContext(t.Context(), "GET", e.url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	req.Header.Set("Last-Event-ID", id)
	res, err := (&nethttp.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		t.Fatalf("stream = %d %s", res.StatusCode, b)
	}
	return res.Body, bufio.NewReader(res.Body)
}

// readFrame reads one frame: its id and its data.
func readFrame(t *testing.T, stream *bufio.Reader) (string, string) {
	t.Helper()
	id, err := stream.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	data, err := stream.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if line, err := stream.ReadString('\n'); err != nil || line != "\n" {
		t.Fatalf("missing frame separator %v", err)
	}
	return strings.TrimSpace(strings.TrimPrefix(id, "id: ")), checkFrame(t, data)
}

// createPage makes a page from the browser tab origin.
func (e *liveEnv) createPage(origin string) string {
	t := e.t
	t.Helper()
	pageID := uuid.NewV7().String()
	resultOf(t, e.root.cmdWith(kb.CmdCreatePage, map[string]string{"orgId": e.orgID, "pageId": pageID, "folderId": e.home, "name": "private content " + pageID[30:]}, map[string]string{csrfHeader: e.root.csrf, "X-Tab-Id": origin}))
	return pageID
}

func TestLiveEvents(t *testing.T) {
	e := newLiveEnv(t)
	s, root, orgID, wsID := e.server, e.root, e.orgID, e.wsID
	body, stream := e.open(e.viewer, "")
	defer body.Close()
	id, _ := readFrame(t, stream)
	if !strings.HasPrefix(id, e.epoch+".") {
		t.Fatal(id)
	}
	stale, previous := e.open(e.viewer, uuid.NewV7().String()+strings.TrimPrefix(id, e.epoch))
	if _, line := readFrame(t, previous); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	_ = stale.Close()
	tabID := uuid.NewV7().String()
	hiddenID := uuid.NewV7().String()
	resultOf(t, root.cmd("issues.CreateProject", map[string]any{"orgId": orgID, "workspaceId": e.hiddenWorkspace, "projectId": hiddenID, "name": "Hidden", "keyPrefix": "HID"}))
	_, otherID := newUserClient(t, s, root, "elsewhere", "a password for testing", "192.0.2.8")
	resultOf(t, root.cmd(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": otherID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}))
	start := time.Now()
	visibleID := e.createPage(tabID)
	_, data := readFrame(t, stream)
	elapsed := time.Since(start)
	if elapsed > 2*time.Second || !strings.Contains(data, visibleID) || strings.Contains(data, hiddenID) || strings.Contains(data, "access_changed") || strings.Contains(data, "private content") || !strings.Contains(data, tabID) || !strings.Contains(data, "contentRevision") {
		t.Fatalf("delivery took %s, data %s", elapsed, data)
	}
	t.Logf("commit to event, including request: %s", elapsed)
	_ = body.Close()
	replay, stream := e.open(e.viewer, id)
	defer replay.Close()
	if _, again := readFrame(t, stream); again != data {
		t.Fatalf("replay %s, want %s", again, data)
	}
	invalidOriginID := e.createPage("opaque-data-is-not-a-tab-id")
	if _, line := readFrame(t, stream); !strings.Contains(line, invalidOriginID) || strings.Contains(line, "originTab") {
		t.Fatalf("invalid tab ID echoed in %s", line)
	}
}

// A stream follows its viewer's grants: a new one is announced, and losing one
// resyncs, or ends the stream when nothing in the organization is left.
func TestLiveEventsFollowAccess(t *testing.T) {
	e := newLiveEnv(t)
	root, orgID, userID, hiddenWorkspace := e.root, e.orgID, e.grant["userId"], e.hiddenWorkspace
	body, stream := e.open(e.viewer, "")
	defer body.Close()
	readFrame(t, stream)
	resultOf(t, root.cmd(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": hiddenWorkspace, "role": "read_only"}))
	if _, line := readFrame(t, stream); !strings.Contains(line, "access_changed") {
		t.Fatal(line)
	}
	resultOf(t, root.cmd(history.CmdTrashItem, map[string]string{"orgId": orgID, "itemKind": "workspace", "itemId": hiddenWorkspace}))
	if _, line := readFrame(t, stream); !strings.Contains(line, "resync") || strings.Contains(line, hiddenWorkspace) {
		t.Fatalf("lost workspace must resync without leaking its identifier: %s", line)
	}
	delete(e.grant, "role")
	resultOf(t, root.cmd(org.CmdRevokeRole, e.grant))
	if _, line := readFrame(t, stream); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	if _, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("revoked organization stream = %v", err)
	}
}

func TestLiveEventsEndWithTheSession(t *testing.T) {
	e := newLiveEnv(t)
	root := e.root
	revoked, stream := e.open(root, "not-retained")
	defer revoked.Close()
	if _, line := readFrame(t, stream); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	// The client is told to reload once; then it gets the changes themselves.
	e.createPage("")
	if _, line := readFrame(t, stream); strings.Contains(line, "resync") || !strings.Contains(line, `"page"`) {
		t.Fatalf("after the resync: %s", line)
	}
	if rec := root.cmd(org.CmdSignOut, map[string]string{}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if _, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("revoked session stream = %v", err)
	}
}

// Deactivating a user ends their open streams at once, and no new one opens.
func TestLiveEventsEndWithTheAccount(t *testing.T) {
	e := newLiveEnv(t)
	body, stream := e.open(e.viewer, "")
	defer body.Close()
	readFrame(t, stream)
	start := time.Now()
	resultOf(t, e.root.cmd(org.CmdSetUserActive, map[string]any{"userId": e.grant["userId"], "active": false}))
	if b, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("the stream went on: %q %v", b, err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("the stream ended after %s", took)
	}
	if code := e.viewer.do("GET", "/api/v1/o/"+e.orgID+"/events", nil, nil).Code; code != 401 {
		t.Fatalf("a new stream = %d", code)
	}
}

func TestRolledBackEventIsNotRead(t *testing.T) {
	e := newLiveEnv(t)
	live, orgID, visibleID := e.live, e.orgID, e.createPage("")
	before, err := live.ReadEvents(context.Background(), pipeline.OrgFile(orgID), -1)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.m.Begin(t.Context(), pipeline.OrgFile(orgID))
	if err != nil {
		t.Fatal(err)
	}
	if err := live.Append(t.Context(), tx, &pipeline.Call{Name: kb.CmdRenamePage}, pipeline.ItemRef{Kind: "page", ID: visibleID}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	after, err := live.ReadEvents(t.Context(), pipeline.OrgFile(orgID), before.Cursor)
	if err != nil || len(after.Events) != 0 {
		t.Fatalf("rolled back event: %+v %v", after, err)
	}
}

func TestLiveEventsEndAtShutdown(t *testing.T) {
	e := newLiveEnv(t)
	draining, stream := e.open(e.root, "")
	defer draining.Close()
	readFrame(t, stream)
	close(e.shutdown)
	if _, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("idle stream during shutdown = %v", err)
	}
}

func TestDataEpoch(t *testing.T) {
	epoch := uuid.NewV7().String()
	h := New(Config{DataEpoch: epoch, Restored: true})
	for _, tc := range []struct {
		method, path, epoch string
		status              int
	}{
		{"GET", "/healthz", "", 200},
		{"GET", "/api/v1/unknown", "", 404},
		{"POST", "/api/v1/unknown", epoch, 404},
		{"POST", "/api/v1/unknown", uuid.NewV7().String(), 409},
		{"POST", "/api/v1/unknown", "", 409},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set(epochHeader, tc.epoch)
		req.Header.Set("X-Tab-Id", uuid.NewV7().String())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Header().Get(epochHeader) != epoch || w.Code != tc.status {
			t.Fatalf("%+v: %d %v", tc, w.Code, w.Header())
		}
	}
}
