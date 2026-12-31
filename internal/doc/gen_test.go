package doc

import (
	"strconv"
	"strings"
	"testing"
)

func txt(s string, marks ...string) *Node {
	n := &Node{Type: TypeText, Text: s}
	for _, m := range marks {
		n.Marks = append(n.Marks, Mark{Type: m})
	}
	return n
}

func para(c ...*Node) *Node { return block(TypeParagraph, nil, c...) }

func validDoc(t *testing.T, blocks ...*Node) *Doc {
	t.Helper()
	d := &Doc{SchemaVersion: SchemaVersion, Content: blocks}
	AssignIDs(d)
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func assertRoundTrip(t *testing.T, d *Doc) {
	t.Helper()
	md := ToMarkdown(d)
	back := fromMD(t, md)
	if g, w := stripped(t, back), stripped(t, d); g != w {
		t.Errorf("round trip of %q\n--- got\n%s\n--- want\n%s", md, g, w)
	}
}

func TestValidateNormalizes(t *testing.T) {
	link := Mark{Type: MarkLink, Attrs: map[string]any{"href": "https://x.y", "title": "a   b"}}
	img := block(TypeImage, map[string]any{"src": "https://x.y/i.png", "alt": "  a   b  ", "title": " t  u "})
	ref := &Node{Type: TypePageLink, Attrs: map[string]any{"pageId": testPageID, "text": "  x   y "}}
	code := block(TypeCodeBlock, nil, txt("x\x00\r\ny\rz"))
	d := validDoc(t,
		para(txt("    indented")),
		para(txt("\tTab start")),
		para(txt("a", MarkBold), txt("b", MarkBold)),
		para(txt("trailing   ")),
		img,
		para(&Node{Type: TypeText, Text: "l", Marks: []Mark{link}}),
		para(ref),
		para(txt("a\x00b")),
		code,
	)
	want := []string{"indented", "Tab start", "ab", "trailing"}
	for i, w := range want {
		if c := d.Content[i].Content; len(c) != 1 || c[0].Text != w {
			t.Errorf("block %d: got %+v, want one text %q", i, c, w)
		}
	}
	if a, ti := attrString(img, "alt"), attrString(img, "title"); a != "a b" || ti != "t u" {
		t.Errorf("image alt %q title %q", a, ti)
	}
	if ti := attrOf(d.Content[5].Content[0].Marks[0].Attrs, "title"); ti != "a b" {
		t.Errorf("link title %q", ti)
	}
	if s := attrString(d.Content[6].Content[0], "text"); s != "x y" {
		t.Errorf("reference text %q", s)
	}
	if s := d.Content[7].Content[0].Text; s != "a�b" {
		t.Errorf("NUL text %q", s)
	}
	if s := code.Content[0].Text; s != "x�\ny\nz" {
		t.Errorf("code %q", s)
	}
	assertRoundTrip(t, d)
}

func TestFromMarkdownNilResolver(t *testing.T) {
	d, err := FromMarkdown("[a](nucleus://issue/"+testIssueID+") [ENG-7](nucleus://issue/ENG-7) [p](nucleus://page/Docs/Setup%20Guide)\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	inl := d.Content[0].Content
	if inl[0].Type != TypeIssueRef || attrString(inl[0], "issueId") != testIssueID {
		t.Errorf("literal UUID not resolved: %+v", inl[0])
	}
	for _, n := range inl[1:] {
		if n.Type == TypeText && strings.TrimSpace(n.Text) == "" {
			continue
		}
		if n.Type != TypeText || len(n.Marks) != 1 || n.Marks[0].Type != MarkLink {
			t.Errorf("want a plain link, got %+v", n)
		}
	}
}

// TestReplacePastLCSBound keeps prefix, suffix and same-gap ids when the
// middle is too large for the LCS table.
func TestReplacePastLCSBound(t *testing.T) {
	const n = 2100 // (n-1)^2 > maxLCSCells
	var old []*Node
	var md strings.Builder
	for i := 0; i < n; i++ {
		old = append(old, para(txt(strings.Repeat("w", 1+i%7)+" old "+strconv.Itoa(i))))
		if i == 0 || i == n-1 {
			md.WriteString(strings.Repeat("w", 1+i%7) + " old " + strconv.Itoa(i) + "\n\n")
		} else {
			md.WriteString("rewritten " + strconv.Itoa(i) + "\n\n")
		}
	}
	if (n-1)*(n-1) <= maxLCSCells {
		t.Fatal("case does not exceed the LCS bound")
	}
	d := validDoc(t, old...)
	got, err := Replace(d, md.String(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range d.Content {
		if g, w := attrString(got.Content[i], "id"), attrString(d.Content[i], "id"); g != w {
			t.Fatalf("block %d: id %s, want %s", i, g, w)
		}
	}
}

func TestReplaceNilOld(t *testing.T) {
	d, err := Replace(nil, "# a\n", nil)
	if err != nil || len(d.Content) != 1 {
		t.Fatalf("Replace(nil): %v %+v", err, d)
	}
}

// gen builds a valid tree from fuzz bytes.
type gen struct {
	b []byte
	i int
}

func (g *gen) next(n int) int {
	if g.i >= len(g.b) || n <= 0 {
		return 0
	}
	v := int(g.b[g.i]) % n
	g.i++
	return v
}

var genChars = []string{"a", "b", "c", " ", "  ", "*", "_", "`", "[", "]", "<", ">", "!", "=", "~", "#", "-", "|", "&amp;", ":", "@", ".", "\t", "(", ")", "\\", "1.", "http://x.y", "www.a.b", "é"}

func (g *gen) text() string {
	var b strings.Builder
	for k := 1 + g.next(6); k > 0; k-- {
		b.WriteString(genChars[g.next(len(genChars))])
	}
	return b.String()
}

var genMarks = []string{MarkBold, MarkItalic, MarkStrike, MarkHighlight, MarkCode, MarkLink}

func (g *gen) inline(oneLine bool) []*Node {
	var out []*Node
	for k := g.next(7); k > 0; k-- { // zero: an empty block
		switch g.next(8) {
		case 0:
			if !oneLine {
				out = append(out, &Node{Type: TypeHardBreak})
				continue
			}
			fallthrough
		case 1:
			out = append(out, &Node{Type: TypeIssueRef, Attrs: map[string]any{"issueId": testIssueID, "text": g.text()}})
		default:
			n := txt(g.text())
			for _, m := range genMarks {
				if g.next(3) == 0 {
					mk := Mark{Type: m}
					if m == MarkLink {
						mk.Attrs = map[string]any{"href": []string{"https://x.y", "https://x.y/(a)", "", "#f"}[g.next(4)], "title": []string{"", "t", "a|b"}[g.next(3)]}
					}
					n.Marks = append(n.Marks, mk)
				}
			}
			out = append(out, n)
		}
	}
	return out
}

func (g *gen) blocks(depth int) []*Node {
	var out []*Node
	for k := g.next(5); k > 0; k-- { // zero: an empty container or item
		out = append(out, g.block(depth))
	}
	return out
}

func (g *gen) taskList(depth int) *Node {
	kind := []string{ChoiceNone, ChoiceAny, ChoiceOne}[g.next(3)]
	var items []*Node
	for k := 1 + g.next(3); k > 0; k-- {
		checked := g.next(2) == 0 && (kind != ChoiceOne || len(items) == 0)
		items = append(items, block(TypeTaskItem, map[string]any{"checked": checked},
			append([]*Node{para(g.inline(false)...)}, g.blocks(depth+2)...)...))
	}
	return block(TypeTaskList, map[string]any{"choice": kind}, items...)
}

func (g *gen) block(depth int) *Node {
	kind := g.next(14)
	if depth >= 3 && kind < 6 {
		kind += 6
	}
	switch kind {
	case 0:
		var items []*Node
		for k := 1 + g.next(3); k > 0; k-- {
			items = append(items, block(TypeListItem, nil, append([]*Node{para(g.inline(false)...)}, g.blocks(depth+1)...)...))
		}
		return block([]string{TypeBulletList, TypeOrderedList}[g.next(2)], nil, items...)
	case 1:
		return g.taskList(depth)
	case 2:
		return block(TypeBlockquote, nil, g.blocks(depth+1)...)
	case 3:
		return block(TypeCallout, map[string]any{"type": CalloutTypes[g.next(5)]}, g.blocks(depth+1)...)
	case 4:
		return block(TypeToggle, nil, append([]*Node{block(TypeToggleSummary, nil, g.inline(true)...)}, g.blocks(depth+1)...)...)
	case 5:
		rows := 1 + g.next(3)
		cols := 1 + g.next(3)
		var rs []*Node
		for r := 0; r < rows; r++ {
			var cs []*Node
			for c := 0; c < cols; c++ {
				typ := TypeTableCell
				if r == 0 {
					typ = TypeTableHeader
				}
				cs = append(cs, block(typ, nil, g.inline(false)...))
			}
			rs = append(rs, block(TypeTableRow, nil, cs...))
		}
		return block(TypeTable, nil, rs...)
	case 6:
		return block(TypeHeading, map[string]any{"level": 1 + g.next(6)}, g.inline(true)...)
	case 7, 12:
		return g.source(kind == 12)
	case 8:
		return block(TypeHorizontalRule, nil)
	case 9:
		return block(TypeImage, map[string]any{"src": "https://x.y/i.png", "alt": g.text(), "title": []string{"", "t"}[g.next(2)]})
	case 10:
		return block(TypeVideoEmbed, map[string]any{"url": "https://youtu.be/abc_12"})
	case 11:
		return block(TypeAttachment, map[string]any{"fileId": testPageID})
	}
	return para(g.inline(false)...)
}

// source is a code or HTML block, whose text is kept as it is.
func (g *gen) source(html bool) *Node {
	if html {
		return htmlBlock([]string{"<p>a</p>", "", "\n:::\n", "    a\n\tb\n", "a\r\n"}[g.next(5)])
	}
	code := []string{"x", "a\tb  \n\n``` y", "", "line\r\nnext\n", "````"}[g.next(5)]
	var c []*Node
	if code != "" {
		c = []*Node{txt(code)}
	}
	return block(TypeCodeBlock, map[string]any{"language": []string{"", "go", "c++"}[g.next(3)]}, c...)
}

func FuzzTreeRoundTrip(f *testing.F) {
	for _, s := range []string{"", "\x00\x01\x02", "\x05\x05\x05\x05\x05", "\x0d\x01\x02\x03\x04\x05\x06\x07", "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		g := &gen{b: data}
		d := &Doc{SchemaVersion: SchemaVersion, Content: g.blocks(0)}
		AssignIDs(d)
		if err := Validate(d); err != nil {
			return
		}
		assertRoundTrip(t, d)
	})
}

func FuzzParseJSON(f *testing.F) {
	for _, c := range []string{`{"schemaVersion":1,"content":[]}`, `{"schemaVersion":1,"content":[{"type":"paragraph"}]}`, `[]`, `{}`} {
		f.Add([]byte(c))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := ParseJSON(data)
		if err != nil {
			return
		}
		out, err := MarshalJSON(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseJSON(out); err != nil {
			t.Fatalf("re-parse of %s: %v", out, err)
		}
	})
}

// TestReplaceDroppedRefLeavesEmptyItem: an item that held only an unknown
// attachment becomes an empty item (one empty paragraph), which still
// round-trips.
func TestReplaceDroppedRefLeavesEmptyItem(t *testing.T) {
	md := "- :::attachment{id=" + testIssueID + "}\n  :::\n- b\n"
	got, err := Replace(nil, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	if items := got.Content[0].Content; len(items) != 2 || len(items[0].Content) != 1 ||
		items[0].Content[0].Type != TypeParagraph || len(items[0].Content[0].Content) != 0 {
		t.Fatalf("want an empty first item, got %s", stripped(t, got))
	}
	assertRoundTrip(t, got)
}
