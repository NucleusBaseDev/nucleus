package doc

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Resolver resolves the human targets an agent may write, such as
// `nucleus://issue/ENG-7` or `nucleus://page/Docs/Setup`, to ids. The
// caller supplies it; doc does no lookups of its own. A target it cannot
// resolve stays a plain link.
type Resolver interface {
	// ResolveIssue maps an issue key (PREFIX-N) to the issue id.
	ResolveIssue(key string) (id string, ok bool)
	// ResolvePage maps a page path (slash-separated, URL-decoded) to the
	// page id.
	ResolvePage(path string) (id string, ok bool)
}

// SectionResolver is implemented by a Resolver that can also resolve a
// section link by heading, such as `nucleus://page/Ops/Runbook#Deploy`: it
// maps a heading reference (block id, text or path, AD-31) on the page with
// the id to the heading's block id. Without it, only a fragment that is
// already a block id makes a section link.
type SectionResolver interface {
	ResolveSection(pageID, ref string) (blockID string, ok bool)
}

// FileResolver is implemented by a Resolver that knows uploaded files
// (AD-20): an attachment directive whose file is not already in the old
// tree is kept when KnownFile reports the file exists in the organization
// and the writer can read the item it belongs to. Without it, such a
// directive is dropped.
type FileResolver interface {
	KnownFile(id string) bool
}

// SelfResolver is implemented by a Resolver converting a page's own
// content: SelfPage is that page's id. A same-page link (`[x](#Rules)`), or a
// section link to the page itself, then resolves against the page's new
// tree, after conversion. Without it, such a link stays a plain link.
type SelfResolver interface {
	SelfPage() string
}

// WarnUnresolvedLink prefixes the warning for a page, section or issue link
// that resolved to nothing and stays a plain link; the link's href follows.
const WarnUnresolvedLink = "unresolved_link:"

// pendingLink is a same-page section link waiting for the final tree: its
// node holds a placeholder block id until then.
type pendingLink struct {
	ref, href, title string
}

var mdParser = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(
		parser.WithBlockParsers(
			util.Prioritized(markerParser{}, 850),
		),
		parser.WithInlineParsers(
			util.Prioritized(highlightParser{}, 500),
			// Before the link parser (200), which takes every other `[`.
			util.Prioritized(keyParser{}, 150),
		),
	),
).Parser()

// FromMarkdown parses Markdown (canonical or not) into a tree with fresh
// block ids. Raw HTML is dropped, apart from `<br>` (a hard break) and the
// `<details>` toggle. Explicit nucleus:// issue and page links, and a bare
// `[PREFIX-N]` whose key resolves, become inline references, resolving keys
// and paths through r (which may be nil). An unresolved target stays a plain
// link or plain text.
func FromMarkdown(md string, r Resolver) (*Doc, error) {
	d, _, err := FromMarkdownWithWarnings(md, r)
	return d, err
}

// FromMarkdownWithWarnings reports content or formatting discarded by conversion.
func FromMarkdownWithWarnings(md string, r Resolver) (*Doc, []string, error) {
	d, warnings, pending, err := prepareMarkdown(md).convert(r)
	if err != nil {
		return nil, nil, err
	}
	if err := resolvePending(d, pending, &warnings); err != nil {
		return nil, nil, err
	}
	return d, warnings, nil
}

// parsedMarkdown keeps the source bytes used by Goldmark together with its AST.
type parsedMarkdown struct {
	src                 []byte
	root                ast.Node
	replacedInvalidText bool
	summaries           map[string]*parsedInline
}

// mainParseHook is nil in production; tests use it to observe all main parses.
var mainParseHook func()

func prepareMarkdown(md string) *parsedMarkdown {
	if mainParseHook != nil {
		mainParseHook()
	}
	replacedInvalidText := !utf8.ValidString(md) || strings.ContainsRune(md, '\x00')
	// CommonMark reads NUL and invalid UTF-8 as U+FFFD; do it up front so
	// the tree holds only valid text.
	md = strings.ReplaceAll(strings.ToValidUTF8(md, "\uFFFD"), "\x00", "\uFFFD")
	md = strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n")
	src := []byte(md)
	root := mdParser.Parse(text.NewReader(src))
	return &parsedMarkdown{src: src, root: root, replacedInvalidText: replacedInvalidText}
}

// convert returns the tree with its same-page links still pending:
// resolvePending finishes them against the final tree.
func (p *parsedMarkdown) convert(r Resolver) (*Doc, []string, map[string]pendingLink, error) {
	warnings := []string{}
	c := &conv{src: p.src, r: r, warnings: &warnings, summaries: p.summaries}
	if s, ok := r.(SelfResolver); ok && r != nil {
		if c.self = strings.ToLower(s.SelfPage()); isCanonicalUUID(c.self) {
			c.pending = map[string]pendingLink{}
		} else {
			c.self = ""
		}
	}
	if p.replacedInvalidText {
		c.warn("invalid_text_replaced")
	}
	d := &Doc{SchemaVersion: SchemaVersion, Content: c.blocks(p.root)}
	if c.tooDeep {
		return nil, nil, nil, tooDeep()
	}
	if d.Content == nil {
		d.Content = []*Node{}
	}
	AssignIDs(d)
	if err := Validate(d); err != nil {
		return nil, nil, nil, err
	}
	return d, warnings, c.pending, nil
}

// resolvePending points each pending same-page link of d at the heading its
// reference names in d, or turns it back into a plain link with a warning.
func resolvePending(d *Doc, pending map[string]pendingLink, warnings *[]string) error {
	if len(pending) == 0 {
		return nil
	}
	c := &conv{warnings: warnings}
	var fallback bool
	var walk func(nodes []*Node) []*Node
	walk = func(nodes []*Node) []*Node {
		for i, n := range nodes {
			if n.Type != TypeSectionLink {
				if len(n.Content) > 0 {
					n.Content = walk(n.Content)
				}
				continue
			}
			p, ok := pending[attrString(n, "blockId")]
			if !ok {
				continue
			}
			if s, err := resolveSection(d, p.ref); err == nil {
				n.Attrs["blockId"] = s.ID
				continue
			}
			c.warn(WarnUnresolvedLink + p.href)
			label := attrString(n, "text")
			if label == "" {
				label = p.href
			}
			nodes[i] = &Node{Type: TypeText, Text: label, Marks: withMark(n.Marks, linkMark(p.href, p.title))}
			fallback = true
		}
		return nodes
	}
	d.Content = walk(d.Content)
	if fallback {
		return Validate(d)
	}
	return nil
}

type conv struct {
	src []byte
	r   Resolver
	// Prepared syntax contains no resolved references or converted nodes.
	summaries map[string]*parsedInline
	// literalKeys keeps a bare `[KEY]` as text: inside a link, and in text
	// that cannot hold a reference (an image's alt text).
	literalKeys bool
	// depth counts nested quotes, lists, toggles and directives; tooDeep
	// records that it passed MaxNesting, where conversion stops descending.
	depth               int
	tooDeep             bool
	warnings            *[]string
	taskCheckboxHandled bool
	// self is the id of the page being converted ("" when not a page, or
	// unknown); pending holds its same-page links by placeholder block id.
	self    string
	pending map[string]pendingLink
}

func (c *conv) warn(code string) {
	if c.warnings != nil && !slices.Contains(*c.warnings, code) {
		*c.warnings = append(*c.warnings, code)
	}
}

func block(typ string, attrs map[string]any, content ...*Node) *Node {
	if attrs == nil {
		attrs = map[string]any{}
	}
	return &Node{Type: typ, Attrs: attrs, Content: content}
}

func (c *conv) blocks(parent ast.Node) []*Node {
	var nodes []ast.Node
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		nodes = append(nodes, n)
	}
	return c.blockList(nodes)
}

// closing returns the index of the marker closing the one before nodes[0],
// or len(nodes) when it is never closed.
func closing(nodes []ast.Node, open, close markerKind) int {
	depth := 0
	for k, n := range nodes {
		m, ok := n.(*markerNode)
		switch {
		case !ok:
		case m.marker == open:
			depth++
		case m.marker == close && depth == 0:
			return k
		case m.marker == close:
			depth--
		}
	}
	return len(nodes)
}

// blockList converts sibling blocks, pairing toggle and directive markers.
// Stray summary and closing markers are dropped.
func (c *conv) blockList(nodes []ast.Node) []*Node {
	var out []*Node
	for i := 0; i < len(nodes); i++ {
		m, ok := nodes[i].(*markerNode)
		if !ok {
			out = append(out, c.block(nodes[i])...)
			continue
		}
		switch m.marker {
		case markDetailsOpen:
			if m.droppedAttrs {
				c.warn("html_attributes_dropped")
			}
			summary, j := m.text, i+1
			if s, ok := at(nodes, j).(*markerNode); !m.hasSummary && ok && s.marker == markSummary {
				if s.droppedAttrs {
					c.warn("html_attributes_dropped")
				}
				summary, j = s.text, j+1
			}
			k := j + closing(nodes[j:], markDetailsOpen, markDetailsClose)
			head := block(TypeToggleSummary, nil, c.oneLine(c.inlineMarkdown(summary))...)
			out = append(out, block(TypeToggle, nil, append([]*Node{head}, c.nested(nodes[j:k])...)...))
			i = k
		case markDirectiveOpen:
			k := i + 1 + closing(nodes[i+1:], markDirectiveOpen, markDirectiveClose)
			if k == len(nodes) {
				// Unclosed: the directive is its own line only, and the
				// rest of the document parses as usual.
				out = append(out, c.directive(m, nil)...)
				continue
			}
			out = append(out, c.directive(m, nodes[i+1:k])...)
			i = k
		case markSummary, markDetailsClose, markDirectiveClose:
			c.warn("stray_marker_dropped")
		}
	}
	return out
}

func siblingsAfter(n ast.Node) []ast.Node {
	var out []ast.Node
	for s := n.NextSibling(); s != nil; s = s.NextSibling() {
		out = append(out, s)
	}
	return out
}

func at(nodes []ast.Node, i int) ast.Node {
	if i < len(nodes) {
		return nodes[i]
	}
	return nil
}

// nested converts the body of a toggle or directive, one level deeper.
func (c *conv) nested(nodes []ast.Node) []*Node {
	return c.deeper(func() []*Node { return c.blockList(nodes) })
}

// deeper runs convert one level of nesting down; past MaxNesting it converts
// nothing.
func (c *conv) deeper(convert func() []*Node) []*Node {
	if c.depth >= MaxNesting {
		c.tooDeep = true
		return nil
	}
	c.depth++
	defer func() { c.depth-- }()
	return convert()
}

// directive converts `:::type{attrs}` and its body. An attachment keeps
// only its file id (the body is the read-only preview); an unknown
// directive keeps its body.
func (c *conv) directive(m *markerNode, body []ast.Node) []*Node {
	if m.text == "html" {
		if !strings.HasPrefix(m.attrs, "base64=") {
			c.warn("malformed_html_directive_dropped")
			return c.nested(body)
		}
		source, err := base64.StdEncoding.Strict().DecodeString(strings.TrimPrefix(m.attrs, "base64="))
		if err != nil || !utf8.Valid(source) {
			c.warn("malformed_html_directive_dropped")
			return c.nested(body)
		}
		if len(body) > 0 {
			c.warn("directive_body_dropped")
		}
		n := block(TypeHTMLBlock, nil)
		if len(source) > 0 {
			n.Content = []*Node{{Type: TypeText, Text: string(source)}}
		}
		return []*Node{n}
	}
	if m.text != TypeAttachment {
		c.warn("unknown_directive_dropped")
		return c.nested(body)
	}
	a := dirAttrRe.FindStringSubmatch(m.attrs)
	if a == nil {
		c.warn("unknown_attachment_dropped")
		return nil
	}
	id := strings.ToLower(a[1] + a[2] + a[3])
	if !isCanonicalUUID(id) {
		c.warn("unknown_attachment_dropped")
		return nil
	}
	match := dirAttrRe.FindStringIndex(m.attrs)
	if strings.TrimSpace(m.attrs[:match[0]]) != "" || strings.TrimSpace(m.attrs[match[1]:]) != "" {
		c.warn("attachment_attributes_dropped")
	}
	if !c.canonicalAttachmentPreview(body, id) {
		c.warn("directive_body_dropped")
	}
	return []*Node{block(TypeAttachment, map[string]any{"fileId": id})}
}

// An attachment's canonical body is a generated read-only projection, not
// user-authored attachment content. Any different body is discarded.
func (c *conv) canonicalAttachmentPreview(body []ast.Node, id string) bool {
	if len(body) == 0 {
		return true
	}
	if len(body) != 1 {
		return false
	}
	if _, ok := body[0].(*ast.Paragraph); !ok {
		return false
	}
	preview := strings.TrimSpace(c.lines(body[0]))
	value, ok := strings.CutPrefix(preview, "[attachment](nucleus://file/")
	if !ok {
		return false
	}
	value, ok = strings.CutSuffix(value, ") (read-only)")
	return ok && strings.EqualFold(value, id)
}

func (c *conv) lines(n ast.Node) string {
	var b bytes.Buffer
	ls := n.Lines()
	for i := 0; i < ls.Len(); i++ {
		s := ls.At(i)
		b.Write(s.Value(c.src))
	}
	return b.String()
}

var (
	alertRe = regexp.MustCompile(`(?i)^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$`)
	brRe    = regexp.MustCompile(`(?i)^<br\s*/?>$`)
	// Raw-text elements: their content is code or styling, not prose.
	rawOpenRe  = regexp.MustCompile(`(?i)^<(script|style|textarea|title|iframe|noscript|xmp|noembed|noframes)(?:\s[^>]*)?>$`)
	rawCloseRe = regexp.MustCompile(`(?i)^</([a-z]+)\s*>$`)
	dirAttrRe  = regexp.MustCompile(`(?:^|\s)id=(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

func (c *conv) block(n ast.Node) []*Node {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		return c.paragraph(n)
	case *ast.Heading:
		return []*Node{block(TypeHeading, map[string]any{"level": n.Level}, c.oneLine(c.inlines(n))...)}
	case *ast.ThematicBreak:
		return []*Node{block(TypeHorizontalRule, nil)}
	case *ast.FencedCodeBlock:
		lang := ""
		if n.Info != nil {
			info := unescape(n.Info.Segment.Value(c.src))
			if f := strings.Fields(info); len(f) > 0 {
				if languageRe.MatchString(f[0]) {
					lang = f[0]
					if len(f) > 1 {
						c.warn("code_info_dropped")
					}
				} else {
					c.warn("code_info_dropped")
				}
			}
		}
		return []*Node{codeBlock(lang, c.lines(n))}
	case *ast.CodeBlock:
		return []*Node{codeBlock("", c.lines(n))}
	case *ast.Blockquote:
		return c.deeper(func() []*Node { return []*Node{c.blockquote(n)} })
	case *ast.List:
		return c.deeper(func() []*Node { return c.list(n) })
	case *east.Table:
		return []*Node{c.table(n)}
	case *ast.HTMLBlock:
		c.warn("raw_html_dropped")
		return nil // raw HTML is never kept
	}
	return c.blocks(n)
}

func codeBlock(lang, code string) *Node {
	code = strings.TrimSuffix(code, "\n")
	n := block(TypeCodeBlock, map[string]any{"language": lang})
	if code != "" {
		n.Content = []*Node{{Type: TypeText, Text: code}}
	}
	return n
}

// paragraph converts a paragraph, which may instead be a lone image or a
// lone video URL.
func (c *conv) paragraph(n ast.Node) []*Node {
	if raw := strings.TrimSpace(c.lines(n)); IsVideoURL(raw) {
		return []*Node{block(TypeVideoEmbed, map[string]any{"url": raw})}
	}
	if img := loneImage(n, c.src); img != nil {
		src := unescape(img.Destination)
		if !safeURL(src) || src == "" {
			c.warn("unsafe_url_dropped")
			return nil
		}
		return []*Node{block(TypeImage, map[string]any{
			"src":   src,
			"alt":   c.plain(img),
			"title": singleLine(unescape(img.Title)),
		})}
	}
	return paragraphOf(c.inlines(n))
}

// paragraphOf makes a paragraph of inline content: none for no content,
// and an empty paragraph for a lone no-break space (how ToMarkdown writes
// one).
func paragraphOf(inl []*Node) []*Node {
	if len(inl) == 0 {
		return nil
	}
	if isNBSPOnly(inl) {
		inl = nil
	}
	return []*Node{block(TypeParagraph, nil, inl...)}
}

func isNBSPOnly(inl []*Node) bool {
	return len(inl) == 1 && inl[0].Type == TypeText && inl[0].Text == "\u00a0" && len(inl[0].Marks) == 0
}

// itemContent is a list item's blocks. Like ProseMirror's listItem, an
// item starts with a paragraph, so an empty item or one starting with
// another block gets an empty paragraph first.
func itemContent(content []*Node) []*Node {
	if len(content) == 0 || content[0].Type != TypeParagraph {
		return append([]*Node{block(TypeParagraph, nil)}, content...)
	}
	return content
}

func loneImage(p ast.Node, src []byte) *ast.Image {
	var img *ast.Image
	for n := p.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Image:
			if img != nil {
				return nil
			}
			img = n
		case *ast.Text:
			if len(bytes.TrimSpace(n.Segment.Value(src))) > 0 {
				return nil
			}
		default:
			return nil
		}
	}
	return img
}

func (c *conv) blockquote(n *ast.Blockquote) *Node {
	first, ok := n.FirstChild().(*ast.Paragraph)
	if ok && first.Lines().Len() > 0 {
		seg := first.Lines().At(0)
		line := seg.Value(c.src)
		if m := alertRe.FindSubmatch(line); m != nil {
			inl := c.inlines(first)
			if len(inl) > 0 && inl[0].Type == TypeText {
				rest := inl[0].Text
				if i := strings.IndexByte(rest, ']'); i >= 0 {
					rest = strings.TrimLeft(rest[i+1:], " \t")
				}
				if rest == "" {
					inl = inl[1:]
				} else {
					inl[0].Text = rest
				}
			}
			for len(inl) > 0 && inl[0].Type == TypeHardBreak {
				inl = inl[1:]
			}
			content := append(paragraphOf(inl), c.blockList(siblingsAfter(first))...)
			return block(TypeCallout, map[string]any{"type": strings.ToUpper(string(m[1]))}, content...)
		}
	}
	return block(TypeBlockquote, nil, c.blocks(n)...)
}

func taskBox(item ast.Node) (*east.TaskCheckBox, ast.Node) {
	first := item.FirstChild()
	switch first.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		if b, ok := first.FirstChild().(*east.TaskCheckBox); ok {
			return b, first
		}
	}
	return nil, nil
}

func (c *conv) list(l *ast.List) []*Node {
	if l.IsOrdered() {
		var items []*Node
		for it := l.FirstChild(); it != nil; it = it.NextSibling() {
			items = append(items, block(TypeListItem, nil, itemContent(c.blocks(it))...))
		}
		return []*Node{block(TypeOrderedList, map[string]any{"start": l.Start}, items...)}
	}
	// A GFM list may mix task and plain items; each run is its own list.
	var out []*Node
	var cur *Node
	for it := l.FirstChild(); it != nil; it = it.NextSibling() {
		box, para := taskBox(it)
		typ, item := TypeBulletList, (*Node)(nil)
		if box != nil {
			typ = TypeTaskList
			c.taskCheckboxHandled = true
			head := c.inlines(para)
			c.taskCheckboxHandled = false
			if isNBSPOnly(head) {
				head = nil
			}
			content := []*Node{block(TypeParagraph, nil, head...)}
			content = append(content, c.blockList(siblingsAfter(para))...)
			item = block(TypeTaskItem, map[string]any{"checked": box.IsChecked}, content...)
		} else {
			item = block(TypeListItem, nil, itemContent(c.blocks(it))...)
		}
		if cur == nil || cur.Type != typ {
			cur = block(typ, nil)
			out = append(out, cur)
		}
		cur.Content = append(cur.Content, item)
	}
	return out
}

func (c *conv) table(t *east.Table) *Node {
	for _, alignment := range t.Alignments {
		if alignment != east.AlignNone {
			c.warn("table_alignment_dropped")
			break
		}
	}
	var rows []*Node
	width := 0
	for r := t.FirstChild(); r != nil; r = r.NextSibling() {
		if _, header := r.(*east.TableHeader); !header && extraTableCells(c.src, r.Pos(), len(t.Alignments)) {
			c.warn("table_cells_dropped")
		}
		cellType := TypeTableCell
		if _, ok := r.(*east.TableHeader); ok {
			cellType = TypeTableHeader
		}
		var cells []*Node
		for cell := r.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, block(cellType, nil, c.inlines(cell)...))
		}
		if len(rows) == 0 {
			width = len(cells)
		}
		for len(cells) < width {
			cells = append(cells, block(cellType, nil))
		}
		rows = append(rows, block(TypeTableRow, nil, cells[:width]...))
	}
	return block(TypeTable, nil, rows...)
}

// Goldmark truncates body rows to the header width before conversion. Count
// the source cells using the same escaped-pipe rule so that loss is reported.
func extraTableCells(src []byte, position, width int) bool {
	if position < 0 || position >= len(src) {
		return false
	}
	line := src[position:]
	if end := bytes.IndexByte(line, '\n'); end >= 0 {
		line = line[:end]
	}
	line = line[util.TrimLeftSpaceLength(line):]
	line = line[:len(line)-util.TrimRightSpaceLength(line)]
	if len(line) > 0 && line[0] == '|' {
		line = line[1:]
	}
	if len(line) > 0 && line[len(line)-1] == '|' {
		line = line[:len(line)-1]
	}
	count := 1
	for pos := 0; pos < len(line); {
		for pos < len(line) && (line[pos] != '|' || pos > 0 && line[pos-1] == '\\') {
			pos++
		}
		if pos < len(line) {
			count++
			pos++
		}
	}
	return count > width
}

// inlineMarkdown parses a fragment such as a toggle summary as inline
// content. A fragment that reads as anything but one paragraph (`- a`,
// `# a`) is kept as its literal text.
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

// oneLine replaces hard breaks with spaces, for one-line containers.
func oneLine(in []*Node) []*Node {
	var out []*Node
	for _, n := range in {
		if n.Type == TypeHardBreak {
			out = appendText(out, " ", nil)
			continue
		}
		out = append(out, n)
	}
	return normalizeInline(out)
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

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func (c *conv) inlines(parent ast.Node) []*Node {
	var out []*Node
	c.walkInline(parent, nil, &out)
	if len(out) > 0 && (out[0].Type == TypeHardBreak || out[len(out)-1].Type == TypeHardBreak) {
		c.warn("hard_break_dropped")
	}
	return normalizeInline(out)
}

func withMark(ms []Mark, m Mark) []Mark {
	for _, x := range ms {
		if x.Type == m.Type {
			return ms
		}
	}
	out := append(append([]Mark(nil), ms...), m)
	sortMarks(out)
	return out
}

// appendText appends one piece of text; normalizeInline merges the pieces.
func appendText(out []*Node, s string, ms []Mark) []*Node {
	if s == "" {
		return out
	}
	if strings.ContainsAny(s, "\r\n") {
		s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	}
	return append(out, &Node{Type: TypeText, Text: s, Marks: ms})
}

// mergeText copies in, joining adjacent text with equal marks. It builds each
// run once: concatenating piece by piece would be quadratic in a paragraph of
// many pieces.
func mergeText(in []*Node) []*Node {
	var out, pieces []*Node
	for i := 0; i < len(in); i++ {
		n := in[i]
		if n.Type != TypeText {
			out = append(out, n)
			continue
		}
		pieces = pieces[:0]
		for ; i < len(in) && in[i].Type == TypeText && (in[i].Text == "" || marksEqual(in[i].Marks, n.Marks)); i++ {
			pieces = appendText(pieces, in[i].Text, n.Marks)
		}
		i--
		if len(pieces) == 0 {
			continue
		}
		var b strings.Builder
		for _, p := range pieces {
			b.WriteString(p.Text)
		}
		out = append(out, &Node{Type: TypeText, Text: b.String(), Marks: n.Marks})
	}
	return out
}

// normalizeInline merges adjacent text with equal marks and trims the
// whitespace a paragraph cannot start or end with.
func normalizeInline(in []*Node) []*Node {
	out := mergeText(in)
	// Trimming can empty a text node and expose another edge, so repeat
	// until nothing changes.
	for {
		before := len(out)
		for len(out) > 0 && out[0].Type == TypeHardBreak {
			out = out[1:]
		}
		for len(out) > 0 && out[len(out)-1].Type == TypeHardBreak {
			out = out[:len(out)-1]
		}
		// A line cannot start with whitespace, nor end with it at a break
		// or the end of the paragraph.
		for i, n := range out {
			if n.Type != TypeText || hasCode(n) {
				continue
			}
			if i == 0 || out[i-1].Type == TypeHardBreak {
				n.Text = strings.TrimLeft(n.Text, mdSpace)
			}
			if i == len(out)-1 || out[i+1].Type == TypeHardBreak {
				n.Text = strings.TrimRight(n.Text, mdSpace)
			}
		}
		out = slices.DeleteFunc(out, func(n *Node) bool { return n.Type == TypeText && n.Text == "" })
		if len(out) == before {
			return out
		}
	}
}

func rawHTML(n *ast.RawHTML, src []byte) []byte {
	var raw []byte
	for i := 0; i < n.Segments.Len(); i++ {
		s := n.Segments.At(i)
		raw = append(raw, s.Value(src)...)
	}
	return bytes.TrimSpace(raw)
}

func (c *conv) walkInline(parent ast.Node, ms []Mark, out *[]*Node) {
	skip := "" // a raw-text element whose content is being dropped
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		if skip != "" {
			if h, ok := n.(*ast.RawHTML); ok {
				if m := rawCloseRe.FindSubmatch(rawHTML(h, c.src)); m != nil && strings.EqualFold(string(m[1]), skip) {
					skip = ""
				}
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
			if ref := c.reference(href, label, ""); ref != nil {
				ref.Marks = refMarks(ms)
				*out = append(*out, ref)
			} else if safeURL(href) {
				c.unresolved(href)
				*out = appendText(*out, label, withMark(ms, linkMark(href, "")))
			} else {
				c.warn("unsafe_url_dropped")
				*out = appendText(*out, label, ms)
			}
		case *ast.Image:
			c.warn("inline_image_converted")
			// Images are blocks; one inside text becomes a link to its
			// source, labelled with its alt text.
			src := unescape(n.Destination)
			label := c.plain(n)
			if label == "" {
				label = src
			}
			if ref := c.reference(src, label, ""); ref != nil {
				ref.Marks = refMarks(ms)
				*out = append(*out, ref)
			} else if safeURL(src) && src != "" {
				c.unresolved(src)
				*out = appendText(*out, label, withMark(ms, linkMark(src, "")))
			} else {
				c.warn("unsafe_url_dropped")
				*out = appendText(*out, label, ms)
			}
		case *keyNode:
			if !c.literalKeys {
				if ref := c.reference("nucleus://issue/"+n.key, n.key, ""); ref != nil {
					ref.Marks = refMarks(ms)
					*out = append(*out, ref)
					continue
				}
			}
			*out = appendText(*out, "["+n.key+"]", ms)
		case *ast.RawHTML:
			raw := rawHTML(n, c.src)
			if brRe.Match(raw) {
				*out = append(*out, &Node{Type: TypeHardBreak})
			} else {
				c.warn("raw_html_dropped")
				if m := rawOpenRe.FindSubmatch(raw); m != nil {
					skip = string(m[1])
				}
			}
			// Any other raw HTML is dropped.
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

func linkMark(href, title string) Mark {
	return Mark{Type: MarkLink, Attrs: map[string]any{"href": href, "title": title}}
}

// refMarks keeps the marks an inline reference may carry.
func refMarks(ms []Mark) []Mark {
	var out []Mark
	for _, m := range ms {
		if m.Type != MarkLink && m.Type != MarkCode {
			out = append(out, m)
		}
	}
	return out
}

func (c *conv) link(href, title string, n ast.Node, ms []Mark, out *[]*Node) {
	if ref := c.reference(href, c.plain(n), title); ref != nil {
		if title != "" {
			c.warn("reference_title_dropped")
		}
		if formattedReferenceLabel(n) {
			c.warn("reference_formatting_dropped")
		}
		ref.Marks = refMarks(ms)
		*out = append(*out, ref)
		return
	}
	if safeURL(href) {
		c.unresolved(href)
		ms = withMark(ms, linkMark(href, title))
	} else {
		c.warn("unsafe_url_dropped")
	}
	c.literally(func() { c.walkInline(n, ms, out) })
}

// Internal reference chips store a plain label, not the label's inline marks.
func formattedReferenceLabel(n ast.Node) bool {
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		switch child.(type) {
		case *ast.Text, *ast.String, *keyNode:
		default:
			return true
		}
	}
	return false
}

// literally runs fn with bare `[KEY]`s kept as text.
func (c *conv) literally(fn func()) {
	prev := c.literalKeys
	c.literalKeys = true
	defer func() { c.literalKeys = prev }()
	fn()
}

// unresolved warns that a page, section or issue link resolved to nothing
// and stays a plain link.
func (c *conv) unresolved(href string) {
	if frag, ok := strings.CutPrefix(href, "#"); ok && frag != "" ||
		strings.HasPrefix(href, "nucleus://page/") || strings.HasPrefix(href, "nucleus://issue/") {
		c.warn(WarnUnresolvedLink + href)
	}
}

// reference turns a nucleus:// issue or page link, or a same-page `#heading`
// link, into an inline reference, or returns nil to keep it a plain link.
// title is the link's title, kept should a pending same-page link fall back
// to a plain link.
func (c *conv) reference(href, label, title string) *Node {
	label = singleLine(label)
	if frag, ok := strings.CutPrefix(href, "#"); ok {
		if c.self == "" || frag == "" {
			return nil
		}
		return c.selfLink(frag, href, label, title)
	}
	rest, ok := strings.CutPrefix(href, "nucleus://")
	if !ok {
		return nil
	}
	if key, ok := strings.CutPrefix(rest, "issue/"); ok {
		id := c.resolve(key, func(k string) (string, bool) { return c.r.ResolveIssue(k) })
		if id == "" {
			return nil
		}
		return &Node{Type: TypeIssueRef, Attrs: map[string]any{"issueId": id, "text": label}}
	}
	if p, ok := strings.CutPrefix(rest, "page/"); ok {
		p, frag, hasFrag := strings.Cut(p, "#")
		if dec, err := url.PathUnescape(p); err == nil {
			p = dec
		}
		id := c.resolve(p, func(k string) (string, bool) { return c.r.ResolvePage(k) })
		if id == "" {
			return nil
		}
		if !hasFrag {
			return &Node{Type: TypePageLink, Attrs: map[string]any{"pageId": id, "text": label}}
		}
		if l := strings.ToLower(frag); isCanonicalUUID(l) {
			return &Node{Type: TypeSectionLink, Attrs: map[string]any{"pageId": id, "blockId": l, "text": label}}
		}
		if frag == "" {
			return nil
		}
		if id == c.self {
			return c.selfLink(frag, href, label, title)
		}
		if sr, ok := c.r.(SectionResolver); ok && c.r != nil {
			ref := frag
			if dec, err := url.PathUnescape(frag); err == nil {
				ref = dec
			}
			if blockID, ok := sr.ResolveSection(id, ref); ok {
				if blockID = strings.ToLower(blockID); isCanonicalUUID(blockID) {
					return &Node{Type: TypeSectionLink, Attrs: map[string]any{"pageId": id, "blockId": blockID, "text": label}}
				}
			}
		}
	}
	return nil
}

// selfLink is a section link to the page being converted, pending until its
// final tree is known: frag is the heading reference, still URL-encoded.
func (c *conv) selfLink(frag, href, label, title string) *Node {
	if dec, err := url.PathUnescape(frag); err == nil {
		frag = dec
	}
	if strings.TrimSpace(frag) == "" {
		return nil
	}
	placeholder := NewID()
	c.pending[placeholder] = pendingLink{ref: frag, href: href, title: title}
	return &Node{Type: TypeSectionLink, Attrs: map[string]any{"pageId": c.self, "blockId": placeholder, "text": label}}
}

// resolve returns target as an id when it already is one, else asks the
// resolver; "" means unresolved.
func (c *conv) resolve(target string, ask func(string) (string, bool)) string {
	if l := strings.ToLower(target); isCanonicalUUID(l) {
		return l
	}
	if c.r == nil || target == "" {
		return ""
	}
	id, ok := ask(target)
	if id = strings.ToLower(id); !ok || !isCanonicalUUID(id) {
		return ""
	}
	return id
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

// unescape resolves backslash escapes and entity references in raw
// Markdown text.
func unescape(b []byte) string {
	if bytes.IndexByte(b, '\\') < 0 && bytes.IndexByte(b, '&') < 0 {
		return string(b)
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		ch := b[i]
		if ch == '\\' && i+1 < len(b) && util.IsPunct(b[i+1]) {
			out = append(out, b[i+1])
			i++
			continue
		}
		if ch == '&' {
			if m := entityRe.Find(b[i:]); m != nil {
				if s, ok := resolveEntity(string(m[1 : len(m)-1])); ok {
					out = append(out, s...)
					i += len(m) - 1
					continue
				}
			}
		}
		out = append(out, ch)
	}
	return string(out)
}

func resolveEntity(name string) (string, bool) {
	if num, ok := strings.CutPrefix(name, "#"); ok {
		base := 10
		if len(num) > 0 && (num[0] == 'x' || num[0] == 'X') {
			base, num = 16, num[1:]
		}
		v, err := strconv.ParseUint(num, base, 32)
		if err != nil {
			return "", false
		}
		r := rune(v)
		if r == 0 || !utf8.ValidRune(r) {
			r = utf8.RuneError
		}
		return string(r), true
	}
	if e, ok := util.LookUpHTML5EntityByName(name); ok {
		return string(e.Characters), true
	}
	return "", false
}

// mdSpace is the whitespace a Markdown line may not start or end with.
const mdSpace = " \t\v\f"
