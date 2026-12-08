package doc

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

// Section edits (AD-31, BEN-23) at tree level.

const sectionPage = `# A

Alpha.

## A1

- one
- two

# B

Beta.

> ## Quoted
>
> Inside.
>
> ## Next
>
> After.

# C

Gamma.
`

// blockBytes maps every block id of d to its canonical JSON without its child
// blocks (each is compared on its own; a container's list of children is
// what a nested edit changes).
func blockBytes(t *testing.T, d *Doc) map[string]string {
	t.Helper()
	out := map[string]string{}
	walkBlocks(d.Content, func(n *Node) {
		own := *n
		own.Content = nil
		for _, c := range n.Content {
			if isBlock(c) {
				continue
			}
			own.Content = append(own.Content, c)
		}
		b, err := json.Marshal(&own)
		if err != nil {
			t.Fatal(err)
		}
		out[attrString(n, "id")] = string(b)
	})
	return out
}

func sectionIDs(t *testing.T, d *Doc, ref string) []string {
	t.Helper()
	_, blocks, err := ResolveSection(d, ref)
	if err != nil {
		t.Fatalf("%s: %v", ref, err)
	}
	var out []string
	walkBlocks(blocks, func(n *Node) { out = append(out, attrString(n, "id")) })
	return out
}

// keptOutside checks every block of before outside the ids in inside is in
// after, byte-identical.
func keptOutside(t *testing.T, before map[string]string, inside []string, after *Doc) {
	t.Helper()
	now := blockBytes(t, after)
	for id, b := range before {
		if slices.Contains(inside, id) {
			continue
		}
		if now[id] != b {
			t.Errorf("block outside the section changed: %s\nwas %s", now[id], b)
		}
	}
}

func TestReplaceSectionKeepsEverythingOutside(t *testing.T) {
	d := fromMD(t, sectionPage)
	before := blockBytes(t, d)
	inside := sectionIDs(t, d, "B")
	alpha := d.Content[1]
	got, warnings, err := ReplaceSection(context.Background(), d, "b", "# B\n\nBeta, edited.\n\nMore.\n", nil)
	if err != nil || len(warnings) != 0 {
		t.Fatalf("replace: %v %v", err, warnings)
	}
	if err := Validate(got); err != nil {
		t.Fatal(err)
	}
	keptOutside(t, before, inside, got)
	if got.Content[1] != alpha {
		t.Error("a block outside the section was rebuilt")
	}
	want := "# A\n\nAlpha.\n\n## A1\n\n- one\n- two\n\n# B\n\nBeta, edited.\n\nMore.\n\n# C\n\nGamma.\n"
	if md := ToMarkdown(got); md != want {
		t.Errorf("markdown = %q", md)
	}
	// AD-8 inside: the heading and the edited paragraph keep their ids.
	if attrString(got.Content[4], "id") != inside[0] || attrString(got.Content[5], "id") != inside[1] {
		t.Error("the section's own blocks lost their ids")
	}
}

func TestReplaceSectionNested(t *testing.T) {
	d := fromMD(t, sectionPage)
	before := blockBytes(t, d)
	inside := sectionIDs(t, d, "B > Quoted")
	got, _, err := ReplaceSection(context.Background(), d, "Quoted", "## Quoted again\n\nChanged.\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	keptOutside(t, before, inside, got)
	if md := ToMarkdown(got); !strings.Contains(md, "> ## Quoted again\n>\n> Changed.\n>\n> ## Next\n") {
		t.Errorf("markdown = %q", md)
	}
}

func TestDeleteAndRenameSection(t *testing.T) {
	d := fromMD(t, sectionPage)
	before := blockBytes(t, d)
	inside := sectionIDs(t, d, "A > A1")
	got, _, err := ReplaceSection(context.Background(), d, "A1", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	keptOutside(t, before, inside, got)
	if md := ToMarkdown(got); !strings.HasPrefix(md, "# A\n\nAlpha.\n\n# B\n") {
		t.Errorf("deleted = %q", md)
	}

	d = fromMD(t, sectionPage)
	heading := attrString(d.Content[0], "id")
	got, _, err = ReplaceSection(context.Background(), d, heading, "# Policy\n\nAlpha.\n\n## A1\n\n- one\n- two\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if attrString(got.Content[0], "id") != heading || headingText(got.Content[0]) != "Policy" {
		t.Errorf("renamed heading = %+v", got.Content[0])
	}
}

func TestSectionMarkdownMustStartWithAHeading(t *testing.T) {
	for _, md := range []string{"- a", "Text.\n\n# B\n", "<!-- -->"} {
		d := fromMD(t, sectionPage)
		was := ToMarkdown(d)
		if _, _, err := ReplaceSection(context.Background(), d, "B", md, nil); !errors.Is(err, ErrNotASection) {
			t.Errorf("%q: err = %v", md, err)
		}
		if ToMarkdown(d) != was {
			t.Errorf("%q: a refused edit changed the tree", md)
		}
		if _, _, err := InsertSection(context.Background(), d, Position{After: End}, md, nil); !errors.Is(err, ErrNotASection) {
			t.Errorf("insert %q: err = %v", md, err)
		}
	}
	d := fromMD(t, sectionPage)
	if _, _, err := InsertSection(context.Background(), d, Position{}, "  \n", nil); !errors.Is(err, ErrNotASection) {
		t.Errorf("empty insert: err = %v", err)
	}
}

func TestSectionEditsRefuseMissingAndAmbiguous(t *testing.T) {
	d := fromMD(t, sectionPage+"\n## A1\n\nAgain.\n")
	var se *SectionError
	if _, _, err := ReplaceSection(context.Background(), d, "A1", "## A1\n", nil); !errors.As(err, &se) || !se.Ambiguous || len(se.Candidates) != 2 {
		t.Errorf("ambiguous = %v", err)
	}
	if _, _, err := ReplaceSection(context.Background(), d, "Nope", "## Nope\n", nil); !errors.As(err, &se) || se.Ambiguous {
		t.Errorf("missing = %v", err)
	}
	if _, _, err := InsertSection(context.Background(), d, Position{After: "Nope"}, "## New\n", nil); !errors.As(err, &se) || se.Ambiguous {
		t.Errorf("missing after = %v", err)
	}
}

func TestInsertSection(t *testing.T) {
	for _, c := range []struct {
		name string
		pos  Position
		want string
	}{
		{"after a section's extent", Position{After: "A"}, "# A\n\nAlpha.\n\n## A1\n\n- one\n- two\n\n## New\n\nText.\n\n# B\n"},
		{"after a nested section", Position{After: "Quoted"}, "> Inside.\n>\n> ## New\n>\n> Text.\n>\n> ## Next\n"},
		{"before a section", Position{Before: "C"}, "> After.\n\n## New\n\nText.\n\n# C\n"},
		{"at the end", Position{After: End}, "# C\n\nGamma.\n\n## New\n\nText.\n"},
		{"at the end by default", Position{}, "# C\n\nGamma.\n\n## New\n\nText.\n"},
		{"at the End, any case", Position{After: " END "}, "# C\n\nGamma.\n\n## New\n\nText.\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := fromMD(t, sectionPage)
			before := blockBytes(t, d)
			got, _, err := InsertSection(context.Background(), d, c.pos, "## New\n\nText.\n", nil)
			if err != nil {
				t.Fatal(err)
			}
			keptOutside(t, before, nil, got)
			if md := ToMarkdown(got); !strings.Contains(md, c.want) {
				t.Errorf("markdown = %q", md)
			}
		})
	}
}

type sectionResolver struct {
	testResolver
	self     string
	sections map[string]string // "pageId#ref" -> block id
}

func (r sectionResolver) SelfPage() string { return r.self }
func (r sectionResolver) ResolveSection(pageID, ref string) (string, bool) {
	id, ok := r.sections[pageID+"#"+ref]
	return id, ok
}

// sectionLinks lists "pageId#blockId" of the section links of d, and the
// href of its plain links.
func links(d *Doc) (sections, plain []string) {
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Type {
			case TypeSectionLink:
				sections = append(sections, attrString(n, "pageId")+"#"+attrString(n, "blockId"))
			case TypeText:
				for _, m := range n.Marks {
					if m.Type == MarkLink {
						plain = append(plain, m.Attrs["href"].(string))
					}
				}
			}
			walk(n.Content)
		}
	}
	walk(d.Content)
	return sections, plain
}

func TestSectionLinksByHeading(t *testing.T) {
	self := NewID()
	deploy := NewID()
	r := sectionResolver{self: self, sections: map[string]string{testPageID + "#Deploy steps": deploy}}
	md := "# Rules\n\nSee [deploy](nucleus://page/Docs/Setup%20Guide#Deploy%20steps), [rules](#rules), " +
		"[self by path](nucleus://page/Docs/Setup%20Guide#Rules) and [gone](#Gone) and [other](nucleus://page/Docs/Setup%20Guide#Gone).\n"
	d, warnings, err := FromMarkdownWithWarnings(md, r)
	if err != nil {
		t.Fatal(err)
	}
	rules := attrString(d.Content[0], "id")
	sections, plain := links(d)
	if !slices.Equal(sections, []string{testPageID + "#" + deploy, self + "#" + rules}) {
		t.Errorf("section links = %v", sections)
	}
	// The page path is another page's here, so its Rules is not ours.
	if !slices.Equal(plain, []string{"nucleus://page/Docs/Setup%20Guide#Rules", "#Gone", "nucleus://page/Docs/Setup%20Guide#Gone"}) {
		t.Errorf("plain links = %v", plain)
	}
	// (Same-page links are resolved last.)
	if !slices.Equal(warnings, []string{"unresolved_link:nucleus://page/Docs/Setup%20Guide#Rules",
		"unresolved_link:nucleus://page/Docs/Setup%20Guide#Gone", "unresolved_link:#Gone"}) {
		t.Errorf("warnings = %v", warnings)
	}

	// The page's own path is a same-page link too.
	r.self = testPageID
	d, warnings, err = FromMarkdownWithWarnings("# Rules\n\n[self](nucleus://page/Docs/Setup%20Guide#Rules)\n", r)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	if sections, _ := links(d); !slices.Equal(sections, []string{testPageID + "#" + attrString(d.Content[0], "id")}) {
		t.Errorf("self by path = %v", sections)
	}

	// Without a page (an issue), #heading stays a plain link.
	d, warnings, err = FromMarkdownWithWarnings("# Rules\n\n[x](#Rules)\n", testResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if _, plain := links(d); !slices.Equal(plain, []string{"#Rules"}) || !slices.Equal(warnings, []string{"unresolved_link:#Rules"}) {
		t.Errorf("issue link = %v %v", plain, warnings)
	}
}

// A same-page link resolves against the final tree: a heading the same
// write adds, or one elsewhere on the page, after a section edit.
func TestSelfLinksResolveAgainstTheFinalTree(t *testing.T) {
	self := NewID()
	r := sectionResolver{self: self}
	d := fromMD(t, sectionPage)
	c := attrString(d.Content[len(d.Content)-2], "id")
	got, warnings, err := ReplaceSection(context.Background(), d, "A1", "## A1\n\nSee [C](#C) and [new](#Added).\n\n### Added\n", r)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	_, blocks, _ := ResolveSection(got, "Added")
	sections, _ := links(got)
	if !slices.Equal(sections, []string{self + "#" + c, self + "#" + attrString(blocks[0], "id")}) {
		t.Errorf("links = %v", sections)
	}
	// Replace keeps the resolved link as it is.
	md := ToMarkdown(got)
	again, warnings, err := ReplaceWithWarnings(got, md, r)
	if err != nil || len(warnings) != 0 || ToMarkdown(again) != md {
		t.Errorf("rewrite = %v %v %q", err, warnings, ToMarkdown(again))
	}
}

func TestSetTaskItems(t *testing.T) {
	md := "# Goal\n\n- [ ] not here\n\n## Acceptance criteria\n\n- [ ] First one\n- [x] Tests  cover it\n  - [ ] nested\n- [ ] Same\n- [ ] same\n\n## Outcome\n\n- [ ] later\n"
	d := fromMD(t, md)
	changed, err := SetTaskItems(d, "Acceptance criteria", []TaskRef{{N: 1}, {Text: "tests cover IT"}, {N: 3}}, true)
	if err != nil || !changed {
		t.Fatalf("set = %v %v", changed, err)
	}
	want := "# Goal\n\n- [ ] not here\n\n## Acceptance criteria\n\n- [x] First one\n- [x] Tests  cover it\n  - [x] nested\n- [ ] Same\n- [ ] same\n\n## Outcome\n\n- [ ] later\n"
	if got := ToMarkdown(d); got != want {
		t.Errorf("markdown = %q", got)
	}
	// Already so: nothing changes.
	if changed, err := SetTaskItems(d, "Acceptance criteria", []TaskRef{{N: 1}, {N: 2}}, true); err != nil || changed {
		t.Errorf("no-op = %v %v", changed, err)
	}
	// Unknown or ambiguous: nothing changes, and the items are listed.
	var te *TaskError
	if _, err := SetTaskItems(d, "Acceptance criteria", []TaskRef{{N: 1}, {Text: "missing"}, {N: 9}}, false); !errors.As(err, &te) ||
		len(te.Unknown) != 2 || len(te.Items) != 5 || te.Items[1] != (TaskItem{N: 2, Text: "Tests cover it", Checked: true}) {
		t.Errorf("unknown = %v %+v", err, te)
	}
	if _, err := SetTaskItems(d, "Acceptance criteria", []TaskRef{{N: 1}, {Text: "same"}}, false); !errors.As(err, &te) || len(te.Ambiguous) != 1 {
		t.Errorf("ambiguous = %v", err)
	}
	if ToMarkdown(d) != want {
		t.Error("a refused tick changed the tree")
	}
	// The whole tree; a missing section.
	if changed, err := SetTaskItems(d, "", []TaskRef{{N: 1}, {Text: "later"}}, true); err != nil || !changed {
		t.Errorf("whole = %v %v", changed, err)
	}
	var se *SectionError
	if _, err := SetTaskItems(d, "Nope", []TaskRef{{N: 1}}, true); !errors.As(err, &se) {
		t.Errorf("missing section = %v", err)
	}
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
}
