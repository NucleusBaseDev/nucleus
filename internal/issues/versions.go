package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"golang.org/x/text/unicode/norm"
)

// Issue attributes kept in a version (AD-11).
const (
	AttrTitle    = "title"
	AttrStatusID = "statusId"
	AttrTypeID   = "typeId"
	AttrPriority = "priority"
	// Kept since BEN-40..42: older versions have none of the three.
	AttrAssigneeID = "assigneeId"
	AttrLabelIDs   = "labelIds"
	AttrDueDate    = "dueDate"
	// Kept since BEN-43: older versions have none.
	AttrParentID = "parentId"
)

func init() {
	pipeline.RegisterVersioned(KindIssue, versioned{})
}

// versioned is the issue's versioned state for the history module.
type versioned struct{}

func (versioned) Snapshot(ctx context.Context, tx pipeline.Tx, id string) (pipeline.Snapshot, bool, error) {
	if !shared.IsUUIDv7(id) {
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
		Tree: desc,
		Attributes: map[string]any{AttrTitle: i.Title, AttrStatusID: i.StatusID, AttrTypeID: i.TypeID, AttrPriority: i.Priority,
			AttrAssigneeID: i.AssigneeID, AttrLabelIDs: i.LabelIDs, AttrDueDate: i.DueDate, AttrParentID: i.ParentID,
			AttrCustom: customValues(i.CustomByID)},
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
	if a, ok := target.Attributes[AttrAssigneeID].(string); ok && a != cur.Attributes[AttrAssigneeID] {
		out = append(out, pipeline.SubCommand{Field: AttrAssigneeID, Name: CmdSetAssignee, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "assigneeId": a,
		}})
	}
	if want, ok := stringList(target.Attributes[AttrLabelIDs]); ok {
		have, _ := stringList(cur.Attributes[AttrLabelIDs])
		add, remove := diffIDs(have, want)
		if len(add) > 0 || len(remove) > 0 {
			out = append(out, pipeline.SubCommand{Field: AttrLabelIDs, Name: CmdChangeLabels, Payload: map[string]any{
				"orgId": orgID, "issueId": id, "add": add, "remove": remove,
			}})
		}
	}
	if d, ok := target.Attributes[AttrDueDate].(string); ok && d != cur.Attributes[AttrDueDate] {
		out = append(out, pipeline.SubCommand{Field: AttrDueDate, Name: CmdSetDueDate, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "dueDate": d,
		}})
	}
	// A parent that is gone or would make a cycle now is refused, and the
	// restore pipeline skips that field.
	if pa, ok := target.Attributes[AttrParentID].(string); ok && pa != cur.Attributes[AttrParentID] {
		out = append(out, pipeline.SubCommand{Field: AttrParentID, Name: CmdSetParent, Payload: map[string]any{
			"orgId": orgID, "issueId": id, "parentId": pa,
		}})
	}
	// Kept since BEN-46: an older version has no custom map, and leaves the
	// values alone. An attribute deleted since is refused and skipped.
	if want, ok := customMap(target.Attributes[AttrCustom]); ok {
		have, _ := customMap(cur.Attributes[AttrCustom])
		attrs := make([]string, 0, len(want)+len(have))
		for a := range want {
			attrs = append(attrs, a)
		}
		for a := range have {
			if _, in := want[a]; !in {
				attrs = append(attrs, a)
			}
		}
		slices.Sort(attrs)
		for _, a := range attrs {
			w, h := want[a], have[a]
			if string(w) == string(h) {
				continue
			}
			var v any
			if w != nil {
				v = w
			}
			out = append(out, pipeline.SubCommand{Field: AttrCustom + ":" + a, Name: CmdSetAttribute, Payload: map[string]any{
				"orgId": orgID, "issueId": id, "attribute": a, "value": v,
			}})
		}
	}
	return out
}

// customValues is a snapshot's custom map: each value decoded, by attribute id.
func customValues(byID map[string]json.RawMessage) map[string]any {
	out := make(map[string]any, len(byID))
	for id, raw := range byID {
		var v any
		if json.Unmarshal(raw, &v) == nil {
			out[id] = v
		}
	}
	return out
}

// customMap reads a snapshot's custom map back as canonical JSON per
// attribute id; false when the key is absent (a version from before BEN-46).
func customMap(v any) (map[string]json.RawMessage, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]json.RawMessage, len(m))
	for id, x := range m {
		if b, err := json.Marshal(x); err == nil {
			out[id] = b
		}
	}
	return out, true
}

// stringList reads a list of strings kept in a snapshot: []string as taken,
// []any once stored and read back; false when the key is absent.
func stringList(v any) ([]string, bool) {
	switch l := v.(type) {
	case []string:
		return l, true
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out, true
	case nil:
		return nil, false
	}
	return nil, false
}

// diffIDs is what to add to have to make want, and what to remove.
func diffIDs(have, want []string) (add, remove []string) {
	in := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}
	add, remove = []string{}, []string{}
	for _, s := range want {
		if !in(have, s) {
			add = append(add, s)
		}
	}
	for _, s := range have {
		if !in(want, s) {
			remove = append(remove, s)
		}
	}
	return add, remove
}
