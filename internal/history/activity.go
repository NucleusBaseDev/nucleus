package history

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Activity is the pipeline's activity hook (AD-32): one row per dispatched
// org command that changed a page, folder or issue, written in the
// command's transaction. Pass it as pipeline.Hooks.Activity.
type Activity struct{}

var _ pipeline.Activity = Activity{}

// Activity actions.
const (
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionTrash  = "trash"
)

// ItemFolder is the folder item kind, which has activity but no versions.
const ItemFolder = "folder"

// ItemProject is the item of a project's own changes: its statuses, types
// and labels (activity only; projects have no versions).
const ItemProject = "project"

// CoalesceWindow: autosaves by one (item, tab) within it update one open
// row instead of appending (AD-32).
const CoalesceWindow = 10 * time.Minute

// ItemInfo describes an item for its activity row, trashed or not.
type ItemInfo struct {
	Name        string
	WorkspaceID string
	ProjectID   string
	FolderID    string
}

// Entry is one stored activity row.
type Entry struct {
	ID            string
	CommandID     string
	Command       string
	WorkspaceID   string
	ActorID       string
	ActorLabel    string
	ActorKind     string
	Client        string
	Action        string
	ItemKind      string
	ItemID        string
	ItemName      string
	ProjectID     string
	FolderID      string
	ChangedFields []string
	// Changes are the old and new values, nil when none were recorded.
	Changes   []pipeline.FieldChange
	VersionID string
	Affected  []pipeline.ItemRef
	TabID     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ActivityPort is the activity part of Port.
type ActivityPort interface {
	// Describe reads an item's name and containers, trashed items included.
	Describe(ctx context.Context, kind, id string) (ItemInfo, bool, error)
	// OpenEntry finds the newest row for (item, tab, actor, command)
	// updated at or after since: its ID, ChangedFields and Changes.
	OpenEntry(ctx context.Context, kind, id, tabID, actorID, command string, since time.Time) (Entry, bool, error)
	InsertEntry(ctx context.Context, e Entry) error
	// TouchEntry stores an open row's UpdatedAt, ChangedFields and Changes
	// and, when it is not "", its VersionID.
	TouchEntry(ctx context.Context, e Entry) error
	InsertTrashUnit(ctx context.Context, u TrashUnit) error
}

// TrashUnit is one trash_unit row (AD-28).
type TrashUnit struct {
	ID               string
	RootKind         string
	RootID           string
	OriginalParentID string
	TrashedBy        string
	ActorLabel       string
	Client           string
	CreatedAt        time.Time
}

// autosaves are the commands a tab repeats while someone types.
var autosaves = map[string]bool{
	"kb.UpdatePageContent":            true,
	"issues.UpdateDescription":        true,
	"kb.UpdatePageSection":            true,
	"issues.UpdateDescriptionSection": true,
}

// changedFields names what each command changes; a command not listed
// changes no named field.
var changedFields = map[string][]string{
	"kb.CreateFolder":                 {"name"},
	"kb.RenameFolder":                 {"name"},
	"kb.MoveFolder":                   {"folder"},
	"kb.CreatePage":                   {"name", "content"},
	"kb.RenamePage":                   {"name"},
	"kb.MovePage":                     {"folder"},
	"kb.UpdatePageContent":            {"content"},
	"kb.UpdatePageSection":            {"content"},
	"kb.LinkPage":                     {"content"},
	"kb.SetFolderPurpose":             {"purpose"},
	"kb.SetPageTemplate":              {"template"},
	"kb.SetChoicesDone":               {"choicesDone"},
	"kb.SetAITag":                     {"tag"},
	"kb.SetUserAITag":                 {"tag"},
	"kb.SetNonAITag":                  {"tag"},
	"kb.RemoveTag":                    {"tag"},
	"issues.CreateIssue":              {"title", "description"},
	"issues.CreateIssues":             {"title", "description"},
	"issues.SetStatus":                {"status"},
	"issues.SetType":                  {"type"},
	"issues.SetPriority":              {"priority"},
	"issues.SetAssignee":              {"assignee"},
	"issues.ChangeLabels":             {"labels"},
	"issues.SetDueDate":               {"dueDate"},
	"issues.SetParent":                {"parent"},
	"issues.ClaimIssue":               {"claim"},
	"issues.ReleaseIssue":             {"claim"},
	"issues.SetChoicesDone":           {"choicesDone"},
	"issues.Reorder":                  {"rank"},
	"issues.SetAttribute":             {"custom"},
	"issues.AddComment":               {"comments"},
	"issues.TrashComment":             {"comments"},
	"issues.RestoreComment":           {"comments"},
	"issues.SetTitle":                 {"title"},
	"issues.UpdateDescription":        {"description"},
	"issues.UpdateDescriptionSection": {"description"},
	"issues.CheckCriteria":            {"description"},
	"links.LinkIssuePage":             {"links"},
	"links.UnlinkIssuePage":           {"links"},
	"links.LinkIssues":                {"links"},
	"links.UnlinkIssues":              {"links"},
	CmdRestoreVersion:                 {"version"},
	"issues.CreateProject":            {"name"},
	"issues.CreateStatus":             {"statuses"},
	"issues.RenameStatus":             {"statuses"},
	"issues.ReorderStatuses":          {"statuses"},
	"issues.DeleteStatus":             {"statuses"},
	"issues.SetStatusWaits":           {"statuses"},
	"issues.CreateType":               {"types"},
	"issues.RenameType":               {"types"},
	"issues.ReorderTypes":             {"types"},
	"issues.DeleteType":               {"types"},
	"issues.CreateLabel":              {"labels"},
	"issues.RenameLabel":              {"labels"},
	"issues.DeleteLabel":              {"labels"},
}

// ChangedFields returns the static field names shared by activity and live
// invalidations. The stream excludes user-provided custom attribute names.
func ChangedFields(command string) []string { return changedFields[command] }

// eachIssue are the commands that write one row per issue they change: a
// typed link changes both issues, and each issue's history shows it.
var eachIssue = map[string]bool{"links.LinkIssues": true, "links.UnlinkIssues": true}

// ActionOf is a command's activity action.
func ActionOf(command string) string {
	switch {
	case command == CmdTrashItem:
		return ActionTrash
	case strings.Contains(command, ".Create"):
		return ActionCreate
	}
	return ActionUpdate
}

// actionOn is the action of a command on its entry's item: a project's
// catalog commands (CreateStatus and the like) update the project.
func actionOn(command, kind string) string {
	if kind == ItemProject && command != "issues.CreateProject" && command != CmdTrashItem {
		return ActionUpdate
	}
	return ActionOf(command)
}

func hasActivity(kind string) bool {
	return kind == ItemPage || kind == ItemFolder || kind == ItemIssue || kind == ItemProject
}

func withActivity(items []pipeline.ItemRef) (out []pipeline.ItemRef) {
	for _, it := range items {
		if hasActivity(it.Kind) {
			out = append(out, it)
		}
	}
	return out
}

// primaryItem is the item an entry is about: the command's version item,
// else its target, else the first affected page, folder or issue.
func primaryItem(c *pipeline.Call, items []pipeline.ItemRef) (pipeline.ItemRef, bool) {
	if it, ok := pipeline.VersionItemOf(c.Command); ok && hasActivity(it.Kind) {
		return it, true
	}
	t := c.Command.Target()
	if hasActivity(t.Kind) && contains(items, pipeline.ItemRef{Kind: t.Kind, ID: t.ID}) {
		return pipeline.ItemRef{Kind: t.Kind, ID: t.ID}, true
	}
	for _, it := range items {
		if hasActivity(it.Kind) {
			return it, true
		}
	}
	return pipeline.ItemRef{}, false
}

func contains(items []pipeline.ItemRef, it pipeline.ItemRef) bool {
	for _, x := range items {
		if x == it {
			return true
		}
	}
	return false
}

func activityPort(tx pipeline.Tx) ActivityPort { return tx.Port(PortHistory).(ActivityPort) }

// Record writes the command's activity row, or updates the open row of an
// autosave burst.
func (Activity) Record(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, items []pipeline.ItemRef) error {
	// A restore's sub-commands are covered by the restore's own row, which
	// tells what they changed.
	if c.Parent != nil {
		keepChanges(c)
		return nil
	}
	if tx.File().Kind != pipeline.FileOrg || c.Actor.IsAnonymous() {
		return nil
	}
	touched := withActivity(items)
	if len(touched) == 0 {
		return nil
	}
	if m, ok := c.Command.(pipeline.ItemChanger); ok {
		return insertOwnEntries(ctx, tx, c, m, touched)
	}
	// A project is the entry's item only for its own changes (its catalog):
	// an issue's create bumps its project too, and is about the issue.
	if own := slices.DeleteFunc(slices.Clone(touched), func(it pipeline.ItemRef) bool { return it.Kind == ItemProject }); len(own) > 0 {
		touched = own
	}
	if eachIssue[c.Name] {
		for _, it := range touched {
			if err := insertEntry(ctx, tx, c, it, touched); err != nil {
				return err
			}
		}
		return nil
	}
	// A "detach" trash clears the parent of each direct sub-issue: each gets
	// its own parent entry, under the same command (AD-28).
	if t, isTrash := c.Command.(*TrashItem); isTrash && len(t.detached) > 0 {
		for _, it := range touched {
			if _, ok := t.detached[it]; ok {
				if err := insertEntryAs(ctx, tx, c, it, touched, told{c.Name, ActionUpdate, []string{"parent"}, []pipeline.FieldChange{t.cleared[it]}}); err != nil {
					return err
				}
			}
		}
		touched = slices.DeleteFunc(touched, func(it pipeline.ItemRef) bool { _, ok := t.detached[it]; return ok })
	}
	item, ok := primaryItem(c, touched)
	if !ok {
		return nil
	}
	p := activityPort(tx)
	versionID := state(c).versions[item]
	if c.TabID != "" && autosaves[c.Name] {
		if joined, err := joinOpenEntry(ctx, p, c, item, versionID); joined || err != nil {
			return err
		}
	}
	return insertEntry(ctx, tx, c, item, touched)
}

// joinOpenEntry adds an autosave to the open row of its burst; false when
// there is none, or none that it continues.
func joinOpenEntry(ctx context.Context, p ActivityPort, c *pipeline.Call, item pipeline.ItemRef, versionID string) (bool, error) {
	at := now()
	open, ok, err := p.OpenEntry(ctx, item.Kind, item.ID, c.TabID, c.Actor.UserID, c.Name, at.Add(-CoalesceWindow))
	if err != nil || !ok || !continues(open, c, item) {
		return false, err
	}
	joinBurst(&open, c, item)
	open.UpdatedAt, open.VersionID = at, versionID
	return true, p.TouchEntry(ctx, open)
}

// continues says that the values the row recorded are still what this command
// started from. Otherwise someone else changed them in between, in a row of
// their own, and joining would count that change twice.
func continues(open Entry, c *pipeline.Call, item pipeline.ItemRef) bool {
	for _, ch := range changesOf(c, item) {
		k := slices.IndexFunc(open.Changes, func(o pipeline.FieldChange) bool { return o.Field == ch.Field })
		if k >= 0 && !reflect.DeepEqual(open.Changes[k].To, ch.From) {
			return false
		}
	}
	return true
}

// joinBurst adds what an autosave changed to its burst's open row: a value
// goes from what it was before the burst to what it is now, and one that is
// back where it started is no change.
func joinBurst(open *Entry, c *pipeline.Call, item pipeline.ItemRef) {
	for _, f := range fieldsOf(c) {
		if !slices.Contains(open.ChangedFields, f) {
			open.ChangedFields = append(open.ChangedFields, f)
		}
	}
	for _, ch := range changesOf(c, item) {
		k := slices.IndexFunc(open.Changes, func(o pipeline.FieldChange) bool { return o.Field == ch.Field })
		if k < 0 {
			open.Changes = append(open.Changes, ch)
			continue
		}
		open.Changes[k].To = ch.To
		if reflect.DeepEqual(open.Changes[k].From, ch.To) {
			open.Changes = slices.Delete(open.Changes, k, k+1)
			open.ChangedFields = slices.DeleteFunc(open.ChangedFields, func(f string) bool { return f == ch.Field })
		}
	}
	if len(open.ChangedFields) == 0 {
		open.ChangedFields = changedFields[c.Name]
	}
}

// fieldsOf names what the command changed. A command may name its fields
// itself: issues.SetAttribute names the attribute ("custom:<name>").
func fieldsOf(c *pipeline.Call) []string {
	fields := changedFields[c.Name]
	if f, ok := c.Command.(interface{ ActivityFields() []string }); ok {
		fields = f.ActivityFields()
	}
	if fields == nil {
		fields = []string{}
	}
	return fields
}

// insertEntry appends the command's row about item.
func insertEntry(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef, touched []pipeline.ItemRef) error {
	return insertEntryAs(ctx, tx, c, item, touched, told{c.Name, actionOn(c.Name, item.Kind), fieldsOf(c), changesOf(c, item)})
}

// insertOwnEntries gives each item a row about itself alone: naming all the
// others in each would grow with their square.
func insertOwnEntries(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, m pipeline.ItemChanger, touched []pipeline.ItemRef) error {
	for _, it := range touched {
		what := told{c.Name, actionOn(c.Name, it.Kind), fieldsOf(c), changesOf(c, it)}
		if name, changes, ok := m.ItemChange(it); ok {
			fields := make([]string, len(changes))
			for i, ch := range changes {
				fields[i] = ch.Field
			}
			what = told{name, actionOn(name, it.Kind), fields, changes}
		}
		if err := insertEntryAs(ctx, tx, c, it, []pipeline.ItemRef{it}, what); err != nil {
			return err
		}
	}
	return nil
}

type changesKey struct{}

// keepChanges keeps the values a sub-command changed for its root's row.
func keepChanges(c *pipeline.Call) {
	s, ok := c.Command.(pipeline.ChangeSource)
	if !ok || len(s.RecordedChanges()) == 0 {
		return
	}
	kept, _ := c.State(changesKey{}).(map[pipeline.ItemRef][]pipeline.FieldChange)
	if kept == nil {
		kept = map[pipeline.ItemRef][]pipeline.FieldChange{}
		c.SetState(changesKey{}, kept)
	}
	t := c.Command.Target()
	item := pipeline.ItemRef{Kind: t.Kind, ID: t.ID}
	kept[item] = append(kept[item], s.RecordedChanges()...)
}

// changesOf is the values the command and its sub-commands changed on item.
func changesOf(c *pipeline.Call, item pipeline.ItemRef) []pipeline.FieldChange {
	kept, _ := c.State(changesKey{}).(map[pipeline.ItemRef][]pipeline.FieldChange)
	out := kept[item]
	t := c.Command.Target()
	if s, ok := c.Command.(pipeline.ChangeSource); ok && item == (pipeline.ItemRef{Kind: t.Kind, ID: t.ID}) {
		out = append(out, s.RecordedChanges()...)
	}
	return out
}

// told is what a row says happened to its item.
type told struct {
	command string
	action  string
	fields  []string
	changes []pipeline.FieldChange
}

// insertEntryAs appends a row about item that says what.
func insertEntryAs(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef, touched []pipeline.ItemRef, what told) error {
	p := activityPort(tx)
	versionID := state(c).versions[item]
	at := now()
	info, ok, err := p.Describe(ctx, item.Kind, item.ID)
	if err != nil || !ok {
		return err
	}
	kind := "user"
	if c.Actor.Kind == access.KindAgent {
		kind = "agent"
	}
	return p.InsertEntry(ctx, Entry{
		ID: uuid.NewV7().String(), CommandID: c.CommandID, Command: what.command, WorkspaceID: info.WorkspaceID,
		ActorID: c.Actor.UserID, ActorLabel: c.Actor.Label(), ActorKind: kind, Client: c.Actor.Client,
		Action: what.action, ItemKind: item.Kind, ItemID: item.ID, ItemName: info.Name,
		ProjectID: info.ProjectID, FolderID: info.FolderID, ChangedFields: what.fields, Changes: what.changes, VersionID: versionID,
		Affected: touched, TabID: c.TabID, CreatedAt: at, UpdatedAt: at,
	})
}
