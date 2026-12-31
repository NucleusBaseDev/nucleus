package issues_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

const (
	machineA = "Claude Code on MACHINE-A"
	machineB = "Claude Code on MACHINE-B"
)

var claimStart = time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC)

// claims is a project with an issue and a clock the test moves.
type claims struct {
	*env
	project issues.ProjectResult
	issue   issues.Issue
	clock   time.Time
}

func newClaims(t *testing.T) *claims {
	t.Helper()
	c := &claims{env: newEnv(t), clock: claimStart}
	c.d = pipeline.New(c.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{},
		Actors: org.NewReader(sqlite.NewOrgStore(c.m))}, nil)
	t.Cleanup(issues.SetClock(func() time.Time { return c.clock }))
	c.project = c.env.project("Build", "BLD")
	c.issue = c.env.issue(c.project.ID, "Paint")
	return c
}

// agentNamed is an agent of the one user and client, told apart by its
// identifier alone.
func agentNamed(name string) access.Actor {
	a := access.AgentActor(org.RootUserID, "root", "Claude Code")
	a.Root, a.Agent = true, name
	return a
}

func person() access.Actor {
	a := root
	a.Name = "root"
	return a
}

func (c *claims) as(a access.Actor, name string, payload map[string]any) (json.RawMessage, error) {
	payload["issueId"] = c.issue.ID
	return c.dispatchAs(id(), name, payload, a)
}

func (c *claims) mustAs(a access.Actor, name string, payload map[string]any) {
	c.t.Helper()
	if _, err := c.as(a, name, payload); err != nil {
		c.t.Fatalf("%s: %v", name, err)
	}
}

func (c *claims) claim(a access.Actor, place string) {
	c.t.Helper()
	c.mustAs(a, issues.CmdClaimIssue, map[string]any{"place": place})
}

func (c *claims) held() *issues.Claim {
	c.t.Helper()
	return c.byKey(c.issue.Key).Issue.Claim
}

func (c *claims) status(name string) string {
	c.t.Helper()
	for _, s := range c.project.Statuses {
		if s.Name == name {
			return s.ID
		}
	}
	c.t.Fatalf("no status %s", name)
	return ""
}

func (c *claims) events() []history.ItemEvent {
	c.t.Helper()
	evs, ok, err := history.NewReader(sqlite.NewHistoryStore(c.m)).ItemActivity(context.Background(), root, c.org, history.ItemIssue, c.issue.ID, nil, nil, false, 100)
	if err != nil || !ok {
		c.t.Fatalf("activity: %v %v", ok, err)
	}
	return evs
}

func TestClaimAndRelease(t *testing.T) {
	c := newClaims(t)
	c.claim(agentNamed(machineA), " my-branch ")
	got := c.held()
	want := issues.Claim{Holder: machineA, UserID: org.RootUserID, User: "root", Kind: string(access.KindAgent), Client: "Claude Code",
		Agent: machineA, Place: "my-branch", ClaimedAt: claimStart, LastWriteAt: claimStart}
	if got == nil || *got != want {
		t.Fatalf("claim = %+v, want %+v", got, want)
	}
	if l := c.list(c.project.ID); l.Issues[0].Claim == nil || *l.Issues[0].Claim != want {
		t.Fatalf("listed claim = %+v", l.Issues[0].Claim)
	}
	// Wherever it says it is, the holder may release.
	c.mustAs(agentNamed(machineA), issues.CmdReleaseIssue, map[string]any{})
	if got := c.held(); got != nil {
		t.Fatalf("claim after release = %+v", got)
	}
	revision := c.byKey(c.issue.Key).Issue.Revision
	c.mustAs(agentNamed(machineB), issues.CmdReleaseIssue, map[string]any{}) // Nothing to release.
	if got := c.byKey(c.issue.Key).Issue.Revision; got != revision {
		t.Errorf("a release of nothing moved the revision from %d to %d", revision, got)
	}
	var commands []string
	for _, e := range c.events() {
		commands = append(commands, e.Command+":"+strings.Join(e.ChangedFields, ","))
	}
	if got := strings.Join(commands, " "); got != "issues.CreateIssue:title,description issues.ClaimIssue:claim issues.ReleaseIssue:claim" {
		t.Errorf("activity = %s", got)
	}
}

func TestSecondClaimIsRefused(t *testing.T) {
	c := newClaims(t)
	c.claim(agentNamed(machineA), "my-branch")
	c.clock = c.clock.Add(time.Hour)
	other := access.AgentActor(id(), "someone", "Claude Code")
	other.Root, other.Agent = true, machineA
	for name, try := range map[string]struct {
		actor access.Actor
		place string
	}{
		"another computer":              {agentNamed(machineB), "my-branch"},
		"the same agent, elsewhere":     {agentNamed(machineA), "other-branch"},
		"no identifier":                 {agentNamed(""), "my-branch"},
		"another user's, named so too":  {other, "my-branch"},
		"a person who didn't ask to":    {person(), ""},
		"another computer, nowhere":     {agentNamed(machineB), ""},
		"another computer's lower case": {agentNamed(strings.ToLower(machineA)), "my-branch"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.as(try.actor, issues.CmdClaimIssue, map[string]any{"place": try.place})
			e := reason(t, err, pipeline.CodeConflict, "claimed")
			for _, part := range []string{"BLD-1", machineA, "my-branch", "2027-01-01T08:00:00Z"} {
				if !strings.Contains(e.Message, part) {
					t.Errorf("%q doesn't name %s", e.Message, part)
				}
			}
			if held, ok := e.Details["claim"].(issues.Claim); !ok || held.Agent != machineA || !held.ClaimedAt.Equal(claimStart) {
				t.Errorf("details = %+v", e.Details)
			}
		})
	}
	if got := c.held(); got.Agent != machineA || got.User != "root" || !got.LastWriteAt.Equal(claimStart) {
		t.Errorf("claim after the refusals = %+v", got)
	}
}

func TestSimultaneousClaimsHaveOneWinner(t *testing.T) {
	c := newClaims(t)
	agents := []string{machineA, machineB, "Codex on MACHINE-A", "Codex on MACHINE-B"}
	errs := make([]error, len(agents))
	var wg sync.WaitGroup
	for k, name := range agents {
		wg.Go(func() { _, errs[k] = c.as(agentNamed(name), issues.CmdClaimIssue, map[string]any{}) })
	}
	wg.Wait()
	winner := ""
	for k, err := range errs {
		if err != nil {
			_ = reason(t, err, pipeline.CodeConflict, "claimed")
			continue
		}
		if winner != "" {
			t.Fatalf("%s and %s both got the issue", winner, agents[k])
		}
		winner = agents[k]
	}
	if got := c.held(); got == nil || got.Agent != winner {
		t.Fatalf("claim = %+v, winner %q", got, winner)
	}
}

func TestClaimingAgainRenews(t *testing.T) {
	c := newClaims(t)
	a := agentNamed(machineA)
	c.claim(a, "")
	for k, step := range []struct {
		place, want string
		bumps       int64
	}{{"", "", 0}, {"my-branch", "my-branch", 1}, {"my-branch", "my-branch", 0}, {"", "my-branch", 0}} {
		c.clock = c.clock.Add(time.Hour)
		before := c.byKey(c.issue.Key).Issue
		c.claim(a, step.place)
		after := c.byKey(c.issue.Key).Issue
		if got := after.Claim; got.Place != step.want || !got.ClaimedAt.Equal(claimStart) || !got.LastWriteAt.Equal(c.clock) {
			t.Errorf("step %d: claim = %+v", k, got)
		}
		if after.Revision != before.Revision+step.bumps {
			t.Errorf("step %d: revision %d, was %d", k, after.Revision, before.Revision)
		}
	}
}

func TestQuietClaimAndTakeover(t *testing.T) {
	c := newClaims(t)
	take := map[string]any{"takeOver": true, "place": "b"}
	c.claim(agentNamed(machineA), "a")

	c.clock = claimStart.Add(issues.QuietAfter - time.Nanosecond)
	if c.held().Quiet {
		t.Fatal("quiet before 12 hours")
	}
	_, err := c.as(agentNamed(machineB), issues.CmdClaimIssue, take)
	_ = reason(t, err, pipeline.CodeConflict, "claimed")
	_, err = c.as(agentNamed(machineB), issues.CmdReleaseIssue, map[string]any{})
	_ = reason(t, err, pipeline.CodeConflict, "claimed")

	c.clock = claimStart.Add(12 * time.Hour)
	if !c.held().Quiet {
		t.Fatal("not quiet at exactly 12 hours")
	}
	// A quiet claim is still a claim: it is never taken without asking.
	_, err = c.as(agentNamed(machineB), issues.CmdClaimIssue, map[string]any{"place": "b"})
	if e := reason(t, err, pipeline.CodeConflict, "claimed"); !strings.Contains(e.Message, "takeOver") {
		t.Errorf("message = %q", e.Message)
	}
	_, err = c.as(agentNamed(machineB), issues.CmdReleaseIssue, map[string]any{})
	_ = reason(t, err, pipeline.CodeConflict, "claimed")
	c.mustAs(agentNamed(machineB), issues.CmdClaimIssue, take)
	if got := c.held(); got.Agent != machineB || got.Place != "b" || got.Quiet || !got.ClaimedAt.Equal(c.clock) {
		t.Fatalf("claim after the takeover = %+v", got)
	}
}

func TestPersonTakesAnyClaim(t *testing.T) {
	c := newClaims(t)
	c.claim(agentNamed(machineA), "a")
	c.mustAs(person(), issues.CmdClaimIssue, map[string]any{"takeOver": true})
	if got := c.held(); got.Kind != string(access.KindUser) || got.Holder != "root" || got.Agent != "" || got.Client != "" {
		t.Fatalf("claim = %+v", got)
	}
	// The person's own agent is someone else.
	_, err := c.as(agentNamed(machineA), issues.CmdReleaseIssue, map[string]any{})
	_ = reason(t, err, pipeline.CodeConflict, "claimed")
	c.mustAs(person(), issues.CmdReleaseIssue, map[string]any{})
	c.claim(agentNamed(machineA), "a")
	c.mustAs(person(), issues.CmdReleaseIssue, map[string]any{})
	if got := c.held(); got != nil {
		t.Fatalf("claim after a person cleared it = %+v", got)
	}
}

// Only the holder's own writes keep a claim active, and following them
// changes nothing else about the issue.
func TestHolderActivity(t *testing.T) {
	comment := func(c *claims, a access.Actor) {
		c.mustAs(a, issues.CmdAddComment, map[string]any{"commentId": id(), "markdown": "Working on it."})
	}
	for name, try := range map[string]struct {
		actor  access.Actor
		write  func(*claims, access.Actor)
		counts bool
	}{
		"a comment":     {agentNamed(machineA), comment, true},
		"no identifier": {agentNamed(""), comment, true},
		"another agent": {agentNamed(machineB), comment, false},
		"a person":      {person(), comment, false},
		"a field": {agentNamed(machineA), func(c *claims, a access.Actor) {
			c.mustAs(a, issues.CmdSetPriority, map[string]any{"priority": "high"})
		}, true},
		"a value it already had": {agentNamed(machineA), func(c *claims, a access.Actor) {
			c.mustAs(a, issues.CmdSetPriority, map[string]any{"priority": "none"})
		}, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClaims(t)
			c.claim(agentNamed(machineA), "a")
			c.clock = c.clock.Add(11 * time.Hour)
			before := c.byKey(c.issue.Key).Issue
			try.write(c, try.actor)
			after := c.byKey(c.issue.Key).Issue
			want := claimStart
			if try.counts {
				want = c.clock
			}
			if !after.Claim.LastWriteAt.Equal(want) || !after.Claim.ClaimedAt.Equal(claimStart) {
				t.Errorf("claim = %+v, want its last write at %s", after.Claim, want)
			}
			if after.Revision > before.Revision+1 {
				t.Errorf("revision %d, was %d", after.Revision, before.Revision)
			}
			if name == "a value it already had" && (after.Revision != before.Revision || !after.UpdatedAt.Equal(before.UpdatedAt)) {
				t.Errorf("the issue changed: %+v, was %+v", after, before)
			}
		})
	}
}

func TestDoneEndsTheClaim(t *testing.T) {
	c := newClaims(t)
	c.claim(agentNamed(machineA), "a")
	c.mustAs(agentNamed(machineA), issues.CmdSetStatus, map[string]any{"status": "Review"})
	if c.held() == nil {
		t.Fatal("an open status ended the claim")
	}
	c.mustAs(person(), issues.CmdSetStatus, map[string]any{"status": "Done"})
	if got := c.held(); got != nil {
		t.Fatalf("claim on a done issue = %+v", got)
	}
	evs := c.events()
	if got := strings.Join(evs[len(evs)-1].ChangedFields, ","); got != "status,claim" {
		t.Errorf("changed fields = %s", got)
	}
	_, err := c.as(agentNamed(machineA), issues.CmdClaimIssue, map[string]any{})
	_ = reason(t, err, pipeline.CodeConflict, "done")

	// Restoring the version of when it was done ends a new claim too.
	c.mustAs(agentNamed(machineA), issues.CmdSetStatus, map[string]any{"statusId": c.status("Done")})
	raw, err := c.dispatchAs(id(), history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": c.issue.ID}, person())
	if err != nil {
		t.Fatal(err)
	}
	var saved history.Saved
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	c.mustAs(person(), issues.CmdSetStatus, map[string]any{"status": "Todo"})
	c.claim(agentNamed(machineA), "a")
	if _, err := c.dispatchAs(id(), history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": c.issue.ID,
		"versionId": saved.Version.ID, "baseRevision": c.byKey(c.issue.Key).Issue.Revision}, person()); err != nil {
		t.Fatal(err)
	}
	if i := c.byKey(c.issue.Key).Issue; i.StatusID != c.status("Done") || i.Claim != nil {
		t.Fatalf("restored: status %s, claim %+v", i.StatusID, i.Claim)
	}
}

func TestClaimFilter(t *testing.T) {
	c := newClaims(t)
	c.env.issue(c.project.ID, "Sand")
	c.claim(agentNamed(machineA), "")
	for filter, want := range map[string]string{"": "BLD-2 BLD-1", "any": "BLD-1", " None ": "BLD-2"} {
		l, _, err := c.r.Issues(context.Background(), root, c.org, c.project.ID, issues.ListQuery{Claimed: filter}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, i := range l.Issues {
			keys = append(keys, i.Key)
		}
		if got := strings.Join(keys, " "); got != want {
			t.Errorf("claimed %q = %s, want %s", filter, got, want)
		}
	}
	_, _, err := c.r.Issues(context.Background(), root, c.org, c.project.ID, issues.ListQuery{Claimed: "yes"}, "", 0)
	_ = reason(t, err, pipeline.CodeValidation, "claimed")
}

func TestClaimRefusals(t *testing.T) {
	c := newClaims(t)
	for name, place := range map[string]string{"long": strings.Repeat("x", issues.MaxPlaceLen+1), "control": "a\nb", "invisible": "a\u202eb"} {
		t.Run(name, func(t *testing.T) {
			_, err := c.as(agentNamed(machineA), issues.CmdClaimIssue, map[string]any{"place": place})
			_ = reason(t, err, pipeline.CodeValidation, "place")
		})
	}
	reader := access.UserActor(id()).WithGrants([]access.Grant{{OrgID: c.org, Kind: "org", ID: c.org, Role: access.RoleReadOnly}}, nil)
	_, err := c.as(reader, issues.CmdClaimIssue, map[string]any{"takeOver": true})
	_ = code(t, err, pipeline.CodeForbidden)
	_, err = c.as(reader, issues.CmdReleaseIssue, map[string]any{})
	_ = code(t, err, pipeline.CodeForbidden)
}

// A claim made from an old "Claimed by" text names no user. The agent with its
// identifier still renews and releases it, and becomes its user.
func TestClaimFromAnOldText(t *testing.T) {
	for name, do := range map[string]func(*testing.T, *claims){
		"renew": func(t *testing.T, c *claims) {
			c.claim(agentNamed(machineA), "my-branch")
			if got := c.held(); got.UserID != org.RootUserID || got.Client != "Claude Code" || !got.ClaimedAt.Equal(claimStart) || !got.LastWriteAt.Equal(c.clock) {
				t.Errorf("claim = %+v", got)
			}
		},
		"write": func(t *testing.T, c *claims) {
			c.mustAs(agentNamed(machineA), issues.CmdSetPriority, map[string]any{"priority": "low"})
			if got := c.held(); got.Holder != machineA || got.UserID != "" || !got.LastWriteAt.Equal(c.clock) {
				t.Errorf("claim = %+v", got)
			}
		},
		"release": func(t *testing.T, c *claims) {
			c.mustAs(agentNamed(machineA), issues.CmdReleaseIssue, map[string]any{})
			if got := c.held(); got != nil {
				t.Errorf("claim = %+v", got)
			}
		},
		"others": func(t *testing.T, c *claims) {
			for _, a := range []access.Actor{agentNamed(machineB), agentNamed("")} {
				_, err := c.as(a, issues.CmdClaimIssue, map[string]any{})
				_ = reason(t, err, pipeline.CodeConflict, "claimed")
				_, err = c.as(a, issues.CmdReleaseIssue, map[string]any{})
				_ = reason(t, err, pipeline.CodeConflict, "claimed")
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newClaims(t)
			tx, err := c.m.Begin(context.Background(), pipeline.OrgFile(c.org))
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err := tx.Port(issues.PortIssues).(issues.ClaimPort).SetClaim(context.Background(), c.issue.ID, issues.Claim{
				Kind: string(access.KindAgent), Agent: machineA, Place: "my-branch", ClaimedAt: claimStart, LastWriteAt: claimStart}); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			c.clock = c.clock.Add(time.Hour)
			do(t, c)
		})
	}
}

// A claim goes to the trash with its issue, comes back with it, and is deleted
// with it.
func TestClaimFollowsItsIssueThroughTheTrash(t *testing.T) {
	c := newClaims(t)
	c.claim(agentNamed(machineA), "a")
	trash := func() string {
		raw, err := c.dispatchAs(id(), history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": c.issue.ID}, person())
		if err != nil {
			t.Fatal(err)
		}
		var res history.Trashed
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatal(err)
		}
		return res.TrashUnitID
	}
	unit := trash()
	_, err := c.as(agentNamed(machineB), issues.CmdClaimIssue, map[string]any{})
	_ = code(t, err, pipeline.CodeNotFound)
	if _, err := c.dispatchAs(id(), history.CmdRestoreWorkspaceItem, map[string]any{"itemKind": "issue", "itemId": c.issue.ID, "workspaceId": c.ws, "trashUnitId": unit}, person()); err != nil {
		t.Fatal(err)
	}
	if got := c.held(); got == nil || got.Agent != machineA {
		t.Fatalf("claim after the restore = %+v", got)
	}
	unit = trash()
	if _, err := c.dispatchAs(id(), history.CmdPurgeWorkspaceItem, map[string]any{"itemKind": "issue", "itemId": c.issue.ID, "workspaceId": c.ws, "trashUnitId": unit}, person()); err != nil {
		t.Fatal(err)
	}
}
