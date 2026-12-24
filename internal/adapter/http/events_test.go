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

func TestLiveEvents(t *testing.T) {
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
	defer server.Close()
	open := func(c *client, id string) (io.ReadCloser, *bufio.Reader) {
		t.Helper()
		req, err := nethttp.NewRequestWithContext(t.Context(), "GET", server.URL+path, nil)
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
	read := func(stream *bufio.Reader) (string, string) {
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
	body, stream := open(viewer, "")
	defer body.Close()
	id, _ := read(stream)
	if !strings.HasPrefix(id, epoch+".") {
		t.Fatal(id)
	}
	stale, previous := open(viewer, uuid.NewV7().String()+strings.TrimPrefix(id, epoch))
	if _, line := read(previous); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	_ = stale.Close()
	tabID := uuid.NewV7().String()
	create := func(folder, origin string) string {
		t.Helper()
		pageID := uuid.NewV7().String()
		resultOf(t, root.cmdWith(kb.CmdCreatePage, map[string]string{"orgId": orgID, "pageId": pageID, "folderId": folder, "name": "private content " + pageID[30:]}, map[string]string{csrfHeader: root.csrf, "X-Tab-Id": origin}))
		return pageID
	}
	hiddenID := uuid.NewV7().String()
	resultOf(t, root.cmd("issues.CreateProject", map[string]any{"orgId": orgID, "workspaceId": hidden["id"], "projectId": hiddenID, "name": "Hidden", "keyPrefix": "HID"}))
	_, otherID := newUserClient(t, s, root, "elsewhere", "a password for testing", "192.0.2.8")
	resultOf(t, root.cmd(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": otherID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}))
	start := time.Now()
	visibleID := create(home, tabID)
	_, data := read(stream)
	elapsed := time.Since(start)
	if elapsed > 2*time.Second || !strings.Contains(data, visibleID) || strings.Contains(data, hiddenID) || strings.Contains(data, "access_changed") || strings.Contains(data, "private content") || !strings.Contains(data, tabID) || !strings.Contains(data, "contentRevision") {
		t.Fatalf("delivery took %s, data %s", elapsed, data)
	}
	t.Logf("commit to event, including request: %s", elapsed)
	_ = body.Close()
	replay, stream := open(viewer, id)
	defer replay.Close()
	if _, again := read(stream); again != data {
		t.Fatalf("replay %s, want %s", again, data)
	}
	invalidOriginID := create(home, "opaque-data-is-not-a-tab-id")
	if _, line := read(stream); !strings.Contains(line, invalidOriginID) || strings.Contains(line, "originTab") {
		t.Fatalf("invalid tab ID echoed in %s", line)
	}
	hiddenWorkspace := hidden["id"].(string)
	resultOf(t, root.cmd(org.CmdGrantRole, map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": hiddenWorkspace, "role": "read_only"}))
	if _, line := read(stream); !strings.Contains(line, "access_changed") {
		t.Fatal(line)
	}
	resultOf(t, root.cmd(history.CmdTrashItem, map[string]string{"orgId": orgID, "itemKind": "workspace", "itemId": hiddenWorkspace}))
	if _, line := read(stream); !strings.Contains(line, "resync") || strings.Contains(line, hiddenWorkspace) {
		t.Fatalf("lost workspace must resync without leaking its identifier: %s", line)
	}
	delete(grant, "role")
	resultOf(t, root.cmd(org.CmdRevokeRole, grant))
	if _, line := read(stream); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	if _, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("revoked organization stream = %v", err)
	}

	revoked, stream := open(root, "not-retained")
	defer revoked.Close()
	if _, line := read(stream); !strings.Contains(line, "resync") {
		t.Fatal(line)
	}
	if rec := root.cmd(org.CmdSignOut, map[string]string{}); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if _, err := stream.ReadByte(); err != io.EOF {
		t.Fatalf("revoked session stream = %v", err)
	}
	before, err := live.ReadEvents(context.Background(), pipeline.OrgFile(orgID), -1)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.m.Begin(t.Context(), pipeline.OrgFile(orgID))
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
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	draining, stream := open(root, "")
	defer draining.Close()
	read(stream)
	close(shutdown)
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
