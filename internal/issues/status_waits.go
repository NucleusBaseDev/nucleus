package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// StatusWaitsPort stores whether a status waits for a person.
type StatusWaitsPort interface {
	SetStatusWaits(ctx context.Context, statusID string, waits bool) error
}

// SetStatusWaits turns the switch "Waits for a person" of a status on or off:
// Today shows the issues in such a status under "Needs you". A done status
// can't have it, since nothing in it waits for anyone.
type SetStatusWaits struct {
	projectCmd
	StatusID string `json:"statusId"`
	// WaitsForPerson has no default: a call that leaves it out would turn the
	// switch off unasked.
	WaitsForPerson *bool `json:"waitsForPerson"`
}

func (c *SetStatusWaits) Action() string { return CmdSetStatusWaits }

func setStatusWaits(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetStatusWaits) (any, error) {
	if c.WaitsForPerson == nil {
		return nil, shared.Invalid("waits_for_person", "waitsForPerson must be true or false")
	}
	p, _, err := startCatalog(ctx, tx, &c.projectCmd, CatalogStatus, c.StatusID)
	if err != nil {
		return nil, err
	}
	statuses, err := p.Statuses(ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	s, ok := statusWithID(statuses, c.StatusID)
	if !ok {
		return nil, shared.NotFound(CatalogStatus)
	}
	waits := *c.WaitsForPerson
	if waits && s.Category == CategoryDone {
		return nil, shared.Invalid("done", "%s is a done status: an issue in it waits for nobody", s.Name)
	}
	if waits == s.WaitsForPerson {
		return projectResult{c.ProjectID}, nil
	}
	if err := tx.Port(PortIssues).(StatusWaitsPort).SetStatusWaits(ctx, s.ID, waits); err != nil {
		return nil, err
	}
	return c.finish()
}

func statusWithID(statuses []Status, id string) (Status, bool) {
	for _, s := range statuses {
		if s.ID == id {
			return s, true
		}
	}
	return Status{}, false
}
