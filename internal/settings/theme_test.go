package settings_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestTheme(t *testing.T) {
	d, ok := settings.Lookup(settings.KeyTheme)
	if !ok || !slices.Equal(d.Levels, settings.Levels) || string(d.Default) != "{}" {
		t.Fatal(d)
	}
	const asset = "01926200-f8bc-7000-aa00-000000000001"
	const other = "01926200-f8bc-7000-aa00-000000000002"
	v, err := d.Normalize(json.RawMessage(`{"preset":"ink","light":{"accent":"#aaBA00","font":"inter","density":"airy","radius":0,"cover":"` + asset + `"},"dark":{"radius":32,"background":"` + other + `","cover":"` + asset + `"}}`))
	if err != nil || !slices.Equal(settings.ThemeImages(v), []string{asset, other}) {
		t.Fatalf("%s %v", v, err)
	}
	for _, bad := range []string{`null`, `[]`, `{"preset":"bad"}`, `{"Light":{}}`, `{"dark":null}`, `{"dark":{"danger":"#ab0000"}}`, `{"light":{"accent":"red"}}`, `{"dark":{"radius":-1}}`, `{"dark":{"radius":33}}`, `{"dark":{"radius":1.5}}`, `{"light":{"density":true}}`, `{"light":{"font":"url(x)"}}`, `{"light":{"background":"https://example.invalid"}}`, `{"light":{"cover":"01926200-f8bc-4000-aa00-000000000001"}}`} {
		if _, err := d.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	rows := []settings.Row{row(settings.LevelInstance, d.Key, string(v), false), row(settings.LevelWorkspace, d.Key, `{"dark":{"radius":0}}`, false)}
	e := settings.Resolve(d, rows, settings.LevelProject)
	if string(e.Value) != string(rows[1].Value) || e.Source != "workspace" {
		t.Fatal(e)
	}
	rows[0].Locked = true
	e = settings.Resolve(d, rows, settings.LevelProject)
	if e.State != settings.StateLocked || e.Source != "instance" || string(e.Value) != string(v) {
		t.Fatal(e)
	}
}
