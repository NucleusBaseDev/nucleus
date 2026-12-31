package doc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// wrappers nest a case's blocks in each container type.
var wrappers = map[string]func([]*Node) *Node{
	"blockquote": func(c []*Node) *Node { return block(TypeBlockquote, nil, c...) },
	"callout":    func(c []*Node) *Node { return block(TypeCallout, map[string]any{"type": "TIP"}, c...) },
	"listItem": func(c []*Node) *Node {
		head := block(TypeParagraph, nil, &Node{Type: TypeText, Text: "item"})
		return block(TypeBulletList, nil, block(TypeListItem, nil, append([]*Node{head}, c...)...))
	},
	"orderedItem": func(c []*Node) *Node {
		head := block(TypeParagraph, nil, &Node{Type: TypeText, Text: "item"})
		return block(TypeOrderedList, map[string]any{"start": 9}, block(TypeListItem, nil, append([]*Node{head}, c...)...))
	},
	"taskItem": func(c []*Node) *Node {
		head := block(TypeParagraph, nil, &Node{Type: TypeText, Text: "task"})
		return block(TypeTaskList, nil, block(TypeTaskItem, map[string]any{"checked": true}, append([]*Node{head}, c...)...))
	},
	"toggle": func(c []*Node) *Node {
		s := block(TypeToggleSummary, nil, &Node{Type: TypeText, Text: "more"})
		return block(TypeToggle, nil, append([]*Node{s}, c...)...)
	},
}

// TestNestedCorpus checks every canonical case nested in every container.
func TestNestedCorpus(t *testing.T) {
	for _, c := range cases(t, corpusDir, ".json") {
		for name, wrap := range wrappers {
			t.Run(filepath.Base(c)+"/"+name, func(t *testing.T) {
				tree := loadTree(t, c+".json")
				tree.Content = []*Node{wrap(tree.Content)}
				AssignIDs(tree)
				if err := Validate(tree); err != nil {
					t.Fatal(err)
				}
				md := ToMarkdown(tree)
				back := fromMD(t, md)
				if g, w := stripped(t, back), stripped(t, tree); g != w {
					t.Fatalf("round trip mismatch for\n%s\n--- got\n%s\n--- want\n%s", md, g, w)
				}
				if again := ToMarkdown(back); again != md {
					t.Fatalf("not a fixed point\n--- got\n%s\n--- want\n%s", again, md)
				}
			})
		}
	}
}

func TestFromMarkdownAssignsFreshIDs(t *testing.T) {
	d := fromMD(t, "# a\n\n- b\n")
	seen := map[string]bool{}
	walkBlocks(d.Content, func(n *Node) {
		id := attrString(n, "id")
		if !IsBlockID(id) || seen[id] {
			t.Errorf("bad or repeated id %q on %s", id, n.Type)
		}
		seen[id] = true
	})
	if len(seen) != 4 {
		t.Errorf("want 4 blocks, got %d", len(seen))
	}
}

func TestDetailsClosingTagIsCaseInsensitive(t *testing.T) {
	d := fromMD(t, "<DETAILS>\n<summary>More</summary>\n\nInside\n\n</DeTaIlS>\n\nOutside\n")
	if len(d.Content) != 2 || d.Content[0].Type != TypeToggle || d.Content[1].Type != TypeParagraph {
		t.Fatalf("closing tag did not end toggle: %s", ToMarkdown(d))
	}
}

func TestParseJSONRoundTrip(t *testing.T) {
	d := fromMD(t, readFile(t, filepath.Join(corpusDir, "marks.md")))
	data, err := MarshalJSON(d)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := MarshalJSON(back)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(data) {
		t.Errorf("ParseJSON/MarshalJSON not stable:\n%s\n%s", data, again)
	}
	if !strings.HasPrefix(string(data), `{"schemaVersion":1,"content":[`) {
		t.Errorf("unexpected shape %s", data[:40])
	}
}

func TestRawHTMLNeverStored(t *testing.T) {
	d := fromMD(t, readFile(t, filepath.Join(corpusDir, "agent", "raw-html.md")))
	data, _ := MarshalJSON(d)
	for _, bad := range []string{"<script", "<b>", "<div", "javascript:"} {
		if strings.Contains(string(data), bad) {
			t.Errorf("tree holds %q: %s", bad, data)
		}
	}
}

// limitRefusal reports whether the reader refused input for what it is allowed
// to hold, rather than failing on it.
func limitRefusal(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve) && (strings.Contains(ve.Message, "HTML block") || strings.Contains(ve.Message, "choose-") || ve.Message == tooDeep().Message)
}

func FuzzFixedPoint(f *testing.F) {
	for _, dir := range []string{corpusDir, filepath.Join(corpusDir, "agent")} {
		m, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, p := range m {
			b, _ := os.ReadFile(p)
			f.Add(string(b))
		}
	}
	f.Add(strings.Repeat(">", MaxNesting) + "*") // nested too deep: a refusal
	f.Fuzz(func(t *testing.T, md string) {
		// Input over a limit, or with a broken HTML block or choice fence, is refused. Canonical
		// output never is.
		if err := CheckMarkdown(md); err != nil {
			t.Skip(err)
		}
		d, err := FromMarkdown(md, testResolver{})
		if limitRefusal(err) {
			t.Skip(err)
		}
		if err != nil {
			t.Fatalf("FromMarkdown(%q): %v", md, err)
		}
		out := ToMarkdown(d)
		if err := CheckMarkdown(out); err != nil {
			t.Fatalf("input %q: canonical output %q is over a limit: %v", md, out, err)
		}
		d2, err := FromMarkdown(out, testResolver{})
		if err != nil {
			t.Fatalf("FromMarkdown(%q): %v", out, err)
		}
		// The spec's property: canonical output is a fixed point. (The
		// first pass may still move whitespace out of a mark's edge.)
		if again := ToMarkdown(d2); again != out {
			t.Fatalf("input %q: not a fixed point\n%q\n%q", md, out, again)
		}
	})
}

// bigTree builds a document of about 10,000 words in mixed blocks.
func bigTree() *Doc {
	words := strings.Fields("the quick brown fox jumps over a lazy dog while agents read and write canonical markdown")
	sentence := func(i, n int) string {
		var b strings.Builder
		for j := 0; j < n; j++ {
			if j > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(words[(i+j)%len(words)])
		}
		return b.String()
	}
	text := func(s string, marks ...string) *Node {
		n := &Node{Type: TypeText, Text: s}
		for _, m := range marks {
			n.Marks = append(n.Marks, Mark{Type: m})
		}
		return n
	}
	d := &Doc{SchemaVersion: SchemaVersion}
	count := 0
	for i := 0; count < 10000; i++ {
		switch i % 5 {
		case 0:
			d.Content = append(d.Content, block(TypeHeading, map[string]any{"level": 2}, text(sentence(i, 5))))
			count += 5
		case 1, 2:
			d.Content = append(d.Content, block(TypeParagraph, nil,
				text(sentence(i, 20)+" "), text(sentence(i+3, 5), MarkBold), text(" "+sentence(i+7, 15)+" "),
				text("code", MarkCode), text(" "+sentence(i+1, 10))))
			count += 51
		case 3:
			var items []*Node
			for j := 0; j < 4; j++ {
				items = append(items, block(TypeListItem, nil, block(TypeParagraph, nil, text(sentence(i+j, 8)))))
			}
			d.Content = append(d.Content, block(TypeBulletList, nil, items...))
			count += 32
		case 4:
			d.Content = append(d.Content, block(TypeCodeBlock, map[string]any{"language": "go"},
				&Node{Type: TypeText, Text: fmt.Sprintf("func f%d() {\n\treturn\n}", i)}))
			count += 4
		}
	}
	AssignIDs(d)
	return d
}

func BenchmarkToMarkdown10kWords(b *testing.B) {
	d := bigTree()
	if err := Validate(d); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		_ = ToMarkdown(d)
	}
}

func BenchmarkFromMarkdown10kWords(b *testing.B) {
	md := ToMarkdown(bigTree())
	for b.Loop() {
		if _, err := FromMarkdown(md, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkReplace10kWords(b *testing.B) {
	d := bigTree()
	md := ToMarkdown(d)
	md = strings.Replace(md, "quick", "slow", 50)
	for b.Loop() {
		if _, err := Replace(d, md, nil); err != nil {
			b.Fatal(err)
		}
	}
}

// TestAdjacentMarks renders every combination of marks on three adjacent
// text nodes and checks the (validated, so canonical) tree reads back
// unchanged and its Markdown is a fixed point.
func TestAdjacentMarks(t *testing.T) {
	sets := [][]string{{}, {MarkBold}, {MarkItalic}, {MarkStrike}, {MarkHighlight}, {MarkCode}, {MarkLink},
		{MarkBold, MarkItalic}, {MarkBold, MarkStrike}, {MarkItalic, MarkCode}, {MarkStrike, MarkHighlight},
		{MarkItalic, MarkHighlight}, {MarkLink, MarkBold}}
	texts := [][]string{{"a", "(b)", "c"}, {"a", "b", "c"}, {".", "b", "!"}, {"a ", " b", " c"}, {"*", "_", "="}}
	for _, words := range texts {
		for _, x := range sets {
			for _, y := range sets {
				for _, z := range sets {
					var inl []*Node
					for k, ms := range [][]string{x, y, z} {
						n := &Node{Type: TypeText, Text: words[k]}
						for _, m := range ms {
							mk := Mark{Type: m}
							if m == MarkLink {
								mk.Attrs = map[string]any{"href": fmt.Sprintf("https://x.y/%d", k%2)}
							}
							n.Marks = append(n.Marks, mk)
						}
						inl = append(inl, n)
					}
					d := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{block(TypeParagraph, nil, normalizeInline(inl)...)}}
					AssignIDs(d)
					if err := Validate(d); err != nil {
						t.Fatal(err)
					}
					md := ToMarkdown(d)
					back := fromMD(t, md)
					if again := ToMarkdown(back); again != md {
						t.Errorf("%q %v %v %v: %q reads back as %q", words, x, y, z, md, again)
						continue
					}
					if g, w := stripped(t, back), stripped(t, d); g != w {
						t.Errorf("%q %v %v %v: %q gives a different tree\n%s", words, x, y, z, md, g)
					}
				}
			}
		}
	}
}

func TestLinkLabelCodeSpanDoesNotBecomeReferenceDefinition(t *testing.T) {
	for _, value := range []string{"]:", "before ]: after", "]: [more]"} {
		n := &Node{Type: TypeText, Text: value, Marks: []Mark{{Type: MarkLink, Attrs: map[string]any{"href": "https://x.y"}}, {Type: MarkCode}}}
		d := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{block(TypeParagraph, nil, n)}}
		AssignIDs(d)
		if err := Validate(d); err != nil {
			t.Fatal(err)
		}
		md := ToMarkdown(d)
		back := fromMD(t, md)
		if got, want := stripped(t, back), stripped(t, d); got != want {
			t.Errorf("%q => %q\ngot %s\nwant %s", value, md, got, want)
		}
		if again := ToMarkdown(back); again != md {
			t.Errorf("%q is not stable: %q", md, again)
		}
	}
}

// A toggle summary is read back as a paragraph, so it needs the same guard.
func TestLinkedCodeSpanInToggleSummaryRoundTrips(t *testing.T) {
	for _, value := range []string{"]:", "`]:", "before ]: after"} {
		n := &Node{Type: TypeText, Text: value, Marks: []Mark{{Type: MarkLink, Attrs: map[string]any{"href": "https://x.y"}}, {Type: MarkCode}}}
		d := validDoc(t, block(TypeToggle, nil, block(TypeToggleSummary, nil, n)))
		assertRoundTrip(t, d)
		if md := ToMarkdown(d); ToMarkdown(fromMD(t, md)) != md {
			t.Errorf("%q is not stable: %q", value, md)
		}
	}
}

func TestConversionWarningsOnlyForDroppedContent(t *testing.T) {
	for _, input := range []string{"A [safe link](https://example.com).", "A<br>break.", "```html\n<script>literal</script>\n```", "[]()[`]:`](https://x.y)"} {
		_, warnings, err := ConvertWithWarnings(nil, input, nil)
		if err != nil || len(warnings) != 0 {
			t.Errorf("%q: warnings %v, error %v", input, warnings, err)
		}
	}
	input := "<script>bad()</script>\n\n[bad](javascript:alert)\n\n:::attachment{id=" + NewID() + "}\n:::"
	_, warnings, err := ConvertWithWarnings(nil, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"raw_html_dropped", "unsafe_url_dropped", "unknown_attachment_dropped"} {
		if !slices.Contains(warnings, want) {
			t.Errorf("warnings %v missing %s", warnings, want)
		}
	}
}

func TestHTMLBlockLosslessAndCodeFenceCompatibility(t *testing.T) {
	for _, source := range []string{"", "<script>run()</script>\n```\n\n", "\x00\r\n雪", strings.Repeat("<div>broken ````\n", 10000)} {
		n := block(TypeHTMLBlock, nil)
		if source != "" {
			n.Content = []*Node{{Type: TypeText, Text: source}}
		}
		original := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{n}}
		AssignIDs(original)
		if err := Validate(original); err != nil {
			t.Fatal(err)
		}
		md := ToMarkdown(original)
		round, err := Replace(original, md, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(round.Content[0].Content) != 0 {
			got = round.Content[0].Content[0].Text
		}
		if got != source || round.Content[0].Type != TypeHTMLBlock || round.Content[0].Attrs["id"] != original.Content[0].Attrs["id"] {
			t.Fatalf("round trip: %#v", round.Content[0])
		}
	}
	d, err := FromMarkdown("```html\n<script>test()</script>\n```\n", nil)
	if err != nil || len(d.Content) != 1 || d.Content[0].Type != TypeCodeBlock || d.Content[0].Content[0].Text != "<script>test()</script>" {
		t.Fatalf("code fence: %#v %v", d, err)
	}
}

func TestUnknownHTMLDirectivePreservesBody(t *testing.T) {
	for _, input := range []string{":::html{title=x}\nlegacy **body**\n:::\n", ":::html{base64=@@@}\nlegacy **body**\n:::\n", ":::html{base64=/w==}\nlegacy **body**\n:::\n"} {
		d, err := FromMarkdown(input, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Content) != 1 || d.Content[0].Type != TypeParagraph || !strings.Contains(ToMarkdown(d), "legacy **body**") {
			t.Fatalf("discarded legacy body: %q => %#v", input, d.Content)
		}
	}
}

func TestLargeHTMLMarkdownLimit(t *testing.T) {
	source := strings.Repeat("a", (2<<20)-256)
	d := &Doc{SchemaVersion: SchemaVersion, Content: []*Node{block(TypeHTMLBlock, nil, txt(source))}}
	AssignIDs(d)
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	md := ToMarkdown(d)
	if len(md) <= 1<<20 {
		t.Fatal("expected expanded markdown")
	}
	got, err := Convert(d, md, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content[0].Content[0].Text != source || got.Content[0].Attrs["id"] != d.Content[0].Attrs["id"] {
		t.Fatal("large source or id changed")
	}
	if err := CheckMarkdown(strings.Repeat("a", MaxMarkdownBytes+1)); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Fatalf("limit: %v", err)
	}
}
