package doc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRelinkFiles(t *testing.T) {
	known, unknown := NewID(), NewID()
	md := strings.Join([]string{
		"![chart](nucleus://file/" + known + ` "Q1")`,
		"See [the **file**](nucleus://file/" + known + "), <nucleus://file/" + known + "> and [gone](nucleus://file/" + unknown + ").",
		"> :::attachment{id=" + known + "}\n> :::",
		":::attachment{id=" + unknown + "}\n:::",
		"```\nnucleus://file/" + known + "\n```",
		"[site](https://example.com)",
	}, "\n\n")
	d, err := FromMarkdown(md, fileResolver{known: map[string]bool{known: true, unknown: true}})
	if err != nil {
		t.Fatal(err)
	}
	before := ToMarkdown(d)
	RelinkFiles(d, func(id string) (FileTarget, bool) {
		return FileTarget{Path: "../../files/abc", Name: "plan_[v1]*.pdf"}, id == known
	})
	got := ToMarkdown(d)
	for _, want := range []string{
		`![chart](../../files/abc "Q1")`,
		"[the **file**](../../files/abc)",
		"](../../files/abc) and [gone](nucleus://file/" + unknown + ").",
		"> :::attachment{id=" + known + "}\n> [attachment](../../files/abc) (read-only): plan\\_\\[v1\\]\\*.pdf\n> :::",
		":::attachment{id=" + unknown + "}\n[attachment](nucleus://file/" + unknown + ") (read-only)\n:::",
		"```\nnucleus://file/" + known + "\n```",
		"[site](https://example.com)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if t.Failed() {
		t.Logf("before:\n%s", before)
	}
}

// The attributes an attachment gets from RelinkFiles can't come from a stored
// tree, so they never change what the API returns.
func TestStoredAttachmentHasNoTarget(t *testing.T) {
	tree, _ := json.Marshal(Doc{SchemaVersion: SchemaVersion, Content: []*Node{{Type: TypeAttachment,
		Attrs: map[string]any{"id": NewID(), "fileId": NewID(), attrTargetPath: "x"}}}})
	if _, err := ParseJSON(tree); err == nil {
		t.Fatal("a stored attachment with a target was accepted")
	}
}
