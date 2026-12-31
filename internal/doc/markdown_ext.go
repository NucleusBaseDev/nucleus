package doc

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// goldmark extensions for the Nucleus dialect: `==highlight==`, the
// `<details>` toggle and `:::type{…}` directives.

var (
	kindHighlight = ast.NewNodeKind("NucleusHighlight")
)

type highlightNode struct{ ast.BaseInline }

func (n *highlightNode) Kind() ast.NodeKind         { return kindHighlight }
func (n *highlightNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

type highlightDelims struct{}

func (highlightDelims) IsDelimiter(b byte) bool { return b == '=' }
func (highlightDelims) CanOpenCloser(o, c *parser.Delimiter) bool {
	return o.Char == c.Char
}
func (highlightDelims) OnMatch(int) ast.Node { return &highlightNode{} }

// highlightParser parses `==text==`, the same way GFM parses `~~text~~`.
type highlightParser struct{}

func (highlightParser) Trigger() []byte { return []byte{'='} }

func (highlightParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	line, segment := block.PeekLine()
	node := parser.ScanDelimiter(line, before, 2, highlightDelims{})
	if node == nil || node.OriginalLength != 2 || before == '=' {
		return nil
	}
	node.Segment = segment.WithStop(segment.Start + node.OriginalLength)
	block.Advance(node.OriginalLength)
	pc.PushDelimiter(node)
	return node
}

// keyNode is a bare `[PREFIX-N]`: an issue reference when the key resolves,
// else that text. Canonical Markdown escapes literal brackets, so text read
// back never turns into one.
type keyNode struct {
	ast.BaseInline
	key string
}

var kindKey = ast.NewNodeKind("NucleusKey")

func (n *keyNode) Kind() ast.NodeKind         { return kindKey }
func (n *keyNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

var bareKeyRe = regexp.MustCompile(`^\[([A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})\]`)

// keyParser parses a bare `[PREFIX-N]` that is not part of a link: not
// followed by a destination or label, not another link's label, and not
// defined as a reference.
type keyParser struct{}

func (keyParser) Trigger() []byte { return []byte{'['} }

func (keyParser) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	if block.PrecendingCharacter() == ']' {
		return nil
	}
	line, _ := block.PeekLine()
	m := bareKeyRe.FindSubmatch(line)
	if m == nil {
		return nil
	}
	if rest := line[len(m[0]):]; len(rest) > 0 && (rest[0] == '(' || rest[0] == '[') {
		return nil
	}
	if _, defined := pc.Reference(util.ToLinkReference(m[1])); defined {
		return nil
	}
	block.Advance(len(m[0]))
	return &keyNode{key: string(m[1])}
}

// markerNode is one line of the dialect's block syntax: `<details>` (with
// an optional inline summary), `<summary>…</summary>`, `</details>`,
// `:::type{attrs}` or `:::`. Markers are leaves; the converter pairs an
// opening marker with its closing marker among the siblings of one
// container, so nesting follows Markdown's own container structure.
type markerNode struct {
	ast.BaseBlock
	marker       markerKind
	text         string // summary, or directive name
	attrs        string // directive attributes
	fence        int    // colons of a directive's line
	hasSummary   bool
	droppedAttrs bool
}

type markerKind int

const (
	markDetailsOpen markerKind = iota + 1
	markSummary
	markDetailsClose
	markDirectiveOpen
	markDirectiveClose
)

func (n *markerNode) Kind() ast.NodeKind         { return kindMarker }
func (n *markerNode) Dump(src []byte, level int) { ast.DumpHelper(n, src, level, nil, nil) }

var kindMarker = ast.NewNodeKind("NucleusMarker")

var (
	// Attributes on either tag (`<details open>`) are accepted and ignored.
	detailsOpenRe    = regexp.MustCompile(`(?i)^<details(?:\s[^>]*)?>[ \t]*(?:<summary(?:\s[^>]*)?>(.*)</summary>)?[ \t]*\r?\n?$`)
	summaryRe        = regexp.MustCompile(`(?i)^<summary(?:\s[^>]*)?>(.*)</summary>[ \t]*\r?\n?$`)
	detailsCloseRe   = regexp.MustCompile(`(?i)^</details>[ \t]*\r?\n?$`)
	directiveOpenRe  = regexp.MustCompile(`^:::([A-Za-z][A-Za-z0-9-]*)(?:\{([^}\n]*)\})?[ \t]*\r?\n?$`)
	directiveCloseRe = regexp.MustCompile(`^:::[ \t]*\r?\n?$`)
)

// markerParser parses marker lines. It runs before the HTML block parser,
// so the toggle is the one piece of raw HTML the dialect keeps.
type markerParser struct{}

func (markerParser) Trigger() []byte { return []byte{'<', ':'} }

func (markerParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, _ := reader.PeekLine()
	w, pos := util.IndentWidth(line, reader.LineOffset())
	if w > 3 || pos >= len(line) {
		return nil, parser.NoChildren
	}
	line = line[pos:]
	var n *markerNode
	if m := detailsOpenRe.FindSubmatch(line); m != nil {
		n = &markerNode{marker: markDetailsOpen, text: string(m[1]), hasSummary: m[1] != nil,
			droppedAttrs: tagHasAttributes(line, "details") || tagHasAttributes(line, "summary")}
	} else if m := summaryRe.FindSubmatch(line); m != nil {
		n = &markerNode{marker: markSummary, text: string(m[1]), droppedAttrs: tagHasAttributes(line, "summary")}
	} else if detailsCloseRe.Match(line) {
		n = &markerNode{marker: markDetailsClose}
	} else if m := directiveOpenRe.FindSubmatch(line); m != nil {
		n = &markerNode{marker: markDirectiveOpen, text: string(m[1]), attrs: string(m[2]), fence: 3}
	} else if directiveCloseRe.Match(line) {
		n = &markerNode{marker: markDirectiveClose, fence: 3}
	} else if n = longChoiceMarker(line, pc); n == nil {
		return nil, parser.NoChildren
	}
	trackChoice(n, pc)
	reader.AdvanceToEOL()
	return n, parser.NoChildren
}

func tagHasAttributes(line []byte, name string) bool {
	s := string(line)
	lower := strings.ToLower(s)
	start := strings.Index(lower, "<"+name)
	if start < 0 {
		return false
	}
	start += len(name) + 1
	end := strings.IndexByte(s[start:], '>')
	return end >= 0 && strings.TrimSpace(s[start:start+end]) != ""
}

func (markerParser) Continue(ast.Node, text.Reader, parser.Context) parser.State {
	return parser.Close
}

func (markerParser) Close(ast.Node, text.Reader, parser.Context) {}
func (markerParser) CanInterruptParagraph() bool                 { return true }
func (markerParser) CanAcceptIndentedLine() bool                 { return false }
