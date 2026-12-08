package kb

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

type referenceTestPort struct {
	Port
	target  string
	heading string
}

func (p referenceTestPort) PageIDByPath(_ context.Context, _, _ string) (string, bool, error) {
	return p.target, true, nil
}

func (p referenceTestPort) SectionPageContent(_ context.Context, id string) (json.RawMessage, bool, error) {
	if id != p.target {
		return nil, false, nil
	}
	return json.RawMessage(`{"schemaVersion":1,"content":[{"type":"heading","attrs":{"id":"` + p.heading +
		`","level":1},"content":[{"type":"text","text":"Deploy"}]}]}`), true, nil
}

// A section link by heading resolves only on a page the writer can read;
// otherwise it stays a plain link with a warning.
func TestSectionLinkByHeadingRespectsReadPermission(t *testing.T) {
	target := uuid.NewV7().String()
	p := referenceTestPort{target: target, heading: uuid.NewV7().String()}
	orgID := uuid.NewV7().String()
	md := "[s](nucleus://page/" + target + "#deploy)"
	for _, tc := range []struct {
		name  string
		actor access.Actor
		ok    bool
	}{
		{"readable", access.RootActor("root"), true},
		{"unreadable", access.UserActor("other"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, release, err := doc.PrepareMarkdown(context.Background(), md)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			var warnings []string
			raw, err := fromMarkdown(ctx, p, tc.actor, orgID, uuid.NewV7().String(), "", nil, md, &warnings)
			if err != nil {
				t.Fatal(err)
			}
			tree, err := doc.ParseJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			refs := doc.References(tree)
			if tc.ok {
				if len(refs) != 1 || refs[0].TargetBlockID != p.heading || len(warnings) != 0 {
					t.Fatalf("refs = %+v, warnings = %v", refs, warnings)
				}
				return
			}
			if len(refs) != 0 || !slices.Equal(warnings, []string{"unresolved_link:" + "nucleus://page/" + target + "#deploy"}) ||
				!strings.Contains(string(raw), `"href":"nucleus://page/`+target+`#deploy"`) {
				t.Fatalf("refs = %+v, warnings = %v, tree %s", refs, warnings, raw)
			}
		})
	}
}

func TestPreparedReferenceRespectsActorReadPermission(t *testing.T) {
	target := uuid.NewV7().String()
	p := referenceTestPort{target: target}
	orgID := uuid.NewV7().String()
	wsID := uuid.NewV7().String()
	for _, input := range []struct{ name, md string }{
		{"body", "[private](nucleus://page/Private)"},
		{"summary", "<details><summary>[private](nucleus://page/Private)</summary>\nbody\n</details>\n"},
	} {
		ctx, release, err := doc.PrepareMarkdown(context.Background(), input.md)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name  string
			actor access.Actor
			want  int
		}{
			{"readable", access.RootActor("root"), 1},
			{"unreadable", access.UserActor("other"), 0},
		} {
			t.Run(input.name+"/"+tc.name, func(t *testing.T) {
				var warnings []string
				raw, err := fromMarkdown(ctx, p, tc.actor, orgID, wsID, "", nil, input.md, &warnings)
				if err != nil {
					t.Fatal(err)
				}
				tree, err := doc.ParseJSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				if refs := doc.References(tree); len(refs) != tc.want {
					t.Fatalf("references=%+v want %d", refs, tc.want)
				}
			})
		}
		release()
	}
}
