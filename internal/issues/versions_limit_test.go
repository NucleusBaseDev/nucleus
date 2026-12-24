package issues

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestRestoreLegacyIssueTitleIsShortenedWithoutChangingSnapshot(t *testing.T) {
	original := strings.Repeat("😀", 51)
	target := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: original}}
	commands := (versioned{}).RestoreCommands("org", "issue", pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "Current"}}, target)
	if len(commands) != 1 || commands[0].Payload["title"] != strings.Repeat("😀", 50) {
		t.Fatalf("restore commands: %+v", commands)
	}
	if target.Attributes[AttrTitle] != original {
		t.Fatal("snapshot was changed")
	}
}

func TestRestoreTypeAndPriority(t *testing.T) {
	cur := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T", AttrStatusID: "s", AttrTypeID: "bug", AttrPriority: PriorityHigh}}
	target := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T", AttrStatusID: "s", AttrTypeID: "task", AttrPriority: PriorityNone}}
	got := (versioned{}).RestoreCommands("org", "issue", cur, target)
	if len(got) != 2 || got[0].Name != CmdSetType || got[0].Payload["typeId"] != "task" || got[1].Name != CmdSetPriority || got[1].Payload["priority"] != PriorityNone {
		t.Fatalf("restore commands: %+v", got)
	}
	// A version saved before type and priority were kept leaves them as they are.
	legacy := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T", AttrStatusID: "s"}}
	if got := (versioned{}).RestoreCommands("org", "issue", cur, legacy); len(got) != 0 {
		t.Fatalf("legacy restore commands: %+v", got)
	}
}

func TestRestoreAssigneeLabelsAndDueDate(t *testing.T) {
	cur := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T", AttrAssigneeID: "u1", AttrLabelIDs: []string{"a", "b"}, AttrDueDate: ""}}
	// A stored snapshot reads its label list back as []any.
	target := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T", AttrAssigneeID: "", AttrLabelIDs: []any{"b", "c"}, AttrDueDate: "2026-12-31"}}
	got := (versioned{}).RestoreCommands("org", "issue", cur, target)
	if len(got) != 3 || got[0].Name != CmdSetAssignee || got[0].Payload["assigneeId"] != "" ||
		got[1].Name != CmdChangeLabels || fmt.Sprint(got[1].Payload["add"], got[1].Payload["remove"]) != "[c] [a]" ||
		got[2].Name != CmdSetDueDate || got[2].Payload["dueDate"] != "2026-12-31" {
		t.Fatalf("restore commands: %+v", got)
	}
	// A version saved before the three were kept leaves them as they are.
	legacy := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T"}}
	if got := (versioned{}).RestoreCommands("org", "issue", cur, legacy); len(got) != 0 {
		t.Fatalf("legacy restore commands: %+v", got)
	}
}

// Every field that differs is restored by its own command, in one fixed order.
func TestRestoreCommandsOrder(t *testing.T) {
	cur := pipeline.Snapshot{ContentRevision: 7, Tree: []byte(`"now"`), Attributes: map[string]any{
		AttrTitle: "Now", AttrStatusID: "s2", AttrTypeID: "t2", AttrPriority: PriorityLow, AttrAssigneeID: "u2",
		AttrLabelIDs: []string{"a"}, AttrDueDate: "2026-12-02", AttrParentID: "p2",
		AttrCustom: map[string]any{"c1": "now", "c2": 5, "c4": "same"}}}
	target := pipeline.Snapshot{Tree: []byte(`"then"`), Attributes: map[string]any{
		AttrTitle: "Then", AttrStatusID: "s1", AttrTypeID: "t1", AttrPriority: PriorityHigh, AttrAssigneeID: "u1",
		AttrLabelIDs: []any{"b"}, AttrDueDate: "2026-12-01", AttrParentID: "",
		AttrCustom: map[string]any{"c1": "then", "c3": 8.5, "c4": "same"}}}
	var got []string
	for _, c := range (versioned{}).RestoreCommands("org", "issue", cur, target) {
		b, err := json.Marshal(c.Payload)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, c.Field+" "+c.Name+" "+string(b))
	}
	want := []string{
		` issues.UpdateDescription {"baseContentRevision":7,"content":"then","issueId":"issue","orgId":"org"}`,
		`title issues.SetTitle {"issueId":"issue","orgId":"org","title":"Then"}`,
		`statusId issues.SetStatus {"issueId":"issue","orgId":"org","statusId":"s1"}`,
		`typeId issues.SetType {"issueId":"issue","orgId":"org","typeId":"t1"}`,
		`priority issues.SetPriority {"issueId":"issue","orgId":"org","priority":"high"}`,
		`assigneeId issues.SetAssignee {"assigneeId":"u1","issueId":"issue","orgId":"org"}`,
		`labelIds issues.ChangeLabels {"add":["b"],"issueId":"issue","orgId":"org","remove":["a"]}`,
		`dueDate issues.SetDueDate {"dueDate":"2026-12-01","issueId":"issue","orgId":"org"}`,
		`parentId issues.SetParent {"issueId":"issue","orgId":"org","parentId":""}`,
		`custom:c1 issues.SetAttribute {"attribute":"c1","issueId":"issue","orgId":"org","value":"then"}`,
		`custom:c2 issues.SetAttribute {"attribute":"c2","issueId":"issue","orgId":"org","value":null}`,
		`custom:c3 issues.SetAttribute {"attribute":"c3","issueId":"issue","orgId":"org","value":8.5}`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("restore commands:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The same state, or one that kept nothing, needs none.
	for name, target := range map[string]pipeline.Snapshot{"same": cur, "empty": {}} {
		if got := (versioned{}).RestoreCommands("org", "issue", cur, target); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
