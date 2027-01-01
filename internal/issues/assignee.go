package issues

import (
	"context"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// MemberLookup lists the live project's members by username (a read of
// instance.db).
type MemberLookup interface {
	ProjectMembers(ctx context.Context, projectID string) ([]Member, error)
}

// UsernamePort finds the usernames of user ids, whether or not the users are
// still members or active (a read of instance.db).
type UsernamePort interface {
	Usernames(ctx context.Context, ids []string) (map[string]string, error)
}

// DeactivatedStore finds the deactivated accounts that still have to be named.
type DeactivatedStore interface {
	// DeactivatedMembers lists, by username, the users who would be members of
	// the project (in the workspace) if their accounts were active.
	DeactivatedMembers(ctx context.Context, orgID, workspaceID, projectID string) ([]Member, error)
	// Deactivated is the deactivated users among ids.
	Deactivated(ctx context.Context, ids []string) (map[string]bool, error)
}

// userValues is each user as a recorded value, by username; nil for "".
func userValues(ctx context.Context, tx pipeline.Tx, ids ...string) ([]*pipeline.FieldValue, error) {
	names, err := tx.Port(PortIssues).(UsernamePort).Usernames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]*pipeline.FieldValue, len(ids))
	for k, id := range ids {
		if id == "" {
			continue
		}
		name := names[id]
		if name == "" {
			name = "Unknown"
		}
		out[k] = &pipeline.FieldValue{Text: name, ID: id}
	}
	return out, nil
}

// ---- issues.SetAssignee -----------------------------------------------------

// SetAssignee assigns an issue to one of its project's members, or clears
// the assignee when both fields are empty. It is a field command: last
// write wins (AD-12).
type SetAssignee struct {
	orgCmd
	IssueID    string `json:"issueId"`
	AssigneeID string `json:"assigneeId,omitempty"`
	// Assignee names the member by username or user id, instead of AssigneeID.
	Assignee string `json:"assignee,omitempty"`
}

func (c *SetAssignee) Action() string        { return CmdSetAssignee }
func (c *SetAssignee) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setAssignee(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetAssignee) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if c.AssigneeID != "" && c.Assignee != "" {
		return nil, shared.Invalid("assignee", "give assignee or assigneeId, not both")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	ref := c.AssigneeID + c.Assignee
	to := ""
	if ref != "" && ref != i.AssigneeID {
		members, err := p.ProjectMembers(ctx, i.ProjectID)
		if err != nil {
			return nil, err
		}
		m, ok := namedMember(members, ref, c.Assignee != "")
		if !ok {
			return nil, unknownMember(members, ref)
		}
		to = m.UserID
	} else if ref != "" {
		to = ref
	}
	if to == i.AssigneeID {
		return issueResult{i.ID}, nil
	}
	names, err := userValues(ctx, tx, i.AssigneeID, to)
	if err != nil {
		return nil, err
	}
	if err := p.SetAssignee(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.RecordChange("assignee", names[0], names[1])
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// namedMember is the member with the user id ref, or (byName) the username
// ref, case ignored.
func namedMember(members []Member, ref string, byName bool) (Member, bool) {
	for _, m := range members {
		if m.UserID == ref {
			return m, true
		}
	}
	if byName {
		for _, m := range members {
			if strings.EqualFold(m.Username, strings.TrimSpace(ref)) {
				return m, true
			}
		}
	}
	return Member{}, false
}

func unknownMember(members []Member, ref string) error {
	valid := make([]string, len(members))
	for k, m := range members {
		valid[k] = m.Username
	}
	return shared.Invalid("assignee", "%q is not a member of this project", ref).
		WithDetails(map[string]any{"reason": "assignee", "valid": valid})
}
