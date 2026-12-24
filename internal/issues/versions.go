package issues

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Issue attributes kept in a version (AD-11).
const (
	AttrTitle    = "title"
	AttrStatusID = "statusId"
	AttrTypeID   = "typeId"
	AttrPriority = "priority"
	// Versions saved before these three were kept have none of them.
	AttrAssigneeID = "assigneeId"
	AttrLabelIDs   = "labelIds"
	AttrDueDate    = "dueDate"
	// Versions saved before sub-issues have no parent either.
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
	r := &restore{orgID: orgID, id: id, cur: cur.Attributes, target: target.Attributes}
	if len(target.Tree) > 0 && !bytes.Equal(cur.Tree, target.Tree) {
		r.add("", CmdUpdateDescription, map[string]any{"baseContentRevision": cur.ContentRevision, "content": target.Tree})
	}
	r.title()
	// A version saved before a field was kept has no value of it, and leaves
	// the issue's as it is.
	r.field(AttrStatusID, CmdSetStatus, false)
	r.field(AttrTypeID, CmdSetType, false)
	r.field(AttrPriority, CmdSetPriority, false)
	r.field(AttrAssigneeID, CmdSetAssignee, true)
	r.labels()
	r.field(AttrDueDate, CmdSetDueDate, true)
	// A parent that is gone or would make a cycle now is refused, and the
	// restore pipeline skips that field.
	r.field(AttrParentID, CmdSetParent, true)
	r.custom()
	return r.out
}

// restore collects the commands that take an issue's attributes from cur to
// target.
type restore struct {
	orgID, id   string
	cur, target map[string]any
	out         []pipeline.SubCommand
}

func (r *restore) add(field, command string, payload map[string]any) {
	payload["orgId"], payload["issueId"] = r.orgID, r.id
	r.out = append(r.out, pipeline.SubCommand{Field: field, Name: command, Payload: payload})
}

// field restores a text attribute with the command that takes it under the
// same name. An empty value is restored only when it can be cleared.
func (r *restore) field(attr, command string, clearable bool) {
	v, ok := r.target[attr].(string)
	if ok && (v != "" || clearable) && v != r.cur[attr] {
		r.add(attr, command, map[string]any{attr: v})
	}
}

func (r *restore) title() {
	t, ok := r.target[AttrTitle].(string)
	if !ok || t == "" {
		return
	}
	// Old snapshots retain their original value; current writes must obey
	// the limit. A conflicting page rename is skipped by the restore pipeline.
	chars := []rune(norm.NFC.String(t))
	if len(chars) > MaxTitleLen {
		t = string(chars[:MaxTitleLen])
	}
	if t != r.cur[AttrTitle] {
		r.add(AttrTitle, CmdSetTitle, map[string]any{"title": t})
	}
}

func (r *restore) labels() {
	want, ok := stringList(r.target[AttrLabelIDs])
	if !ok {
		return
	}
	have, _ := stringList(r.cur[AttrLabelIDs])
	add, remove := diffIDs(have, want)
	if len(add) > 0 || len(remove) > 0 {
		r.add(AttrLabelIDs, CmdChangeLabels, map[string]any{"add": add, "remove": remove})
	}
}

// custom restores the custom attributes by id, in id order. One deleted since
// is refused, and the restore pipeline skips it.
func (r *restore) custom() {
	want, ok := customMap(r.target[AttrCustom])
	if !ok {
		return
	}
	have, _ := customMap(r.cur[AttrCustom])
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
		r.add(AttrCustom+":"+a, CmdSetAttribute, map[string]any{"attribute": a, "value": v})
	}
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
// attribute id; false when the key is absent (a version from before custom
// attributes).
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
