package doc

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// cleanString replaces NUL and invalid UTF-8 with U+FFFD, as CommonMark
// reads them.
func cleanString(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
}

func cleanAttrs(a map[string]any) {
	for k, v := range a {
		if s, ok := v.(string); ok {
			a[k] = cleanString(s)
		}
	}
}

func inlineCtxOf(typ string) inlineCtx {
	switch typ {
	case TypeHeading, TypeToggleSummary:
		return ctxHeading
	case TypeTableHeader, TypeTableCell:
		return ctxTable
	}
	return ctxPara
}

// canonicalize rewrites valid blocks into FromMarkdown's form.
func canonicalize(nodes []*Node) {
	for _, n := range nodes {
		cleanAttrs(n.Attrs)
		switch registry[n.Type].Content {
		case ContentInline:
			for _, c := range n.Content {
				c.Text = cleanString(c.Text)
				cleanAttrs(c.Attrs)
				for _, m := range c.Marks {
					cleanAttrs(m.Attrs)
				}
			}
			n.Content = canonicalInline(n.Content, inlineCtxOf(n.Type))
			if n.Type == TypeParagraph && isNBSPOnly(n.Content) {
				n.Content = nil // reads back as an empty paragraph
			}
		case ContentText:
			// HTML source is kept exactly, including carriage returns and NUL.
			if n.Type != TypeHTMLBlock {
				for _, c := range n.Content {
					c.Text = strings.ReplaceAll(strings.ReplaceAll(cleanString(c.Text), "\r\n", "\n"), "\r", "\n")
				}
			}
		default:
			canonicalize(n.Content)
		}
		if n.Type == TypeImage {
			n.Attrs["alt"] = singleLine(attrString(n, "alt"))
			n.Attrs["title"] = singleLine(attrString(n, "title"))
		}
	}
}

// canonicalInline is inline content as it reads back from its own
// Markdown.
//
// One pass can still move whitespace across a mark edge, which changes
// the next rendering, so it repeats until the Markdown stops changing; the
// result then reads back as itself.
func canonicalInline(in []*Node, ctx inlineCtx) []*Node {
	prev := ""
	for range 4 {
		out := readBack(in, ctx)
		md := renderInline(out, ctx)
		if md == prev {
			return out
		}
		in, prev = out, md
	}
	return in
}

func readBack(in []*Node, ctx inlineCtx) []*Node {
	// Trim line-edge whitespace first: rendered, leading spaces would read
	// as an indented code block.
	in = normalizeInline(in)
	if len(in) == 0 {
		return nil
	}
	md := renderInline(in, ctx)
	if ctx == ctxTable {
		md = "| " + md + " |\n| --- |\n"
	}
	src := []byte(md)
	root := mdParser.Parse(text.NewReader(src))
	host := root.FirstChild()
	if ctx == ctxTable {
		if t, ok := host.(*east.Table); ok && t.FirstChild() != nil {
			host = t.FirstChild().FirstChild()
		} else {
			host = nil
		}
	} else if _, ok := host.(*ast.Paragraph); !ok || host.NextSibling() != nil {
		host = nil
	}
	if host == nil {
		if strings.TrimSpace(md) == "" || ctx == ctxTable && strings.Trim(md, "| -\n") == "" {
			return nil // whitespace only: the parser reads no content
		}
		return normalizeInline(in) // unexpected: keep the text as it is
	}
	out := (&conv{src: src}).inlines(host)
	if ctx == ctxHeading {
		out = oneLine(out)
	}
	return out
}
