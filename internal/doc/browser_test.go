package doc

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
)

// testdata/corpus/browser/*.json are trees the editor produced in a real
// browser (web/e2e/editor-fixtures.spec.ts builds each block through the
// UI). Each must pass ParseJSON as stored, already be canonical (Validate
// changes nothing), and round-trip through ToMarkdown and FromMarkdown
// unchanged apart from ids (CAP-5).
func TestBrowserFixtures(t *testing.T) {
	cs := cases(t, filepath.Join(corpusDir, "browser"), ".json")
	if len(cs) == 0 {
		t.Fatal("no browser fixtures: run make e2e")
	}
	used := map[string]bool{}
	for _, c := range cs {
		t.Run(filepath.Base(c), func(t *testing.T) {
			raw := readFile(t, c+".json")
			usedTypes(t, c+".json", used)

			d, err := ParseJSON([]byte(raw))
			if err != nil {
				t.Fatalf("ParseJSON: %v", err)
			}
			var asStored Doc
			dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&asStored); err != nil {
				t.Fatal(err)
			}
			want := stripped(t, d)
			if got := stripped(t, &asStored); got != want {
				t.Errorf("the editor's tree is not canonical: Validate changed it\n--- editor\n%s\n--- canonical\n%s", got, want)
			}

			md := ToMarkdown(d)
			back, err := FromMarkdown(md, nil)
			if err != nil {
				t.Fatalf("FromMarkdown: %v", err)
			}
			if got := stripped(t, back); got != want {
				t.Errorf("Markdown round trip changed the tree\n--- markdown\n%s\n--- got\n%s\n--- want\n%s", md, got, want)
			}
			if again := ToMarkdown(back); again != md {
				t.Errorf("Markdown is not a fixed point\n--- first\n%s\n--- second\n%s", md, again)
			}
		})
	}
	// Every block, inline and mark the editor creates (from the `/` menu,
	// Markdown shortcuts, the toolbar, keys or a pasted video link) has a
	// browser fixture. Images, attachments and references are only loaded,
	// never created, in this story.
	for _, typ := range []string{
		TypeParagraph, TypeHeading, TypeBulletList, TypeOrderedList, TypeTaskList, TypeBlockquote,
		TypeHorizontalRule, TypeTable, TypeCodeBlock, TypeHTMLBlock, TypeCallout, TypeToggle, TypeVideoEmbed,
		TypeHardBreak, MarkBold, MarkItalic, MarkStrike, MarkHighlight, MarkCode, MarkLink,
	} {
		if !used[typ] {
			t.Errorf("%s: no browser fixture", typ)
		}
	}
}
