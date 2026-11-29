package kb

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestRestoreLegacyPageNameIsShortenedWithoutChangingSnapshot(t *testing.T) {
	original := strings.Repeat("界", 51)
	target := pipeline.Snapshot{Attributes: map[string]any{AttrName: original}}
	commands := (versioned{}).RestoreCommands("org", "page", pipeline.Snapshot{Attributes: map[string]any{AttrName: "Current"}}, target)
	if len(commands) != 1 || commands[0].Payload["name"] != strings.Repeat("界", 50) {
		t.Fatalf("restore commands: %+v", commands)
	}
	if target.Attributes[AttrName] != original {
		t.Fatal("snapshot was changed")
	}
}
