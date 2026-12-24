package http

import (
	"encoding/json"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
)

const auditPath = "/api/v1/audit"

// auditedWork is what root did for the audit log to tell of, and the private
// values it must not.
type auditedWork struct {
	orgID, wsID, pageID string
	private             []string
}

// doAuditedWork grants and revokes a role and a token, then purges a page and
// its organization.
func doAuditedWork(t *testing.T, s *server, root *client) auditedWork {
	t.Helper()
	orgID, wsID, homeID := root.createOrg("Audit example")
	if rec := root.do("GET", "/api/v1/orgs/"+orgID, nil, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	userID := uuid.NewV7().String()
	account := map[string]string{"username": "admin", "password": "another long password", "userId": userID}
	resultOf(t, root.cmd(org.CmdCreateUser, account))
	grant := map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "admin"}
	resultOf(t, root.cmd(org.CmdGrantRole, grant))
	admin := s.client()
	delete(account, "userId")
	if rec := admin.cmdWith(org.CmdSignIn, account, nil); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	if rec := admin.do("GET", auditPath, nil, nil); rec.Code != 404 || strings.Contains(rec.Body.String(), "events") {
		t.Fatalf("workspace admin = %d %s", rec.Code, rec.Body)
	}
	delete(grant, "role")
	resultOf(t, root.cmd(org.CmdRevokeRole, grant))
	id := uuid.NewV7().String()
	token := resultOf(t, root.cmd(org.CmdCreateAccessToken, map[string]string{"tokenId": id, "name": "Build"}))
	resultOf(t, root.cmd(org.CmdRevokeAccessToken, map[string]string{"tokenId": id}))
	pageID := uuid.NewV7().String()
	resultOf(t, root.cmd(kb.CmdCreatePage, map[string]string{"orgId": orgID, "folderId": homeID, "pageId": pageID, "name": "Old page"}))
	item := map[string]any{"orgId": orgID, "itemKind": "page", "itemId": pageID}
	trash := resultOf(t, root.cmd(history.CmdTrashItem, item))
	item["workspaceId"], item["trashUnitId"] = wsID, trash["trashUnitId"]
	resultOf(t, root.cmd(history.CmdPurgeWorkspaceItem, item))
	resultOf(t, root.cmd(org.CmdTrashOrg, map[string]string{"orgId": orgID}))
	resultOf(t, root.cmd(org.CmdPurgeOrg, map[string]string{"orgId": orgID}))
	return auditedWork{orgID, wsID, pageID, []string{"credential", "details", "failed-attempt", rootPassword, account["password"], id, token["token"].(string)}}
}

// readAudit reads the whole log in pages of two, newest first. It returns the
// last event read of each kind, and how many there were.
func readAudit(t *testing.T, root *client, private []string) (map[string]org.AuditEvent, int) {
	t.Helper()
	seen := map[string]org.AuditEvent{}
	var cursor string
	var previous int64
	count := 0
	for {
		rec := root.do("GET", auditPath+"?limit=2&cursor="+cursor, nil, nil)
		var page org.AuditPage
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || len(page.Events) < 1 || len(page.Events) > 2 {
			t.Fatalf("page = %d %s", rec.Code, rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("audit response is cacheable")
		}
		for _, secret := range private {
			if strings.Contains(rec.Body.String(), secret) {
				t.Fatal("audit contains private details")
			}
		}
		for _, event := range page.Events {
			if event.ID < 1 || previous != 0 && event.ID >= previous || event.At.IsZero() || event.ActorKind == "" {
				t.Fatalf("unexpected event after %d: %+v", previous, event)
			}
			seen[event.Kind] = event
			previous = event.ID
			count++
		}
		cursor = page.NextCursor
		if cursor == "" {
			return seen, count
		}
	}
}

func TestAuditRouteRefuses(t *testing.T) {
	root := newServer(t, rootPassword).client()
	if rec := root.do("GET", auditPath, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous read = %d", rec.Code)
	}
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	for _, query := range []string{"?limit=0", "?cursor=0", "?cursor=x", "?cursor=-1"} {
		if rec := root.do("GET", auditPath+query, nil, nil); rec.Code != 400 || errOf(t, rec).Code != "validation" {
			t.Errorf("%s = %d %s", query, rec.Code, rec.Body)
		}
	}
}

func TestAuditRoute(t *testing.T) {
	s := newServer(t, rootPassword)
	root := s.client()
	if rec := root.signIn("failed-attempt"); rec.Code != 401 {
		t.Fatalf("failed sign-in = %d", rec.Code)
	}
	if rec := root.signIn(rootPassword); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	made := doAuditedWork(t, s, root)
	seen, count := readAudit(t, root, made.private)
	if want := s.count("SELECT count(*) FROM audit_log"); count != want {
		t.Fatalf("read %d of %d events", count, want)
	}
	for _, kind := range []string{org.AuditSignIn, org.AuditSignInFailed, org.AuditRoleGranted, org.AuditRoleRevoked,
		org.AuditTokenCreated, org.AuditTokenRevoked, org.AuditRootOrgAccess, org.AuditOrgPurged} {
		if _, ok := seen[kind]; !ok {
			t.Errorf("missing %s", kind)
		}
	}
	if e := seen[org.AuditRoleGranted]; e.Actor != "root" || e.Username != "admin" || e.TargetID != made.wsID || e.Role != "admin" {
		t.Errorf("grant context = %+v", e)
	}
	if e := seen[org.AuditRootOrgAccess]; e.Via != "session" || e.OrgID != made.orgID {
		t.Errorf("organization access = %+v", e)
	}
	if e := seen[history.AuditItemPurged]; e.Name != "Old page" || e.TargetID != made.pageID || e.TargetKind != "page" {
		t.Errorf("page purge context = %+v", e)
	}
	if e := seen[org.AuditOrgPurged]; e.Name != "Audit example" || e.TargetID != made.orgID {
		t.Errorf("purge context = %+v", e)
	}
	if rec := root.do("GET", auditPath+"?cursor=1", nil, nil); strings.TrimSpace(rec.Body.String()) != `{"events":[]}` {
		t.Errorf("empty = %s", rec.Body)
	}
}
