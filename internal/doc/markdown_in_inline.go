package doc

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var (
	brRe = regexp.MustCompile(`(?i)^<br\s*/?>$`)
	// Raw-text elements: their content is code or styling, not prose.
	rawOpenRe  = regexp.MustCompile(`(?i)^<(script|style|textarea|title|iframe|noscript|xmp|noembed|noframes)(?:\s[^>]*)?>$`)
	rawCloseRe = regexp.MustCompile(`(?i)^</([a-z]+)\s*>$`)
)

// parsedInline is a fragment of Markdown with its AST.
type parsedInline struct {
	src  []byte
	root ast.Node
}

// summaryParseHook is nil in production; tests use it to observe summary parsing.
var summaryParseHook func()

func parseInlineMarkdown(s string) *parsedInline {
	if summaryParseHook != nil {
		summaryParseHook()
	}
	src := []byte(s)
	return &parsedInline{src: src, root: mdParser.Parse(text.NewReader(src))}
}

// inlineMarkdown parses a fragment such as a toggle summary as inline
// content. A fragment that reads as anything but one paragraph (`- a`,
// `# a`) is kept as its literal text.
func (c *conv) inlineMarkdown(s string) []*Node {
	parsed := c.summaries[s]
	if parsed == nil {
		parsed = parseInlineMarkdown(s)
	}
	if p, ok := parsed.root.FirstChild().(*ast.Paragraph); ok && p.NextSibling() == nil {
		return (&conv{src: parsed.src, r: c.r, literalKeys: c.literalKeys, warnings: c.warnings,
			self: c.self, pending: c.pending}).inlines(p)
	}
	return normalizeInline(appendText(nil, singleLine(s), nil))
}

func (c *conv) oneLine(in []*Node) []*Node {
	for _, n := range in {
		if n.Type == TypeHardBreak {
			c.warn("hard_break_dropped")
			break
		}
	}
	return oneLine(in)
}

func (c *conv) inlines(parent ast.Node) []*Node {
	var out []*Node
	c.walkInline(parent, nil, &out)
	if len(out) > 0 && (out[0].Type == TypeHardBreak || out[len(out)-1].Type == TypeHardBreak) {
		c.warn("hard_break_dropped")
	}
	return normalizeInline(out)
}

func (c *conv) walkInline(parent ast.Node, ms []Mark, out *[]*Node) {
	skip := "" // a raw-text element whose content is being dropped
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		if skip != "" {
			if c.closesRaw(n, skip) {
				skip = ""
			}
			continue
		}
		switch n := n.(type) {
		case *ast.Text:
			*out = appendText(*out, unescape(n.Segment.Value(c.src)), ms)
			switch {
			case n.HardLineBreak():
				*out = append(*out, &Node{Type: TypeHardBreak})
			case n.SoftLineBreak():
				*out = appendText(*out, " ", ms)
			}
		case *ast.String:
			*out = appendText(*out, string(n.Value), ms)
		case *ast.CodeSpan:
			*out = appendText(*out, c.codeText(n), withMark(ms, Mark{Type: MarkCode}))
		case *ast.Emphasis:
			m := MarkItalic
			if n.Level >= 2 {
				m = MarkBold
			}
			c.walkInline(n, withMark(ms, Mark{Type: m}), out)
		case *east.Strikethrough:
			c.walkInline(n, withMark(ms, Mark{Type: MarkStrike}), out)
		case *highlightNode:
			c.walkInline(n, withMark(ms, Mark{Type: MarkHighlight}), out)
		case *ast.Link:
			c.link(unescape(n.Destination), singleLine(unescape(n.Title)), n, ms, out)
		case *ast.AutoLink:
			c.autoLink(n, ms, out)
		case *ast.Image:
			c.inlineImage(n, ms, out)
		case *keyNode:
			c.key(n, ms, out)
		case *ast.RawHTML:
			skip = c.inlineHTML(n, out)
		case *east.TaskCheckBox:
			// Handled by the list.
			if !c.taskCheckboxHandled {
				c.warn("task_checkbox_dropped")
			}
		default:
			c.walkInline(n, ms, out)
		}
	}
}

// closesRaw reports whether n closes the raw-text element name.
func (c *conv) closesRaw(n ast.Node, name string) bool {
	h, ok := n.(*ast.RawHTML)
	if !ok {
		return false
	}
	m := rawCloseRe.FindSubmatch(rawHTML(h, c.src))
	return m != nil && strings.EqualFold(string(m[1]), name)
}

// inlineHTML converts `<br>` and drops any other raw HTML. skip is the
// raw-text element n opens, whose content is dropped too; "" for none.
func (c *conv) inlineHTML(n *ast.RawHTML, out *[]*Node) (skip string) {
	raw := rawHTML(n, c.src)
	if brRe.Match(raw) {
		*out = append(*out, &Node{Type: TypeHardBreak})
		return ""
	}
	c.warn("raw_html_dropped")
	if m := rawOpenRe.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

func (c *conv) autoLink(n *ast.AutoLink, ms []Mark, out *[]*Node) {
	label := string(n.Label(c.src))
	href := string(n.URL(c.src))
	if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(href), "mailto:") {
		href = "mailto:" + href
	}
	if label == href && strings.HasPrefix(href, "nucleus://") {
		// <nucleus://issue/ENG-7> shows its key, and a page link
		// its decoded last path segment, not the URL.
		label, _, _ = strings.Cut(label, "#")
		if dec, err := url.PathUnescape(label); err == nil {
			label = dec
		}
		if i := strings.LastIndexByte(label, '/'); i >= 0 {
			label = label[i+1:]
		}
	}
	c.labelledLink(href, label, ms, out)
}

// inlineImage converts an image inside text. Images are blocks, so it becomes
// a link to its source, labelled with its alt text.
func (c *conv) inlineImage(n *ast.Image, ms []Mark, out *[]*Node) {
	c.warn("inline_image_converted")
	src := unescape(n.Destination)
	label := c.plain(n)
	if label == "" {
		label = src
	}
	c.labelledLink(src, label, ms, out)
}

// labelledLink appends the reference or link href makes, or just its label
// when href cannot be kept.
func (c *conv) labelledLink(href, label string, ms []Mark, out *[]*Node) {
	if ref := c.reference(href, label, ""); ref != nil {
		ref.Marks = refMarks(ms)
		*out = append(*out, ref)
	} else if safeURL(href) && href != "" {
		c.unresolved(href)
		*out = appendText(*out, label, withMark(ms, linkMark(href, "")))
	} else {
		c.warn("unsafe_url_dropped")
		*out = appendText(*out, label, ms)
	}
}

// key converts a bare `[KEY]`: a reference when the key resolves, else text.
func (c *conv) key(n *keyNode, ms []Mark, out *[]*Node) {
	if !c.literalKeys {
		if ref := c.reference("nucleus://issue/"+n.key, n.key, ""); ref != nil {
			ref.Marks = refMarks(ms)
			*out = append(*out, ref)
			return
		}
	}
	*out = appendText(*out, "["+n.key+"]", ms)
}

func rawHTML(n *ast.RawHTML, src []byte) []byte {
	var raw []byte
	for i := 0; i < n.Segments.Len(); i++ {
		s := n.Segments.At(i)
		raw = append(raw, s.Value(src)...)
	}
	return bytes.TrimSpace(raw)
}

// plain is the text of an inline subtree without marks, on one line.
func (c *conv) plain(n ast.Node) string {
	var out []*Node
	c.literally(func() { c.walkInline(n, nil, &out) })
	var b strings.Builder
	for _, x := range out {
		switch x.Type {
		case TypeText:
			b.WriteString(x.Text)
		case TypeHardBreak:
			b.WriteString(" ")
		default:
			b.WriteString(attrString(x, "text"))
		}
	}
	return singleLine(b.String())
}

func (c *conv) codeText(n *ast.CodeSpan) string {
	var b strings.Builder
	for x := n.FirstChild(); x != nil; x = x.NextSibling() {
		switch t := x.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(c.src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		}
	}
	return b.String()
}
