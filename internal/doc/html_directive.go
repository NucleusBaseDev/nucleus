package doc

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// The Markdown of an HTML block (AD-9). Its readable form is a fence, like
// that of a code block, with the HTML between the lines byte for byte:
//
//	:::html
//	<p>Hello</p>
//	:::
//
// The closing line is at least as long as the opening one, so HTML holding a
// line of colons goes between longer fences (`::::html`). A source Markdown
// cannot hold as text (a carriage return, a NUL) is one line of base64
// instead: `:::html{base64=…}` then `:::`. Both forms are read.

// MaxHTMLBlockBytes caps the HTML of one block, measured on the HTML itself.
const MaxHTMLBlockBytes = 512 << 10

const (
	// maxHTMLFence is the longest fence written; HTML needing a longer one is
	// written as base64.
	maxHTMLFence = 64
	// Inside quotes and lists CheckMarkdown can't always tell that a line is
	// HTML, and then holds it to the limits of ordinary Markdown. These keep
	// what is written there well within them, so that it can be written back.
	maxNestedHTMLDepth = 4
	maxNestedHTMLWork  = MaxMarkdownWork / 16
)

var (
	htmlOpenRe = regexp.MustCompile(`^(:{3,})html(?:\{([^}\n]*)\})?[ \t]*\r?\n?$`)
	// A line that opens a directive, whatever its fence.
	anyDirectiveRe = regexp.MustCompile(`^[ \t]*(:{3,})[A-Za-z][A-Za-z0-9-]*(?:\{[^}\n]*\})?[ \t]*\n?$`)
)

// opensHTML reads the opening line of a fenced HTML block. `:::html` with
// attributes is not one: it is a directive like the others, whose body is
// Markdown.
func opensHTML(line string) (fence int, attrs string, ok bool) {
	if !strings.HasPrefix(line, ":::") {
		return 0, "", false
	}
	m := htmlOpenRe.FindStringSubmatch(line)
	if m == nil {
		return 0, "", false
	}
	fence, attrs = len(m[1]), strings.TrimSpace(m[2])
	return fence, attrs, fence > 3 || attrs == ""
}

// htmlNode is a fenced HTML block; its lines are the HTML, never parsed.
type htmlNode struct {
	ast.BaseBlock
	fence  int
	indent int // columns before the opening fence, taken off every line
	attrs  string
	closed bool
}

var kindHTML = ast.NewNodeKind("NucleusHTML")

func (n *htmlNode) Kind() ast.NodeKind         { return kindHTML }
func (n *htmlNode) IsRaw() bool                { return true }
func (n *htmlNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

// htmlParser parses a fenced HTML block the way goldmark parses fenced code.
type htmlParser struct{}

func (htmlParser) Trigger() []byte { return []byte{':'} }

func (htmlParser) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	w, pos := util.IndentWidth(line, reader.LineOffset())
	if w > 3 || pos >= len(line) {
		return nil, parser.NoChildren
	}
	fence, attrs, ok := opensHTML(string(line[pos:]))
	if !ok {
		return nil, parser.NoChildren
	}
	reader.AdvanceToEOL()
	return &htmlNode{fence: fence, indent: w, attrs: attrs}, parser.NoChildren
}

func (htmlParser) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	n := node.(*htmlNode)
	line, segment := reader.PeekLine()
	w, pos := util.IndentWidth(line, reader.LineOffset())
	if w < 4 && pos < len(line) {
		i := pos
		for i < len(line) && line[i] == ':' {
			i++
		}
		if i-pos >= n.fence && util.IsBlank(line[i:]) {
			n.closed = true
			reader.AdvanceToEOL()
			return parser.Close
		}
	}
	pos, padding := util.IndentPositionPadding(line, reader.LineOffset(), segment.Padding, n.indent)
	if pos < 0 {
		pos, padding = max(0, util.FirstNonSpacePosition(line))-segment.Padding, 0
	}
	seg := text.NewSegmentPadding(segment.Start+pos, segment.Stop, padding)
	seg.ForceNewline = true // the end of the input as a newline
	n.Lines().Append(seg)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (htmlParser) Close(ast.Node, text.Reader, parser.Context) {}
func (htmlParser) CanInterruptParagraph() bool                 { return true }
func (htmlParser) CanAcceptIndentedLine() bool                 { return false }

// html converts a fenced HTML block. One that is never closed, or that holds
// a line opening another directive, has taken in content meant to follow it:
// that is refused rather than stored as HTML.
func (c *conv) html(n *htmlNode) []*Node {
	if !n.closed {
		c.refuse("an HTML block is not closed: end it with a line of %d colons", n.fence)
		return nil
	}
	body := c.lines(n)
	if n.attrs != "" {
		source, ok := decodeHTML(n.attrs)
		if !ok {
			c.warn("malformed_html_directive_dropped")
			return nil
		}
		if strings.TrimSpace(body) != "" {
			c.warn("directive_body_dropped")
		}
		return []*Node{htmlBlock(source)}
	}
	number := 0
	for line := range strings.Lines(body) {
		number++
		if m := anyDirectiveRe.FindStringSubmatch(line); m != nil && len(m[1]) >= n.fence {
			// The line is page content, so the message doesn't quote it.
			c.refuse("line %d of an HTML block opens another directive: close the block before that line or, when the line "+
				"is part of the HTML, open and close the block with more colons than it has", number)
			return nil
		}
	}
	return []*Node{htmlBlock(strings.TrimSuffix(body, "\n"))}
}

// refuse records why the Markdown cannot be converted; the first reason wins.
func (c *conv) refuse(format string, args ...any) {
	if c.refused == nil {
		c.refused = &ValidationError{Path: "markdown", Message: fmt.Sprintf(format, args...)}
	}
}

func htmlBlock(source string) *Node {
	n := block(TypeHTMLBlock, nil)
	if source != "" {
		n.Content = []*Node{{Type: TypeText, Text: source}}
	}
	return n
}

// decodeHTML is the HTML of a `base64=…` attribute; ok is false for anything
// else, such as bad base64 or HTML that is not UTF-8.
func decodeHTML(attrs string) (source string, ok bool) {
	data, ok := strings.CutPrefix(attrs, "base64=")
	if !ok {
		return "", false
	}
	b, err := base64.StdEncoding.Strict().DecodeString(data)
	return string(b), err == nil && utf8.Valid(b)
}

// container is where a block is rendered.
type container struct {
	depth int // quotes, lists and toggles around it
	// prefixed says one of them is a quote or list, which adds to every line.
	prefixed bool
}

func (c container) in(prefixed bool) container {
	return container{depth: c.depth + 1, prefixed: c.prefixed || prefixed}
}

// HTMLMarkdown is the Markdown of an HTML block outside quotes and lists: the
// readable form when it reads back as the same bytes, else base64.
func HTMLMarkdown(source string) string { return renderHTML(source, container{}) }

func renderHTML(source string, in container) string {
	fence, ok := readableFence(source)
	if !ok || in.prefixed && !readableNested(source, in) {
		return ":::html{base64=" + base64.StdEncoding.EncodeToString([]byte(source)) + "}\n:::"
	}
	if source != "" {
		source += "\n"
	}
	return fence + "html\n" + source + fence
}

// readableFence is the fence for source: longer than the colons starting any
// of its lines.
func readableFence(source string) (string, bool) {
	if strings.ContainsAny(source, "\r\x00") || !utf8.ValidString(source) {
		return "", false
	}
	n := 3
	for line := range strings.SplitSeq(source, "\n") {
		s := strings.TrimLeft(line, asciiSpace)
		if colons := len(s) - len(strings.TrimLeft(s, ":")); colons >= n {
			n = colons + 1
		}
	}
	return strings.Repeat(":", n), n <= maxHTMLFence
}

// readableNested reports whether source survives, and stays cheap to read,
// inside quotes and lists.
func readableNested(source string, in container) bool {
	if in.depth > maxNestedHTMLDepth || len(source) > MaxHTMLBlockBytes {
		return false
	}
	for line := range strings.SplitSeq(source, "\n") {
		if line != "" && strings.Trim(line, asciiSpace) == "" {
			return false // a list item drops the spaces of a blank line
		}
	}
	// Quote marks stand in for the containers, with room to spare.
	marks := strings.Repeat("> ", MaxNesting/2)
	work, err := MarkdownWork(indentLines(source, marks, marks))
	return err == nil && work <= maxNestedHTMLWork
}

// AddsOversizeHTML reports whether next, a stored or client tree as JSON,
// holds an HTML block over MaxHTMLBlockBytes that prev (nil for none) does
// not. One already there may stay, so that content stored before the cap can
// still be edited around it.
func AddsOversizeHTML(prev, next []byte) (bool, error) {
	if len(next) <= MaxHTMLBlockBytes {
		return false, nil // JSON is never shorter than the text it holds
	}
	added, err := oversizeHTML(next)
	if err != nil || len(added) == 0 || prev == nil {
		return len(added) > 0, err
	}
	had, err := oversizeHTML(prev)
	for source := range added {
		if !had[source] {
			return true, err
		}
	}
	return false, err
}

func oversizeHTML(tree []byte) (map[string]bool, error) {
	var d Doc
	if err := json.Unmarshal(tree, &d); err != nil {
		return nil, fmt.Errorf("reading HTML blocks: %w", err)
	}
	out := map[string]bool{}
	walkBlocks(d.Content, func(n *Node) {
		if n.Type == TypeHTMLBlock && len(n.Content) == 1 && len(n.Content[0].Text) > MaxHTMLBlockBytes {
			out[n.Content[0].Text] = true
		}
	})
	return out, nil
}
