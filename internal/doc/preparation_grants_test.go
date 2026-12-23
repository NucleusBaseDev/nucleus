package doc_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// A role revoked while a write prepares its documents outside the writer is
// gone for the final write (BEN-71, AD-4): an issue key or page heading the
// actor can no longer read stays unresolved, and a target they can no longer
// edit refuses the write.
func TestGrantRevokedDuringPreparation(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		for _, agent := range []bool{false, true} {
			name := kind + "/user"
			if agent {
				name = kind + "/agent"
			}
			t.Run(name+"/reference", func(t *testing.T) { testRevokedReference(t, kind, agent) })
			t.Run(name+"/target", func(t *testing.T) { testRevokedTarget(t, kind, agent) })
		}
	}
}

// The web editor saves JSON trees, validated before the transaction: the same
// rule holds for a role revoked after the request read it.
func TestGrantRevokedBeforeJSONWrite(t *testing.T) {
	for _, kind := range []string{"page", "issue"} {
		t.Run(kind, func(t *testing.T) {
			r := newRevocation(t, false)
			name, key, id := oldUpdate(r.realEnv, kind)
			before := append([]byte(nil), storedContent(t, r.realEnv, kind, id)...)
			if _, err := r.run(org.CmdRevokeRole, map[string]any{"orgId": r.org, "userId": r.user, "resourceKind": "workspace", "resourceId": r.ws}, ""); err != nil {
				t.Fatal(err)
			}
			_, err := r.runAs(name, map[string]any{"orgId": r.org, key: id, "baseContentRevision": 1, "content": contentTree("late")}, "", r.actor)
			var pe *pipeline.Error
			if !errors.As(err, &pe) || pe.Code != pipeline.CodeNotFound {
				t.Errorf("JSON write after the revoke: %v; want not_found", err)
			}
			if !bytes.Equal(storedContent(t, r.realEnv, kind, id), before) {
				t.Error("the refused write changed the content")
			}
		})
	}
}

type revocation struct {
	*realEnv
	user, otherWS, own, private, privateIssue string
	actor                                     access.Actor
}

func newRevocation(t *testing.T, agent bool) *revocation {
	t.Helper()
	r := &revocation{realEnv: newRealEnv(t), user: uuid.NewV7().String(), otherWS: uuid.NewV7().String(), own: uuid.NewV7().String(), private: uuid.NewV7().String(), privateIssue: uuid.NewV7().String()}
	must := func(name string, payload map[string]any) json.RawMessage {
		t.Helper()
		raw, err := r.run(name, payload, "")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return raw
	}
	ctx, err := org.PrepareNewPassword(r.ctx, "a revocation long password")
	if err != nil {
		t.Fatal(err)
	}
	base := r.ctx
	r.ctx = ctx
	must(org.CmdCreateUser, map[string]any{"userId": r.user, "username": "reader"})
	r.ctx = base
	must(org.CmdCreateWorkspace, map[string]any{"orgId": r.org, "workspaceId": r.otherWS, "name": "Private"})
	must(settings.CmdSet, map[string]any{"orgId": r.org, "level": "workspace", "scopeId": r.otherWS, "key": settings.KeyKBEnabled, "value": true})
	home := ""
	detail, ok, err := org.NewReader(sqlite.NewOrgStore(r.m)).Org(r.ctx, access.RootActor(org.RootUserID), r.org)
	if err != nil || !ok {
		t.Fatalf("org: %v %v", ok, err)
	}
	for _, ws := range detail.Workspaces {
		if ws.ID == r.otherWS {
			home = ws.HomeFolderID
		}
	}
	must(kb.CmdCreatePage, map[string]any{"orgId": r.org, "folderId": r.home, "pageId": r.own, "name": "Shared", "markdown": "## Intro\n"})
	must(kb.CmdCreatePage, map[string]any{"orgId": r.org, "folderId": home, "pageId": r.private, "name": "Secretplan", "markdown": "## Launch\n"})
	project := uuid.NewV7().String()
	must(issues.CmdCreateProject, map[string]any{"orgId": r.org, "workspaceId": r.otherWS, "projectId": project, "name": "Hidden", "keyPrefix": "PRV"})
	must(issues.CmdCreateIssue, map[string]any{"orgId": r.org, "projectId": project, "issueId": r.privateIssue, "title": "Secretissue"})
	must(org.CmdGrantRole, map[string]any{"orgId": r.org, "userId": r.user, "resourceKind": "workspace", "resourceId": r.ws, "role": "editor"})
	must(org.CmdGrantRole, map[string]any{"orgId": r.org, "userId": r.user, "resourceKind": "workspace", "resourceId": r.otherWS, "role": "read_only"})
	actorKind, client := access.KindUser, ""
	if agent {
		actorKind, client = access.KindAgent, "Test agent"
	}
	if r.actor, err = org.NewReader(sqlite.NewOrgStore(r.m)).ActorFor(r.ctx, r.user, actorKind, client); err != nil {
		t.Fatal(err)
	}
	return r
}

// update writes links to a heading of each page and to the private issue as
// the user, revoking their role on
// workspace ws once the old tree is being prepared outside the writer.
func (r *revocation) update(t *testing.T, kind, revoke string) (json.RawMessage, error) {
	t.Helper()
	name, key, id := oldUpdate(r.realEnv, kind)
	entered, resume, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once, enter sync.Once
	release := func() { once.Do(func() { close(resume) }) }
	restore := doc.SetOldPreparationHookForTest(func() {
		enter.Do(func() { close(entered) })
		<-resume
	})
	type response struct {
		raw json.RawMessage
		err error
	}
	done := make(chan response, 1)
	go func() {
		defer close(finished)
		raw, err := r.runAs(name, map[string]any{"orgId": r.org, key: id, "baseContentRevision": 1,
			"markdown": "[own](nucleus://page/" + r.own + "#Intro) [private](nucleus://page/" + r.private + "#Launch) [PRV-1]"}, "", r.actor)
		done <- response{raw, err}
	}()
	defer func() { release(); <-finished; restore() }()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("old preparation not reached")
	}
	if revoke != "" {
		if _, err := r.run(org.CmdRevokeRole, map[string]any{"orgId": r.org, "userId": r.user, "resourceKind": "workspace", "resourceId": revoke}, ""); err != nil {
			t.Fatal(err)
		}
	}
	release()
	select {
	case got := <-done:
		return got.raw, got.err
	case <-time.After(10 * time.Second):
		t.Fatal("write did not finish")
		return nil, nil
	}
}

func (r *revocation) targets(t *testing.T, kind string) []string {
	t.Helper()
	_, _, id := oldUpdate(r.realEnv, kind)
	tree, err := doc.ParseJSON(storedContent(t, r.realEnv, kind, id))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ref := range doc.References(tree) {
		out = append(out, ref.TargetID)
	}
	return out
}

func testRevokedReference(t *testing.T, kind string, agent bool) {
	// Unrevoked, every reference resolves.
	r := newRevocation(t, agent)
	if _, err := r.update(t, kind, ""); err != nil {
		t.Fatal(err)
	}
	if got := r.targets(t, kind); len(got) != 3 {
		t.Fatalf("references with both roles = %v, want 3", got)
	}

	r = newRevocation(t, agent)
	raw, err := r.update(t, kind, r.otherWS)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.targets(t, kind); len(got) != 1 || got[0] != r.own {
		t.Errorf("references = %v, want only the page still readable %s", got, r.own)
	}
	_, _, id := oldUpdate(r.realEnv, kind)
	stored := string(storedContent(t, r.realEnv, kind, id))
	for _, secret := range []string{"Secretplan", "Secretissue", r.privateIssue} {
		if strings.Contains(string(raw), secret) || strings.Contains(stored, secret) {
			t.Errorf("the write discloses %q: result %s, content %s", secret, raw, stored)
		}
	}
	if !strings.Contains(string(raw), "unresolved_link:nucleus://page/"+r.private) {
		t.Errorf("no unresolved_link warning: %s", raw)
	}
}

func testRevokedTarget(t *testing.T, kind string, agent bool) {
	r := newRevocation(t, agent)
	_, _, id := oldUpdate(r.realEnv, kind)
	before := append([]byte(nil), storedContent(t, r.realEnv, kind, id)...)
	raw, err := r.update(t, kind, r.ws)
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeNotFound {
		t.Errorf("write after the revoke = %s, %v; want not_found", raw, err)
	}
	if !bytes.Equal(storedContent(t, r.realEnv, kind, id), before) {
		t.Error("the refused write changed the content")
	}
}
