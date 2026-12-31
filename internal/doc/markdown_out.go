package doc

import (
	"fmt"
	"strings"
)

// ToMarkdown renders d as canonical Markdown (AD-8): `-` bullets, ATX
// headings, `**` bold, `*` italic, fences longer than any backtick run in
// the code, and escaping that makes FromMarkdown(ToMarkdown(d)) equal d
// apart from ids. Empty paragraphs and leading or trailing hard breaks have
// no Markdown form and are dropped. d is assumed valid (see Validate).
func ToMarkdown(d *Doc) string {
	out := renderBlocks(d.Content, container{})
	if out == "" {
		return ""
	}
	return out + "\n"
}

// renderBlocks renders flow blocks separated by blank lines.
func renderBlocks(nodes []*Node, in container) string {
	var b strings.Builder
	var prev *Node
	prevAlt := false
	for _, n := range nodes {
		s, alt := renderBlock(n, prev, prevAlt, in)
		if b.Len() > 0 || prev != nil {
			b.WriteString("\n\n")
		}
		b.WriteString(s)
		prev, prevAlt = n, alt
	}
	return b.String()
}

// renderBlock renders one flow block. alt reports whether a list used its
// alternate marker; adjacent lists of the same type alternate markers so
// they stay separate lists.
func renderBlock(n, prev *Node, prevAlt bool, in container) (string, bool) {
	switch n.Type {
	case TypeParagraph:
		if s := renderInline(n.Content, ctxPara); s != "" {
			return s, false
		}
		return emptyMark, false
	case TypeHeading:
		h := strings.Repeat("#", attrInt(n, "level", 1))
		if s := renderInline(n.Content, ctxHeading); s != "" {
			h += " " + s
		}
		return h, false
	case TypeBulletList, TypeTaskList, TypeOrderedList:
		return renderListBlock(n, prev, prevAlt, in)
	case TypeBlockquote:
		return quote(renderBlocks(n.Content, in.in(true))), false
	case TypeCallout:
		return renderCallout(n, in.in(true)), false
	case TypeToggle:
		return renderToggle(n, in.in(false)), false
	case TypeHorizontalRule:
		return "---", false
	case TypeCodeBlock:
		return renderCode(n), false
	case TypeHTMLBlock:
		var source string
		if len(n.Content) > 0 {
			source = n.Content[0].Text
		}
		return renderHTML(source, in), false
	case TypeTable:
		return renderTable(n), false
	case TypeImage:
		return "!" + "[" + escText(attrString(n, "alt"), ctxPara, false) + "](" + linkDest(attrString(n, "src"), attrString(n, "title"), ctxPara) + ")", false
	case TypeAttachment:
		id := attrString(n, "fileId")
		return ":::attachment{id=" + id + "}\n[attachment](nucleus://file/" + id + ") (read-only)\n:::", false
	case TypeVideoEmbed:
		return attrString(n, "url"), false
	}
	panic("doc: ToMarkdown has no rendering for block type " + n.Type)
}

// renderListBlock is renderBlock for a list. A choice list has its fence, which
// also keeps the lists around it apart.
func renderListBlock(n, prev *Node, prevAlt bool, in container) (string, bool) {
	if kind := attrString(n, "choice"); kind != ChoiceNone {
		return renderChoice(n, kind, in), false
	}
	alt := prev != nil && prev.Type == n.Type && attrString(prev, "choice") == ChoiceNone && !prevAlt
	return renderList(n, alt, in.in(true)), alt
}

// renderList renders a list, with its alternate marker when alt; in counts
// the list itself.
func renderList(n *Node, alt bool, in container) string {
	bullet, delim := "-", "."
	if alt {
		bullet, delim = "*", ")"
	}
	start := attrInt(n, "start", 1)
	items := make([]string, 0, len(n.Content))
	for i, it := range n.Content {
		marker := bullet
		if n.Type == TypeOrderedList {
			marker = fmt.Sprintf("%d%s", start+i, delim)
		}
		items = append(items, renderItem(it, marker, in))
	}
	return strings.Join(items, "\n")
}

// renderCallout renders a callout as a GitHub alert; in counts the callout
// itself.
func renderCallout(n *Node, in container) string {
	t := attrString(n, "type")
	if t == "" {
		t = "NOTE"
	}
	head := "[!" + t + "]"
	body := renderBlocks(n.Content, in)
	switch {
	case body == "":
		return quote(head)
	case firstRendered(n.Content) == TypeParagraph:
		return quote(head + "\n" + body)
	default:
		return quote(head + "\n\n" + body)
	}
}

// renderToggle renders a toggle as a details element; in counts the toggle
// itself.
func renderToggle(n *Node, in container) string {
	var summary []*Node
	body := n.Content
	if len(body) > 0 && body[0].Type == TypeToggleSummary {
		summary, body = body[0].Content, body[1:]
	}
	// A summary is one line like a heading, but is read back as a paragraph.
	s := "<details>\n<summary>" + guardReference(renderInline(summary, ctxHeading)) + "</summary>\n"
	if b := renderBlocks(body, in); b != "" {
		s += "\n" + b + "\n\n"
	}
	return s + "</details>"
}

// emptyMark is the Markdown of an empty paragraph or list item: a line
// holding only a no-break space, which reads back as the empty block.
const emptyMark = "&nbsp;"

// firstRendered is the type of the first block renderBlocks will emit.
func firstRendered(nodes []*Node) string {
	if len(nodes) == 0 {
		return ""
	}
	return nodes[0].Type
}

// renderItem renders a list or task item under marker (`-`, `*`, `3.`); in
// counts the item itself.
func renderItem(it *Node, marker string, in container) string {
	blocks := it.Content
	head := marker + " "
	var first string
	if it.Type == TypeTaskItem {
		box := "[ ]"
		if attrBool(it, "checked") {
			box = "[x]"
		}
		first = box
		if len(blocks) > 0 && blocks[0].Type == TypeParagraph {
			s, _ := renderBlock(blocks[0], nil, false, in)
			first += " " + s
			blocks = blocks[1:]
		}
	}
	var b strings.Builder
	b.WriteString(first)
	var prev *Node
	prevAlt := false
	prevPara := it.Type == TypeTaskItem
	for i, c := range blocks {
		s, alt := renderBlock(c, prev, prevAlt, in)
		if c.Type == TypeHorizontalRule && i == 0 && first == "" {
			// `- ---` and `* ***` would read as one rule.
			s = "***"
			if marker == "*" {
				s = "---"
			}
		}
		if b.Len() > 0 {
			if prevPara && interruptsParagraph(c) {
				b.WriteString("\n")
			} else {
				b.WriteString("\n\n")
			}
		}
		b.WriteString(s)
		prev, prevAlt = c, alt
		prevPara = c.Type == TypeParagraph
	}
	body := b.String()
	if body == "" {
		return head + emptyMark
	}
	return indentLines(body, head, strings.Repeat(" ", len(head)))
}

// interruptsParagraph reports whether a list n directly after a paragraph
// line in a list item starts a nested list rather than continuing the text.
func interruptsParagraph(n *Node) bool {
	switch n.Type {
	case TypeBulletList:
		return true
	case TypeTaskList:
		return attrString(n, "choice") == ChoiceNone // Else its fence comes first.
	case TypeOrderedList:
		return attrInt(n, "start", 1) == 1
	}
	return false
}

// indentLines prefixes the first line with first and later non-empty lines
// with rest.
func indentLines(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		switch {
		case i == 0:
			lines[i] = first + l
		case l != "":
			lines[i] = rest + l
		}
	}
	return strings.Join(lines, "\n")
}

func quote(s string) string {
	if s == "" {
		return ">"
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n")
}

func renderCode(n *Node) string {
	var code string
	if len(n.Content) > 0 {
		code = n.Content[0].Text
	}
	fence := strings.Repeat("`", max(3, longestRun(code, '`')+1))
	s := fence + attrString(n, "language") + "\n"
	if code != "" {
		s += code + "\n"
	}
	return s + fence
}

func longestRun(s string, c byte) int {
	best, cur := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			cur++
			best = max(best, cur)
		} else {
			cur = 0
		}
	}
	return best
}

func renderTable(n *Node) string {
	var b strings.Builder
	for i, row := range n.Content {
		cells := make([]string, len(row.Content))
		for j, c := range row.Content {
			cells[j] = renderInline(c.Content, ctxTable)
		}
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |")
		if i == 0 {
			b.WriteString("\n|" + strings.Repeat(" --- |", len(cells)))
		}
	}
	return b.String()
}
