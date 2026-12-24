package doc

import (
	"slices"
	"strings"
)

// mdSpace is the whitespace a Markdown line may not start or end with.
const mdSpace = " \t\v\f"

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

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
