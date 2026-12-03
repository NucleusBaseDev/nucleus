package kb

import (
	"context"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

type referenceTestPort struct {
	Port
	target string
}

func (p referenceTestPort) PageIDByPath(_ context.Context, _, _ string) (string, bool, error) {
	return p.target, true, nil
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
				raw, err := fromMarkdown(ctx, p, tc.actor, orgID, wsID, nil, input.md, &warnings)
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
