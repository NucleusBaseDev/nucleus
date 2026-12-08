package issues

import (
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
