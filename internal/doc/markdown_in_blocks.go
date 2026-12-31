package doc

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

var (
	alertRe   = regexp.MustCompile(`(?i)^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*$`)
	dirAttrRe = regexp.MustCompile(`(?:^|\s)id=(?:"([^"]*)"|'([^']*)'|(\S+))`)
)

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
			if choiceKind(m.text) != ChoiceNone {
				end, _ := at(nodes, k).(*markerNode)
				out = append(out, c.choice(m, nodes[i+1:k], end)...)
				i = k
				continue
			}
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
		source, ok := decodeHTML(m.attrs)
		if !ok {
			c.warn("malformed_html_directive_dropped")
			return c.nested(body)
		}
		if len(body) > 0 {
			c.warn("directive_body_dropped")
		}
		return []*Node{htmlBlock(source)}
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
	case *htmlNode:
		return c.html(n)
	case *ast.HTMLBlock:
		c.warn("raw_html_dropped")
		return nil // raw HTML is never kept
	}
	return c.blocks(n)
}

func block(typ string, attrs map[string]any, content ...*Node) *Node {
	if attrs == nil {
		attrs = map[string]any{}
	}
	return &Node{Type: typ, Attrs: attrs, Content: content}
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
