package issues

import (
	"fmt"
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
	// Versions saved before BEN-40..42 keep none of the three: they stay as they are.
	legacy := pipeline.Snapshot{Attributes: map[string]any{AttrTitle: "T"}}
	if got := (versioned{}).RestoreCommands("org", "issue", cur, legacy); len(got) != 0 {
		t.Fatalf("legacy restore commands: %+v", got)
	}
}
