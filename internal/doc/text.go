package doc

import "strings"

// BlockText is the plain text of one block of a tree, for the search index
// (AD-24): the text of its own inline content, without that of the blocks
// nested in it, which have rows of their own.
type BlockText struct {
	BlockID string
	Text    string
}

// BlockTexts lists d's blocks that hold text, in document order. A block
// without an id or without text is left out; a hard break reads as a space.
func BlockTexts(d *Doc) []BlockText {
	var out []BlockText
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			if !isBlock(n) {
				continue
			}
			var b strings.Builder
			inlineText(n.Content, &b)
			if id, text := attrString(n, "id"), strings.Join(strings.Fields(b.String()), " "); id != "" && text != "" {
				out = append(out, BlockText{BlockID: id, Text: text})
			}
			walk(n.Content)
		}
	}
	walk(d.Content)
	return out
}

// inlineText writes the text of nodes, stopping at nested blocks.
func inlineText(nodes []*Node, b *strings.Builder) {
	for _, n := range nodes {
		switch {
		case isBlock(n):
		case n.Type == TypeText:
			b.WriteString(n.Text)
		case n.Type == TypeHardBreak:
			b.WriteByte(' ')
		default:
			inlineText(n.Content, b)
		}
	}
}
