package doc

import "strings"

// Copying a page's tree for a page made from a template (FR-36).

// CopyTree returns a deep copy of d for a new page: every block gets a fresh
// id, and the links that point into the source page itself (page links and
// section links whose pageId is fromPageID, and link marks to
// nucleus://page/<fromPageID>) point at toPageID instead, a section link to
// its heading's new id. Links to other pages, issue references and files
// are kept as they are. d is not changed.
func CopyTree(d *Doc, fromPageID, toPageID string) *Doc {
	out := &Doc{SchemaVersion: d.SchemaVersion, Content: copyNodes(d.Content)}
	ids := map[string]string{}
	walkBlocks(out.Content, func(n *Node) {
		if n.Attrs == nil {
			n.Attrs = map[string]any{}
		}
		fresh := NewID()
		if old := attrString(n, "id"); old != "" {
			ids[old] = fresh
		}
		n.Attrs["id"] = fresh
	})
	var walk func(nodes []*Node)
	walk = func(nodes []*Node) {
		for _, n := range nodes {
			switch n.Type {
			case TypePageLink:
				if attrString(n, "pageId") == fromPageID {
					n.Attrs["pageId"] = toPageID
				}
			case TypeSectionLink:
				if attrString(n, "pageId") == fromPageID {
					n.Attrs["pageId"] = toPageID
					if b, ok := ids[attrString(n, "blockId")]; ok {
						n.Attrs["blockId"] = b
					}
				}
			}
			for i := range n.Marks {
				if n.Marks[i].Type != MarkLink {
					continue
				}
				if href, ok := n.Marks[i].Attrs["href"].(string); ok {
					n.Marks[i].Attrs["href"] = selfHref(href, fromPageID, toPageID, ids)
				}
			}
			walk(n.Content)
		}
	}
	walk(out.Content)
	return out
}

// selfHref points a nucleus://page/<from>[#<block>] link at the copy.
func selfHref(href, from, to string, ids map[string]string) string {
	prefix := "nucleus://page/" + from
	if !strings.HasPrefix(href, prefix) {
		return href
	}
	rest := href[len(prefix):]
	switch {
	case rest == "":
		return "nucleus://page/" + to
	case strings.HasPrefix(rest, "#"):
		block := rest[1:]
		if b, ok := ids[block]; ok {
			block = b
		}
		return "nucleus://page/" + to + "#" + block
	}
	return href
}

func copyNodes(nodes []*Node) []*Node {
	if nodes == nil {
		return nil
	}
	out := make([]*Node, len(nodes))
	for i, n := range nodes {
		c := &Node{Type: n.Type, Text: n.Text, Attrs: copyMap(n.Attrs), Content: copyNodes(n.Content)}
		if n.Marks != nil {
			c.Marks = make([]Mark, len(n.Marks))
			for j, m := range n.Marks {
				c.Marks[j] = Mark{Type: m.Type, Attrs: copyMap(m.Attrs)}
			}
		}
		out[i] = c
	}
	return out
}

func copyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = copyValue(v)
	}
	return out
}

func copyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return copyMap(t)
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = copyValue(x)
		}
		return out
	}
	return v
}
