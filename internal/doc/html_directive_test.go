package doc

import (
	"context"
	"encoding/base64"
	"errors"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

func htmlDoc(t *testing.T, source string) *Doc {
	t.Helper()
	return validDoc(t, htmlBlock(source))
}

func htmlBase64(source string) string {
	return ":::html{base64=" + base64.StdEncoding.EncodeToString([]byte(source)) + "}\n:::"
}

// nestings place a block where its lines get a prefix, or sit among others.
var nestings = map[string]func(n *Node) []*Node{
	"alone":    func(n *Node) []*Node { return []*Node{n} },
	"between":  func(n *Node) []*Node { return []*Node{para(txt("before")), n, htmlBlock("<i>"), para(txt("after"))} },
	"quote":    func(n *Node) []*Node { return []*Node{block(TypeBlockquote, nil, n, para(txt("after")))} },
	"callout":  func(n *Node) []*Node { return []*Node{block(TypeCallout, nil, n), para(txt("after"))} },
	"toggle":   func(n *Node) []*Node { return []*Node{block(TypeToggle, nil, block(TypeToggleSummary, nil), n)} },
	"bullet":   func(n *Node) []*Node { return []*Node{bullets(para(txt("item")), n, para(txt("after")))} },
	"empty li": func(n *Node) []*Node { return []*Node{bullets(para(), n)} },
	"ordered": func(n *Node) []*Node {
		return []*Node{block(TypeOrderedList, map[string]any{"start": 99}, block(TypeListItem, nil, para(txt("a"))),
			block(TypeListItem, nil, para(txt("b")), n)), para(txt("after"))}
	},
	"task": func(n *Node) []*Node {
		return []*Node{block(TypeTaskList, nil, block(TypeTaskItem, nil, para(txt("todo")), n))}
	},
	"nested lists": func(n *Node) []*Node {
		return []*Node{bullets(para(txt("a")), bullets(para(txt("b")), bullets(para(txt("c")), n)))}
	},
	"quote in list": func(n *Node) []*Node {
		return []*Node{bullets(para(txt("a")), block(TypeBlockquote, nil, n))}
	},
	"list in quote": func(n *Node) []*Node {
		return []*Node{block(TypeBlockquote, nil, bullets(para(txt("a")), n))}
	},
	"too deep to read": func(n *Node) []*Node {
		for range maxNestedHTMLDepth + 1 {
			n = block(TypeBlockquote, nil, n)
		}
		return []*Node{n}
	},
}

func bullets(item ...*Node) *Node {
	return block(TypeBulletList, nil, block(TypeListItem, nil, item...))
}

// checkHTMLRoundTrip writes source in every nesting and reads it back.
func checkHTMLRoundTrip(t *testing.T, source string) {
	t.Helper()
	for name, nest := range nestings {
		d := validDoc(t, nest(htmlBlock(source))...)
		md := ToMarkdown(d)
		back, warnings, err := ConvertWithWarnings(nil, md, nil)
		if err != nil || len(warnings) > 0 {
			t.Fatalf("%s: %q: warnings %v, error %v", name, md, warnings, err)
		}
		if got, want := stripped(t, back), stripped(t, d); got != want {
			t.Fatalf("%s: %q\n--- got\n%s\n--- want\n%s", name, md, got, want)
		}
	}
}

func TestHTMLBlockRoundTrip(t *testing.T) {
	for _, source := range []string{
		"", "\n", "\n\n", " ", "\t", "<p>one</p>", "<p>one</p>\n", "\n<p>\n\n\n</p>\n\n",
		"    <p>indented</p>\n\t<p>tab</p>\n  \t<p>both</p>\n   \n\t\n<p>end</p>  \t",
		":::", "a\n:::\nb", "  ::::  \nx", ":::::html\n:::::", ":::note\n:::", strings.Repeat(":", 5000),
		"```\ncode\n```", "~~~\n```html", "# heading\n<h2>Heading</h2>\n---\n===", "- a\n1. b\n> c\n| a |\n|---|",
		"</details>\n<details>\n<summary>x</summary>", "<!-- open", "[a]: http://x.y\n[ENG-7]", "a\r\nb\r", "nul\x00", "&amp; \\* 雪 \u00a0\u2028",
		"\v\n\f\nx", "}\n{base64=}", ":::html{base64=YQ==}\n:::",
		strings.Repeat("<li>[x](y) `_*\n", 3000), strings.Repeat(" ", 300) + "x", strings.Repeat("> ", 200),
	} {
		checkHTMLRoundTrip(t, source)
	}
}

// FuzzHTMLBlockRoundTrip builds sources from the pieces Markdown reads
// specially.
func FuzzHTMLBlockRoundTrip(f *testing.F) {
	pieces := []string{"\n", "\n", "\n", " ", "  ", "\t", ":", ":::", "::::", "html", "{", "}", "base64=", "`", "```", "~~~", "#", "-", ">",
		"1.", "<p>", "</p>", "<details>", "</details>", "<!--", "|", "=", "x", "\r", "\v", "\f", "é", "\\", "[", "]("}
	rng := rand.New(rand.NewSource(81))
	for range 1500 {
		b := make([]byte, 1+rng.Intn(14))
		_, _ = rng.Read(b) // math/rand never fails
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var b strings.Builder
		for _, x := range data[:min(len(data), 200)] {
			b.WriteString(pieces[int(x)%len(pieces)])
		}
		checkHTMLRoundTrip(t, b.String())
	})
}

func TestHTMLBlockIsReadable(t *testing.T) {
	source := "<h1>Title</h1>\n\n  <p>text</p>"
	for name, nest := range nestings {
		md := ToMarkdown(validDoc(t, nest(htmlBlock(source))...))
		if got, want := strings.Contains(md, "<p>text</p>"), name != "too deep to read"; got != want {
			t.Errorf("%s: readable = %v, want %v: %q", name, got, want, md)
		}
	}
	for source, want := range map[string]string{
		"":              ":::html\n:::",
		"<p>a</p>":      ":::html\n<p>a</p>\n:::",
		"<p>\n\t:::\n":  "::::html\n<p>\n\t:::\n\n::::",
		"a\r\nb":        htmlBase64("a\r\nb"),
		"\x00":          htmlBase64("\x00"),
		":::: a\n:::::": "::::::html\n:::: a\n:::::\n::::::",
	} {
		if got := HTMLMarkdown(source); got != want {
			t.Errorf("%q = %q, want %q", source, got, want)
		}
	}
}

func TestHTMLBlockForms(t *testing.T) {
	plain := ":::html\n<p>a</p>\n:::"
	for _, tc := range []struct {
		name, input, output string
		warnings            []string
	}{
		{"base64", htmlBase64("<p>a</p>"), plain, nil},
		{"empty braces", ":::html{ }\n<p>a</p>\n:::", plain, nil},
		{"longer fence", ":::::html\n<p>a</p>\n:::::", plain, nil},
		{"longer closing fence", ":::html\n<p>a</p>\n:::::  ", plain, nil},
		{"longer base64 fence", "::::html{base64=PHA+YTwvcD4=}\n::::", plain, nil},
		{"carriage returns", ":::html\r\n<p>a</p>\r\n:::\r\n", plain, nil},
		{"after a paragraph", "text\n:::html\n<p>a</p>\n:::\ntext", "text\n\n" + plain + "\n\ntext", nil},
		{"indented", "  :::html\n    <p>a</p>\n b\n  :::", ":::html\n  <p>a</p>\nb\n:::", nil},
		{"in a directive", ":::note\n:::html\n<p>a</p>\n:::\n:::", plain, []string{"unknown_directive_dropped"}},
		{"in code", "```\n:::html\n<p>a</p>\n:::\n```", "```\n:::html\n<p>a</p>\n:::\n```", nil},
		{"raw HTML around it", "<p>a</p>\n\n" + plain, plain, []string{"raw_html_dropped"}},
		{"base64 and a body", ":::html{base64=PHA+YTwvcD4=}\nbody\n:::", plain, []string{"directive_body_dropped"}},
		{"base64 and a body, longer fence", "::::html{base64=PHA+YTwvcD4=}\nbody\n::::", plain, []string{"directive_body_dropped"}},
		{"base64 never closed", ":::html{base64=PHA+YTwvcD4=}\n\ntext", plain + "\n\ntext", nil},
		{"unknown attribute", ":::html{title=x}\ntext\n:::", "text", []string{"malformed_html_directive_dropped"}},
		{"unknown attribute, longer fence", "::::html{title=x}\ntext\n::::\n\nafter", "after", []string{"malformed_html_directive_dropped"}},
		{"bad base64", ":::html{base64=@@}\ntext\n:::", "text", []string{"malformed_html_directive_dropped"}},
		{"base64 not UTF-8", ":::html{base64=/w==}\ntext\n:::", "text", []string{"malformed_html_directive_dropped"}},
		{"not UTF-8", ":::html\na\xff\n:::", ":::html\na\ufffd\n:::", []string{"invalid_text_replaced"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, warnings, err := ConvertWithWarnings(nil, tc.input, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSuffix(ToMarkdown(d), "\n"); got != tc.output {
				t.Errorf("output = %q, want %q", got, tc.output)
			}
			if !slices.Equal(warnings, tc.warnings) {
				t.Errorf("warnings = %v, want %v", warnings, tc.warnings)
			}
		})
	}
}

// A block that would take in the content after it is refused, never stored.
func TestHTMLBlockRefused(t *testing.T) {
	for name, md := range map[string]string{
		"never closed":            ":::html\n<p>a</p>\n\n## Next\n\ntext",
		"nothing after it":        "text\n:::html",
		"closed by a shorter one": "::::html\n<p>a</p>\n:::",
		"closed too far in":       ":::html\n<p>a</p>\n    :::",
		"quote ended":             "> :::html\n> <p>a</p>\n\n:::",
		"item ended":              "- :::html\n  <p>a</p>\n\ntext\n:::",
		"in a toggle":             "<details>\n:::html\n<p>a</p>\n</details>",
		"next directive's close":  ":::html\n<p>a</p>\n\n## Next\n\n:::attachment{id=" + testPageID + "}\n:::",
		"next block's close":      ":::html\n<p>a</p>\n\n:::html\n<p>b</p>\n:::",
		"base64, longer fence":    "::::html{base64=YQ==}\ntext",
	} {
		t.Run(name, func(t *testing.T) {
			var ve *ValidationError
			if d, err := Convert(nil, md, nil); !errors.As(err, &ve) || ve.Path != "markdown" {
				t.Errorf("converted to %v, error %v", d, err)
			}
			ctx, release, err := PrepareMarkdown(context.Background(), md)
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			if _, _, err := ConvertPreparedWithWarnings(ctx, nil, md, nil); !errors.As(err, &ve) {
				t.Errorf("prepared: error %v", err)
			}
		})
	}
}

// Headings in the HTML are not sections, and an edit elsewhere keeps the block.
func TestHTMLBlockAndSections(t *testing.T) {
	source := "# not a section\n<h2>Nor this</h2>\n\n## Rules\n:::"
	d := validDoc(t, block(TypeHeading, map[string]any{"level": 2}, txt("Page")), htmlBlock(source),
		block(TypeHeading, map[string]any{"level": 2}, txt("Rules")), para(txt("old")))
	id := attrString(d.Content[1], "id")
	if s := Sections(d); len(s) != 2 || s[0].Text != "Page" || s[1].Text != "Rules" {
		t.Fatalf("sections = %+v", s)
	}
	d, _, err := ReplaceSection(context.Background(), d, "Rules", "## Rules\n\nnew", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, blocks, err := ResolveSection(d, "Page")
	if err != nil {
		t.Fatal(err)
	}
	md := ToMarkdown(&Doc{SchemaVersion: SchemaVersion, Content: blocks})
	if md != "## Page\n\n::::html\n"+source+"\n::::\n" {
		t.Fatalf("section = %q", md)
	}
	// Part of the HTML is edited in place.
	d, warnings, err := ReplaceSection(context.Background(), d, "Page", strings.Replace(md, "Nor this", "Edited", 1), nil)
	if err != nil || len(warnings) > 0 {
		t.Fatalf("edit: %v, %v", warnings, err)
	}
	if n := d.Content[1]; attrString(n, "id") != id || n.Content[0].Text != strings.Replace(source, "Nor this", "Edited", 1) {
		t.Fatalf("edited block = %+v", n)
	}
	if len(d.Content) != 4 || d.Content[3].Content[0].Text != "new" {
		t.Fatalf("content = %s", stripped(t, d))
	}
}

func TestDirectiveTextStaysText(t *testing.T) {
	for _, s := range []string{":::html", "::::html", ":::::", "::::html{base64=}"} {
		d := validDoc(t, para(txt(s)), bullets(para(txt(s))), para(txt("a"), &Node{Type: TypeHardBreak}, txt(s)))
		assertRoundTrip(t, d)
	}
}

// Lines the parser reads as HTML have no limits but size; those it reads as
// Markdown keep theirs, whatever a fence before them looked like.
func TestCheckMarkdownHTMLBlock(t *testing.T) {
	r := strings.Repeat
	body := r("<li>[a](\n", 20000) + r("> ", 300) + "\n<details>\n" + r("[", 500) + "\n"
	unsure := "- a\n  - b\n    - c\n\n      ```\n      x\n      ```\n\n"
	for name, md := range map[string]string{
		"block":                           ":::html\n" + body + ":::\n",
		"in a toggle":                     "<details>\n\n:::html\n" + body + ":::\n\n</details>\n",
		"in a quote":                      "> :::html\n> " + r("[", 500) + "\n> :::\n",
		"in a list":                       "- a\n\n  :::html\n  " + r("[", 500) + "\n  :::\n",
		"after code the scan can't place": unsure + ":::html\n" + body + ":::\n",
	} {
		if _, err := Convert(nil, md, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	hostile := r("- ", 200) + "a"
	for name, md := range map[string]string{
		"after the block":             ":::html\n:::\n" + hostile,
		"an indented opening line":    "    :::html\n\n" + hostile,
		"the quote ended":             "> :::html\n" + hostile,
		"a new item":                  "- :::html\n" + hostile,
		"in raw HTML":                 "<div>\n:::html\n\n" + hostile,
		"in code that closes":         "- a\n\n      - ```\n\n```\n:::html\n```\n" + hostile + "\n",
		"a vertical tab on the fence": ":::html\n:::\v\n~~~\n:::\n" + hostile,
		"a form feed on the fence":    ":::html\n:::\f\n~~~\n:::\n" + hostile,
		"a vertical tab on code":      "```\n```\v\n~~~\n```\n" + hostile,
		"brackets over a form feed":   r("[", 150) + "\n\f\n" + r("[", 150),
		"in a block the scan missed":  "text\n<br>\n:::html\n\n::::html\n:::\n" + hostile,
	} {
		var ve *ValidationError
		if err := CheckMarkdown(md); !errors.As(err, &ve) {
			t.Errorf("%s: %v, want too deep", name, err)
		}
	}
}

func TestHTMLBlockParsesInLinearTime(t *testing.T) {
	if testing.Short() {
		t.Skip("measures time")
	}
	for name, md := range map[string]string{
		"lines":     ":::html\n" + strings.Repeat("\n", MaxMarkdownBytes-20) + ":::\n",
		"one line":  ":::html\n" + strings.Repeat("[<", MaxMarkdownBytes/2-20) + "\n:::\n",
		"colons":    ":::html\n" + strings.Repeat(":: ", MaxMarkdownBytes/3-20) + "\n:::\n",
		"unclosed":  strings.Repeat(":::html\n", 8000),
		"one fence": strings.Repeat(":", MaxMarkdownBytes-10) + "html",
	} {
		start := time.Now()
		_, _ = Convert(nil, md, nil) // only the time matters
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s took %v", name, d)
		}
	}
}

func TestAddsOversizeHTML(t *testing.T) {
	tree := func(sources ...string) []byte {
		d := &Doc{SchemaVersion: SchemaVersion}
		for _, s := range sources {
			d.Content = append(d.Content, block(TypeBlockquote, nil, htmlBlock(s)))
		}
		b, err := MarshalJSON(d)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	limit, over := strings.Repeat("é", MaxHTMLBlockBytes/2), strings.Repeat("a", MaxHTMLBlockBytes+1)
	for name, tc := range map[string]struct {
		prev, next []byte
		want       bool
	}{
		"at the limit":       {nil, tree(limit, limit), false},
		"over, new":          {nil, tree(over), true},
		"over, kept":         {tree(over), tree("<p>new</p>", over), false},
		"over, edited":       {tree(over), tree(over + "b"), true},
		"over, a second one": {tree(over), tree(over, over+"b"), true},
	} {
		if got, err := AddsOversizeHTML(tc.prev, tc.next); err != nil || got != tc.want {
			t.Errorf("%s = %v, %v; want %v", name, got, err, tc.want)
		}
	}
	if _, err := AddsOversizeHTML(nil, []byte(strings.Repeat("{", MaxHTMLBlockBytes+1))); err == nil {
		t.Error("a malformed tree was accepted")
	}
}
