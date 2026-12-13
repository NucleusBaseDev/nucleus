package settings_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestUploadLimitDeclaration(t *testing.T) {
	def, ok := settings.Lookup(settings.KeyUploadLimit)
	if !ok {
		t.Fatal("upload_limit is not declared")
	}
	if !slices.Equal(def.Levels, []settings.Level{settings.LevelInstance}) {
		t.Fatalf("levels = %v, want instance only", def.Levels)
	}
	e := settings.Resolve(def, nil, settings.LevelInstance)
	if got := settings.UploadLimitBytes(e); got != 25<<20 {
		t.Fatalf("default = %d bytes, want 25 MB", got)
	}
	for _, good := range []string{"1", "100", "1024", "25.0"} {
		v, err := def.Normalize(json.RawMessage(good))
		if err != nil {
			t.Fatalf("%s refused: %v", good, err)
		}
		rows := []settings.Row{{Level: settings.LevelInstance, Key: def.Key, Value: v}}
		e := settings.Resolve(def, rows, settings.LevelInstance)
		var mb int64
		_ = json.Unmarshal(v, &mb)
		if settings.UploadLimitBytes(e) != mb*1_048_576 {
			t.Fatalf("%s: %d bytes", good, settings.UploadLimitBytes(e))
		}
	}
	for _, bad := range []string{"0", "1025", "2.5", `"25"`, "null", "true", "-1"} {
		if _, err := def.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("%s accepted", bad)
		}
	}
}
