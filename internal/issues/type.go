package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetType ---------------------------------------------------------

// SetType moves an issue to another type of its project. It is a
// field command: last write wins (AD-12).
type SetType struct {
	orgCmd
	IssueID string `json:"issueId"`
	TypeID  string `json:"typeId,omitempty"`
	// Type names the type by name or id, instead of TypeID.
	Type string `json:"type,omitempty"`
}

func (c *SetType) Action() string        { return CmdSetType }
func (c *SetType) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func setType(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetType) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case c.TypeID != "" && c.Type != "":
		return nil, shared.Invalid("type", "give type or typeId, not both")
	case c.TypeID == "" && c.Type == "":
		return nil, shared.Invalid("type", "give type or typeId")
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	types, err := p.Types(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	var to string
	if c.Type != "" {
		to, err = namedType(types, c.Type)
	} else {
		to, err = pickType(types, c.TypeID)
	}
	if err != nil {
		return nil, err
	}
	if to == i.TypeID {
		return issueResult{i.ID}, nil
	}
	if err := p.SetType(ctx, i.ID, to); err != nil {
		return nil, err
	}
	c.RecordChange("type", typeValue(types, i.TypeID), typeValue(types, to))
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// typeValue is the type's name as a recorded value.
func typeValue(types []IssueType, id string) *pipeline.FieldValue {
	for _, t := range types {
		if t.ID == id {
			return pipeline.TextValue(t.Name)
		}
	}
	return nil
}

// namedType is namedStatus for types.
func namedType(types []IssueType, ref string) (string, error) {
	for _, t := range types {
		if t.ID == ref {
			return t.ID, nil
		}
	}
	for _, t := range types {
		if sameName(t.Name, ref) {
			return t.ID, nil
		}
	}
	return "", unknownType(types, "type", ref)
}

func pickType(types []IssueType, id string) (string, error) {
	for _, t := range types {
		if id == "" || t.ID == id {
			return t.ID, nil
		}
	}
	return "", unknownType(types, "typeId", id)
}

func unknownType(types []IssueType, field, ref string) error {
	valid := make([]map[string]any, len(types))
	for i, t := range types {
		valid[i] = map[string]any{"id": t.ID, "name": t.Name}
	}
	e := shared.Invalid("type", "%s %q is not a type of this project", field, ref)
	return e.WithDetails(map[string]any{"reason": "type", "valid": valid})
}
