package issues

import (
	"context"
	"slices"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.ChangeLabels ----------------------------------------------------

// MaxLabelChange caps the labels one ChangeLabels adds or removes.
const MaxLabelChange = 100

// ChangeLabels adds and removes labels of the issue's project, by name or
// id, in one write: a board move that replaces one label with
// another is one command, and two clients adding labels at once never
// erase each other's. It is a field command: last write wins (AD-12). A
// label to add must be one of the project's; one to remove that is not on
// the issue changes nothing.
type ChangeLabels struct {
	orgCmd
	IssueID string   `json:"issueId"`
	Add     []string `json:"add,omitempty"`
	Remove  []string `json:"remove,omitempty"`
}

func (c *ChangeLabels) Action() string        { return CmdChangeLabels }
func (c *ChangeLabels) Target() access.Target { return c.target(KindIssue, c.IssueID) }

func changeLabels(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *ChangeLabels) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	switch {
	case len(c.Add) == 0 && len(c.Remove) == 0:
		return nil, shared.Invalid("labels", "give labels to add or remove")
	case len(c.Add) > MaxLabelChange || len(c.Remove) > MaxLabelChange:
		return nil, shared.Invalid("labels", "add or remove at most %d labels at once", MaxLabelChange)
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	labels, err := p.Labels(ctx, i.ProjectID)
	if err != nil {
		return nil, err
	}
	remove := labelsToRemove(labels, i.LabelIDs, c.Remove)
	add, err := labelsToAdd(labels, i.LabelIDs, remove, c.Add)
	if err != nil {
		return nil, err
	}
	if len(add) == 0 && len(remove) == 0 {
		return issueResult{i.ID}, nil
	}
	if err := p.SetLabels(ctx, i.ID, add, remove); err != nil {
		return nil, err
	}
	c.RecordListChange("labels", labelNames(labels, add), labelNames(labels, remove))
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

func labelNames(labels []Label, ids []string) []string {
	var names []string
	for _, id := range ids {
		if l, ok := namedLabel(labels, id); ok {
			names = append(names, l.Name)
		}
	}
	return names
}

// labelsToRemove is the ids among has that refs name, each once.
func labelsToRemove(labels []Label, has, refs []string) []string {
	var remove []string
	for _, ref := range refs {
		id := ref
		if l, ok := namedLabel(labels, ref); ok {
			id = l.ID
		}
		// A label not on the issue (deleted meanwhile, or never there) is
		// already gone.
		if slices.Contains(has, id) && !slices.Contains(remove, id) {
			remove = append(remove, id)
		}
	}
	return remove
}

// labelsToAdd is the ids of the project's labels that refs name and has
// lacks, each once. A label that is also being removed is refused.
func labelsToAdd(labels []Label, has, removing, refs []string) ([]string, error) {
	var add []string
	for _, ref := range refs {
		l, ok := namedLabel(labels, ref)
		if !ok {
			return nil, unknownLabel(labels, ref)
		}
		if slices.Contains(removing, l.ID) {
			return nil, shared.Invalid("labels", "label %q is both added and removed", l.Name)
		}
		if !slices.Contains(has, l.ID) && !slices.Contains(add, l.ID) {
			add = append(add, l.ID)
		}
	}
	return add, nil
}

// namedLabel is the project label with the id or name ref (sameName).
func namedLabel(labels []Label, ref string) (Label, bool) {
	for _, l := range labels {
		if l.ID == ref {
			return l, true
		}
	}
	for _, l := range labels {
		if sameName(l.Name, ref) {
			return l, true
		}
	}
	return Label{}, false
}

func unknownLabel(labels []Label, ref string) error {
	valid := make([]string, len(labels))
	for k, l := range labels {
		valid[k] = l.Name
	}
	return shared.Invalid("label", "label %q is not one of this project's", ref).
		WithDetails(map[string]any{"reason": "label", "valid": valid})
}
