package doc

import (
	"strings"
	"testing"
)

func TestCopyTree(t *testing.T) {
	const (
		src   = "01900000-0000-7000-8000-0000000000a1"
		dst   = "01900000-0000-7000-8000-0000000000a2"
		other = "01900000-0000-7000-8000-0000000000a3"
		issue = "01900000-0000-7000-8000-0000000000a4"
		file  = "01900000-0000-7000-8000-0000000000a5"
		head  = "01900000-0000-7000-8000-000000000001"
		para  = "01900000-0000-7000-8000-000000000002"
		list  = "01900000-0000-7000-8000-000000000003"
		item  = "01900000-0000-7000-8000-000000000004"
		inner = "01900000-0000-7000-8000-000000000005"
		img   = "01900000-0000-7000-8000-000000000006"
		farH  = "01900000-0000-7000-8000-000000000007"
	)
	raw := `{"schemaVersion":1,"content":[
	{"type":"heading","attrs":{"id":"` + head + `","level":2},"content":[{"type":"text","text":"Intro"}]},
	{"type":"paragraph","attrs":{"id":"` + para + `"},"content":[
		{"type":"sectionLink","attrs":{"pageId":"` + src + `","blockId":"` + head + `","text":"Intro"}},
		{"type":"text","text":" and "},
		{"type":"pageLink","attrs":{"pageId":"` + src + `","text":"this page"}},
		{"type":"text","text":" and "},
		{"type":"sectionLink","attrs":{"pageId":"` + other + `","blockId":"` + farH + `","text":"Far"}},
		{"type":"text","text":" and "},
		{"type":"pageLink","attrs":{"pageId":"` + other + `","text":"Other"}},
		{"type":"text","text":" and "},
		{"type":"issueRef","attrs":{"issueId":"` + issue + `","text":"BLD-1"}},
		{"type":"text","text":" "},
		{"type":"text","text":"here","marks":[{"type":"link","attrs":{"href":"nucleus://page/` + src + `#` + head + `"}}]}
	]},
	{"type":"bulletList","attrs":{"id":"` + list + `"},"content":[
		{"type":"listItem","attrs":{"id":"` + item + `"},"content":[
			{"type":"paragraph","attrs":{"id":"` + inner + `"},"content":[{"type":"text","text":"Nested"}]}
		]}
	]},
	{"type":"image","attrs":{"id":"` + img + `","src":"nucleus://file/` + file + `","alt":"chart"}}
	]}`
	d, err := ParseJSON([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := MarshalJSON(d)
	c := CopyTree(d, src, dst)
	if err := Validate(c); err != nil {
		t.Fatalf("copy is not a valid tree: %v", err)
	}

	// The source is untouched.
	if after, _ := MarshalJSON(d); string(after) != string(before) {
		t.Fatal("CopyTree changed its input")
	}
	// The text reads the same.
	if got, want := BlockTextsOf(c), BlockTextsOf(d); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("text = %q, want %q", got, want)
	}

	checkFreshIDs(t, d, c)
	newHead := attrString(c.Content[0], "id")

	links := c.Content[1].Content
	if a := links[0].Attrs; a["pageId"] != dst || a["blockId"] != newHead {
		t.Fatalf("self section link = %v, want page %s heading %s", a, dst, newHead)
	}
	if a := links[2].Attrs; a["pageId"] != dst {
		t.Fatalf("self page link = %v", a)
	}
	if a := links[4].Attrs; a["pageId"] != other || a["blockId"] != farH {
		t.Fatalf("other page's section link changed: %v", a)
	}
	if a := links[6].Attrs; a["pageId"] != other {
		t.Fatalf("other page link changed: %v", a)
	}
	if a := links[8].Attrs; a["issueId"] != issue {
		t.Fatalf("issue ref changed: %v", a)
	}
	// A stored link mark to the page reads back as a section link: it moves too.
	last := links[len(links)-1]
	if last.Type != TypeSectionLink || last.Attrs["pageId"] != dst || last.Attrs["blockId"] != newHead {
		t.Fatalf("self link = %+v", last)
	}
	for _, n := range links {
		if n.Attrs["pageId"] == src {
			t.Fatalf("a link still points at the template: %+v", n)
		}
	}
	if src := c.Content[3].Attrs["src"]; src != "nucleus://file/"+file {
		t.Fatalf("image src = %v", src)
	}
}

// checkFreshIDs checks that every block of c has an id of its own that d does
// not have.
func checkFreshIDs(t *testing.T, d, c *Doc) {
	t.Helper()
	seen := map[string]bool{}
	want := 0
	walkBlocks(d.Content, func(n *Node) { seen[attrString(n, "id")] = true; want++ })
	got := 0
	walkBlocks(c.Content, func(n *Node) {
		got++
		id := attrString(n, "id")
		if seen[id] || !IsBlockID(id) {
			t.Fatalf("block id %q is not fresh and unique", id)
		}
		seen[id] = true
	})
	if got != want {
		t.Fatalf("blocks = %d, want %d", got, want)
	}
}

// BlockTextsOf lists each block's text, in order.
func BlockTextsOf(d *Doc) []string {
	var out []string
	for _, b := range BlockTexts(d) {
		out = append(out, b.Text)
	}
	return out
}
