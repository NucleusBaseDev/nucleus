package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetStatus -------------------------------------------------------

// SetStatus is a field command: last write wins, no stale check (AD-12). A
// change of status category records statusChangedAt and doneAt (AD-22).
type SetStatus struct {
	orgCmd
	IssueID  string `json:"issueId"`
	StatusID string `json:"statusId,omitempty"`
	// Status names the status by name or id, instead of StatusID.
	Status string `json:"status,omitempty"`

	unclaimed bool // the change also ended the issue's claim
}

func (c *SetStatus) Action() string        { return CmdSetStatus }
func (c *SetStatus) Target() access.Target { return c.target(KindIssue, c.IssueID) }

// ActivityFields names the claim too when the change ended it.
func (c *SetStatus) ActivityFields() []string {
	if c.unclaimed {
		return []string{"status", "claim"}
	}
	return []string{"status"}
}

func setStatus(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetStatus) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	if c.StatusID != "" && c.Status != "" {
		return nil, shared.Invalid("status", "give status or statusId, not both")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	statuses, err := p.Statuses(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	want := c.StatusID
	if c.Status != "" {
		s, err := namedStatus(statuses, c.Status)
		if err != nil {
			return nil, err
		}
		want = s.ID
	}
	var from, to *Status
	for k := range statuses {
		if statuses[k].ID == i.StatusID {
			from = &statuses[k]
		}
		if statuses[k].ID == want {
			to = &statuses[k]
		}
	}
	if to == nil {
		return nil, unknownStatus(statuses, "statusId", want)
	}
	if to.ID == i.StatusID {
		return issueResult{i.ID}, nil
	}
	changedAt, doneAt := i.StatusChangedAt, i.DoneAt
	if from == nil || from.Category != to.Category {
		t := now()
		changedAt = &t
		doneAt = nil
		if to.Category == CategoryDone {
			doneAt = &t
		}
	}
	if err := p.SetStatus(ctx, i.ID, to.ID, changedAt, doneAt); err != nil {
		return nil, err
	}
	c.RecordChange("status", statusValue(from), statusValue(to))
	// Work on a done issue is over, whoever moves it there.
	if to.Category == CategoryDone && i.Claim != nil {
		if err := claimPort(tx).ClearClaim(ctx, i.ID); err != nil {
			return nil, err
		}
		c.unclaimed = true
		c.RecordChange("claim", claimValue(i.Claim), nil)
	}
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

func statusValue(s *Status) *pipeline.FieldValue {
	if s == nil {
		return nil
	}
	return pipeline.TextValue(s.Name)
}

// namedStatus is the status with the id or name ref; `validation` listing
// the valid ones otherwise (FR-59).
func namedStatus(statuses []Status, ref string) (Status, error) {
	for _, s := range statuses {
		if s.ID == ref {
			return s, nil
		}
	}
	for _, s := range statuses {
		if sameName(s.Name, ref) {
			return s, nil
		}
	}
	return Status{}, unknownStatus(statuses, "status", ref)
}

// pickStatus returns the status with the id, or the first unstarted one when
// id is empty. An unknown status is `validation` listing the valid ones
// (FR-59).
func pickStatus(statuses []Status, id string) (Status, error) {
	for _, s := range statuses {
		if (id == "" && s.Category == CategoryUnstarted) || (id != "" && s.ID == id) {
			return s, nil
		}
	}
	if id == "" && len(statuses) > 0 {
		return statuses[0], nil
	}
	return Status{}, unknownStatus(statuses, "statusId", id)
}

func validStatuses(statuses []Status) []map[string]any {
	out := make([]map[string]any, len(statuses))
	for i, s := range statuses {
		out[i] = map[string]any{"id": s.ID, "name": s.Name, "category": s.Category}
	}
	return out
}

func unknownStatus(statuses []Status, field, ref string) error {
	e := shared.Invalid("status", "%s %q is not a status of this project", field, ref)
	return e.WithDetails(map[string]any{"reason": "status", "valid": validStatuses(statuses)})
}
