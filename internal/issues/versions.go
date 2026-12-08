package issues

import (
	"bytes"
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"golang.org/x/text/unicode/norm"
)

// Issue attributes kept in a version (AD-11).
const (
	AttrTitle    = "title"
	AttrStatusID = "statusId"
	AttrTypeID   = "typeId"
	AttrPriority = "priority"
)

func init() {
	pipeline.RegisterVersioned(KindIssue, versioned{})
}

// versioned is the issue's versioned state for the history module.
type versioned struct{}

func (versioned) Snapshot(ctx context.Context, tx pipeline.Tx, id string) (pipeline.Snapshot, bool, error) {
	if !isUUIDv7(id) {
		return pipeline.Snapshot{}, false, nil
	}
	p := port(tx)
	i, ok, err := p.Issue(ctx, id)
	if err != nil || !ok {
		return pipeline.Snapshot{}, false, err
	}
	desc, crev, ok, err := p.Description(ctx, id)
	if err != nil || !ok {
		return pipeline.Snapshot{}, false, err
	}
	return pipeline.Snapshot{
		Tree:            desc,
		Attributes:      map[string]any{AttrTitle: i.Title, AttrStatusID: i.StatusID, AttrTypeID: i.TypeID, AttrPriority: i.Priority},
		Revision:        i.Revision,
		ContentRevision: crev,
		CreatedBy:       i.CreatedBy,
	}, true, nil
}

func (versioned) RestoreCommands(orgID, id string, cur, target pipeline.Snapshot) []pipeline.SubCommand {
	var out []pipeline.SubCommand
	if len(target.Tree) > 0 && !bytes.Equal(cur.Tree, target.Tree) {
		out = append(out, pipeline.SubCommand{Name: CmdUpdateDescription, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "baseContentRevision": cur.ContentRevision, "content": target.Tree,
		}})
	}
	if t, ok := target.Attributes[AttrTitle].(string); ok && t != "" {
		// Old snapshots retain their original value; current writes must obey
		// the limit. A conflicting page rename is skipped by the restore pipeline.
		chars := []rune(norm.NFC.String(t))
		if len(chars) > MaxTitleLen {
			t = string(chars[:MaxTitleLen])
		}
		if t != cur.Attributes[AttrTitle] {
			out = append(out, pipeline.SubCommand{Field: AttrTitle, Name: CmdSetTitle, Payload: map[string]any{
				"orgId": orgID, "issueId": id, "title": t,
			}})
		}
	}
	if s, ok := target.Attributes[AttrStatusID].(string); ok && s != "" && s != cur.Attributes[AttrStatusID] {
		out = append(out, pipeline.SubCommand{Field: AttrStatusID, Name: CmdSetStatus, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "statusId": s,
		}})
	}
	// Versions saved before BEN-20/21 keep no type or priority: those stay as they are.
	if t, ok := target.Attributes[AttrTypeID].(string); ok && t != "" && t != cur.Attributes[AttrTypeID] {
		out = append(out, pipeline.SubCommand{Field: AttrTypeID, Name: CmdSetType, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "typeId": t,
		}})
	}
	if pr, ok := target.Attributes[AttrPriority].(string); ok && pr != "" && pr != cur.Attributes[AttrPriority] {
		out = append(out, pipeline.SubCommand{Field: AttrPriority, Name: CmdSetPriority, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "priority": pr,
		}})
	}
	return out
}
