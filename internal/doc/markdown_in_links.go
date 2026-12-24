package doc

import (
	"net/url"
	"strings"

	"github.com/yuin/goldmark/ast"
)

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

// pendingLink is a same-page section link waiting for the final tree: its
// node holds a placeholder block id until then.
type pendingLink struct {
	ref, href, title string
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
