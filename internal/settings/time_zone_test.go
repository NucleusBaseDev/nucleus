package settings_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func TestTimeZoneFirstSeedIsAtomicAndAgentCanOnlyRead(t *testing.T) {
	e := newEnv(t)
	r := settings.NewReader(e.store)
	zone, fallback, err := r.TimeZone(context.Background(), root)
	if err != nil || zone != "UTC" || !fallback {
		t.Fatalf("fallback: %q %v %v", zone, fallback, err)
	}
	type answer struct {
		zone string
		err  error
	}
	answers := make(chan answer, 2)
	for _, candidate := range []string{"Asia/Kolkata", "America/New_York"} {
		go func(candidate string) {
			b, err := e.send(root, settings.CmdSeedTimeZone, map[string]any{"timeZone": candidate})
			var out struct {
				TimeZone string `json:"timeZone"`
			}
			if err == nil {
				err = json.Unmarshal(b, &out)
			}
			answers <- answer{out.TimeZone, err}
		}(candidate)
	}
	a, b := <-answers, <-answers
	if a.err != nil || b.err != nil || a.zone == "" || a.zone != b.zone {
		t.Fatalf("concurrent seeds: %+v %+v", a, b)
	}
	agent := access.AgentActor(org.RootUserID, "root", "agent")
	zone, fallback, err = r.TimeZone(context.Background(), agent)
	if err != nil || fallback || zone != a.zone {
		t.Fatalf("agent read: %q %v %v", zone, fallback, err)
	}
	if _, err := e.send(agent, settings.CmdSeedTimeZone, map[string]any{"timeZone": "UTC"}); err == nil {
		t.Fatal("agent changed a personal setting")
	}
	if _, err := e.send(root, settings.CmdSeedTimeZone, map[string]any{"timeZone": "Local"}); err == nil {
		t.Fatal("accepted Local")
	}
}
