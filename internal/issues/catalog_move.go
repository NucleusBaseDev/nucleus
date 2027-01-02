package issues

import (
	"context"
	"fmt"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Deleting a status or a type that issues use moves them all to another one
// first, in the same write. Each issue gets what setStatus or setType gives
// one: its times, the end of its claim, a revision, an event and a history
// entry. The issues are read and changed together, so a large project stays
// quick.

// CatalogUser is an issue that uses a status or type.
type CatalogUser struct {
	IssueID string
	Trashed bool
	Claim   *Claim
}

// CatalogMovePort moves the issues of a status or type, trashed ones included.
type CatalogMovePort interface {
	CatalogLists
	// CatalogUsers lists the project's issues that use the status or type.
	CatalogUsers(ctx context.Context, projectID, kind, id string) ([]CatalogUser, error)
	// MoveCatalog gives the project's issues that use from the status or type to.
	MoveCatalog(ctx context.Context, projectID, kind, from, to string) error
	// StampStatus stores statusChangedAt and doneAt on the project's issues in
	// the status.
	StampStatus(ctx context.Context, projectID, statusID string, statusChangedAt, doneAt *time.Time) error
	// ClearClaims ends the claims of the project's issues in the status.
	ClearClaims(ctx context.Context, projectID, statusID string) error
}

func catalogMovePort(tx pipeline.Tx) CatalogMovePort { return tx.Port(PortIssues).(CatalogMovePort) }

// movingCmd is the part of DeleteStatus and DeleteType that moves issues.
type movingCmd struct {
	projectCmd
	// MoveTo is the status or type of the project that takes the issues.
	MoveTo string `json:"moveTo,omitempty"`

	as    string                            // the command that moves one issue
	moved map[string][]pipeline.FieldChange // what each issue's history tells
}

func (c *movingCmd) moving() *movingCmd { return c }

// ItemChange implements pipeline.ItemChanger: a moved issue's history and
// event are those of a normal change of its status or type.
func (c *movingCmd) ItemChange(item pipeline.ItemRef) (string, []pipeline.FieldChange, bool) {
	changes, ok := c.moved[item.ID]
	return c.as, changes, ok && item.Kind == KindIssue
}

// mover is a delete that can move the issues in its way.
type mover interface {
	deleter
	moving() *movingCmd
}

// PreWriteItems names the issues that will move, so that each keeps a version
// from before an agent's write.
func (c *DeleteStatus) PreWriteItems(ctx context.Context, tx pipeline.Tx) ([]pipeline.ItemRef, error) {
	return toMove(ctx, tx, c)
}

func (c *DeleteType) PreWriteItems(ctx context.Context, tx pipeline.Tx) ([]pipeline.ItemRef, error) {
	return toMove(ctx, tx, c)
}

func toMove(ctx context.Context, tx pipeline.Tx, c mover) ([]pipeline.ItemRef, error) {
	if c.moving().MoveTo == "" {
		return nil, nil
	}
	users, err := catalogMovePort(tx).CatalogUsers(ctx, c.project().ProjectID, c.kind(), c.deleting())
	if err != nil {
		return nil, err
	}
	items := make([]pipeline.ItemRef, len(users))
	for i, u := range users {
		items[i] = pipeline.ItemRef{Kind: KindIssue, ID: u.IssueID}
	}
	return items, nil
}

// clearWay moves the issues that use what c deletes, an entry of list, to
// MoveTo. Without it, any such issue is a refusal.
func clearWay(ctx context.Context, tx pipeline.Tx, c mover, list []entry) error {
	m, kind, id := c.moving(), c.kind(), c.deleting()
	if err := m.checkMoveTo(list, kind, id); err != nil {
		return err
	}
	p := catalogMovePort(tx)
	users, err := p.CatalogUsers(ctx, m.ProjectID, kind, id)
	if err != nil || len(users) == 0 {
		return err
	}
	if m.MoveTo == "" {
		return inUse(users, kind)
	}
	record := m.moveTypes
	if kind == CatalogStatus {
		record = m.moveStatuses
	}
	tell, err := record(ctx, p, id)
	if err != nil {
		return err
	}
	m.moved = make(map[string][]pipeline.FieldChange, len(users))
	for _, u := range users {
		var f pipeline.FieldChanges
		tell(&f, u)
		m.moved[u.IssueID] = f.RecordedChanges()
		m.changed(KindIssue, u.IssueID)
	}
	return nil
}

func (c *movingCmd) checkMoveTo(list []entry, kind, id string) error {
	if c.MoveTo == "" {
		return nil
	}
	if _, ok := find(list, c.MoveTo); ok && c.MoveTo != id {
		return nil
	}
	valid := make([]map[string]any, 0, len(list))
	for _, e := range list {
		if e.id != id {
			valid = append(valid, map[string]any{"id": e.id, "name": e.name})
		}
	}
	return shared.Invalid("move_to", "moveTo %q is not another %s of this project", c.MoveTo, kind).
		WithDetails(map[string]any{"reason": "move_to", "valid": valid})
}

// inUse refuses a delete that says nothing about the issues in its way.
func inUse(users []CatalogUser, kind string) error {
	trashed := 0
	for _, u := range users {
		if u.Trashed {
			trashed++
		}
	}
	use := fmt.Sprintf("%d issues use", len(users))
	if len(users) == 1 {
		use = "1 issue uses"
	}
	return shared.Conflict("in_use", "%s this %s (%d in the trash): give moveTo, the id of another %s of the project, to move them there", use, kind, trashed, kind).
		WithDetails(map[string]any{"reason": "in_use", "issues": len(users), "trashed": trashed})
}

// teller records what a move changed on one issue.
type teller func(f *pipeline.FieldChanges, u CatalogUser)

func (c *movingCmd) moveStatuses(ctx context.Context, p CatalogMovePort, id string) (teller, error) {
	c.as = CmdSetStatus
	statuses, err := p.Statuses(ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	var move statusMove
	for k := range statuses {
		switch statuses[k].ID {
		case id:
			move.from = &statuses[k]
		case c.MoveTo:
			move.to = &statuses[k]
		}
	}
	// The issues are found by the old status, so that one changes last.
	if move.restamps() {
		changedAt, doneAt := move.stamps(now())
		if err := p.StampStatus(ctx, c.ProjectID, id, changedAt, doneAt); err != nil {
			return nil, err
		}
	}
	if move.endsClaims() {
		if err := p.ClearClaims(ctx, c.ProjectID, id); err != nil {
			return nil, err
		}
	}
	tell := func(f *pipeline.FieldChanges, u CatalogUser) { move.record(f, u.Claim) }
	return tell, p.MoveCatalog(ctx, c.ProjectID, CatalogStatus, id, c.MoveTo)
}

func (c *movingCmd) moveTypes(ctx context.Context, p CatalogMovePort, id string) (teller, error) {
	c.as = CmdSetType
	types, err := p.Types(ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	from, to := typeValue(types, id), typeValue(types, c.MoveTo)
	tell := func(f *pipeline.FieldChanges, _ CatalogUser) { f.RecordChange("type", from, to) }
	return tell, p.MoveCatalog(ctx, c.ProjectID, CatalogType, id, c.MoveTo)
}
