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
