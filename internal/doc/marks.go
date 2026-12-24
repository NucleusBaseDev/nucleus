package doc

import (
	"slices"
)

// delimiter marks wrap text in a symmetric delimiter and cannot start or end
// with whitespace.
var delimiters = map[string]string{MarkBold: "**", MarkItalic: "*", MarkStrike: "~~", MarkHighlight: "=="}

func linkMark(href, title string) Mark {
	return Mark{Type: MarkLink, Attrs: map[string]any{"href": href, "title": title}}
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

func sortMarks(ms []Mark) {
	slices.SortStableFunc(ms, func(a, b Mark) int { return markRank(a.Type) - markRank(b.Type) })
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

// stackMarks are a node's marks other than code, which renders as a code
// span around the node's own text.
func stackMarks(n *Node) []Mark {
	var out []Mark
	for _, m := range n.Marks {
		if m.Type != MarkCode {
			out = append(out, m)
		}
	}
	return out
}

func delimMarks(ms []Mark) []Mark {
	var out []Mark
	for _, m := range ms {
		if _, ok := delimiters[m.Type]; ok {
			out = append(out, m)
		}
	}
	return out
}

func hasCode(n *Node) bool {
	for _, m := range n.Marks {
		if m.Type == MarkCode {
			return true
		}
	}
	return false
}

func hasMark(ms []Mark, m Mark) bool {
	for _, x := range ms {
		if markEqual(x, m) {
			return true
		}
	}
	return false
}

func marksEqual(a, b []Mark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !markEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func markEqual(a, b Mark) bool {
	if a.Type != b.Type {
		return false
	}
	if a.Type != MarkLink {
		return true
	}
	return attrOf(a.Attrs, "href") == attrOf(b.Attrs, "href") && attrOf(a.Attrs, "title") == attrOf(b.Attrs, "title")
}

func attrOf(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}
