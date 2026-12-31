package issues

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// CmdOpenToday records that a user opened Today.
const CmdOpenToday = "issues.OpenToday"

func init() { pipeline.Register(CmdOpenToday, access.RoleNone, openToday) }

const (
	// TodayAway is how long a user must have been away from Today for
	// "Changed since you last looked" to start again.
	TodayAway = 30 * time.Minute
	// TodayFirstLook is how far back it goes for a user who never opened Today.
	TodayFirstLook = 24 * time.Hour
)

// TodayVisit is a user's last visit to Today of one workspace.
type TodayVisit struct {
	// OpenedAt is when they last opened it.
	OpenedAt time.Time
	// Since is the time that "Changed since you last looked" counts from: the
	// last opening before they were away.
	Since time.Time
}

// openTodayAt is the visit once the user opens Today at t; old is nil when
// they never did.
func openTodayAt(old *TodayVisit, t time.Time) TodayVisit {
	switch {
	case old == nil:
		return TodayVisit{OpenedAt: t, Since: t.Add(-TodayFirstLook)}
	case t.Sub(old.OpenedAt) > TodayAway:
		return TodayVisit{OpenedAt: t, Since: old.OpenedAt}
	}
	return TodayVisit{OpenedAt: t, Since: old.Since}
}

// VisitPort stores the visits.
type VisitPort interface {
	// LiveWorkspaces lists the ids of the organization's live workspaces.
	LiveWorkspaces(ctx context.Context) ([]string, error)
	// TodayVisits reads the user's visits by workspace id.
	TodayVisits(ctx context.Context, userID string) (map[string]TodayVisit, error)
	SetTodayVisit(ctx context.Context, workspaceID, userID string, v TodayVisit) error
}

// OpenToday records that the user opened Today of a workspace, or of every
// workspace they can see when none is named. It is apart from the read, so
// that a refresh never counts as a visit, and only for people: an agent that
// reads Today doesn't look for its user.
type OpenToday struct {
	orgCmd
	WorkspaceID string `json:"workspaceId,omitempty"`
}

func (c *OpenToday) Action() string { return CmdOpenToday }
func (c *OpenToday) Target() access.Target {
	if c.WorkspaceID == "" {
		return c.target("org", c.OrgID)
	}
	return c.target("workspace", c.WorkspaceID)
}
func (c *OpenToday) MutatesItem() bool               { return false }
func (c *OpenToday) History() pipeline.HistoryPolicy { return pipeline.HistoryNone }
func (c *OpenToday) UserOnly()                       {}

// TodayOpened is issues.OpenToday's result. Since is the earliest of the
// workspaces opened.
type TodayOpened struct {
	OpenedAt time.Time `json:"openedAt"`
	Since    time.Time `json:"since"`
}

// openToday asks for no role: someone with a role on one project of a
// workspace has a Today there too, and may see only that the workspace exists.
func openToday(ctx context.Context, tx pipeline.Tx, a access.Actor, c *OpenToday) (any, error) {
	if c.WorkspaceID != "" {
		if err := shared.CheckID("workspaceId", c.WorkspaceID); err != nil {
			return nil, err
		}
	}
	if !access.Visible(a, access.Target{Kind: "org", ID: c.OrgID, OrgID: c.OrgID}) {
		return nil, shared.NotFound("organization")
	}
	p := tx.Port(PortIssues).(VisitPort)
	live, err := p.LiveWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	visits, err := p.TodayVisits(ctx, a.UserID)
	if err != nil {
		return nil, err
	}
	t := now()
	out, found := TodayOpened{OpenedAt: t, Since: t.Add(-TodayFirstLook)}, false
	for _, id := range live {
		if c.WorkspaceID != "" && id != c.WorkspaceID || !access.Visible(a, access.Target{Kind: "workspace", ID: id, OrgID: c.OrgID}) {
			continue
		}
		var old *TodayVisit
		if v, ok := visits[id]; ok {
			old = &v
		}
		v := openTodayAt(old, t)
		if err := p.SetTodayVisit(ctx, id, a.UserID, v); err != nil {
			return nil, err
		}
		if !found || v.Since.Before(out.Since) {
			out.Since = v.Since
		}
		found = true
	}
	if !found && c.WorkspaceID != "" {
		return nil, shared.NotFound("workspace")
	}
	return out, nil
}
