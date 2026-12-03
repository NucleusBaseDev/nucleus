// Package doc is the Nucleus document model (AD-7..AD-9): the versioned
// block tree, the registry of block, inline and mark types with their
// Markdown projections, and the one converter between the tree and
// canonical Markdown. It is pure: no I/O.
package doc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// SchemaVersion is the version of the tree shape this package reads and
// writes. Changing it requires a migration of stored trees (AD-7).
const SchemaVersion = 1

// Doc is a Nucleus block tree.
type Doc struct {
	SchemaVersion int     `json:"schemaVersion"`
	Content       []*Node `json:"content"`
}

// Node is a block or inline node, ProseMirror-shaped. Blocks carry
// attrs.id; text nodes carry Text and Marks.
type Node struct {
	Type    string         `json:"type"`
	Attrs   map[string]any `json:"attrs,omitempty"`
	Content []*Node        `json:"content,omitempty"`
	Text    string         `json:"text,omitempty"`
	Marks   []Mark         `json:"marks,omitempty"`
}

// Mark is a mark on an inline node.
type Mark struct {
	Type  string         `json:"type"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// CodeValidation is the AD-18 code a ValidationError maps to.
const CodeValidation = "validation"

// ValidationError is a `validation`-shaped error naming the node path, such
// as `content[2].content[0].attrs.id`. Adapters map it to the AD-18 error.
type ValidationError struct {
	Path    string
	Message string
}

func (e *ValidationError) Error() string {
	return CodeValidation + ": " + e.Path + ": " + e.Message
}

// Code returns CodeValidation.
func (e *ValidationError) Code() string { return CodeValidation }

// NewID returns a new block id: a lowercase UUIDv7.
func NewID() string { return uuid.NewV7().String() }

func isCanonicalUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

// IsBlockID reports whether s is a canonical block id: a lowercase UUIDv7
// with the RFC 9562 variant.
func IsBlockID(s string) bool {
	return isCanonicalUUID(s) && s[14] == '7' && strings.IndexByte("89ab", s[19]) >= 0
}

// parseJSONHook is nil in production and lets integration tests observe
// canonicalization of the stored tree across transaction boundaries.
var parseJSONHook func([]byte)

// ParseJSON decodes and validates a stored or client tree. Unknown fields,
// types, attributes or marks, and missing, malformed or duplicate block ids
// return a *ValidationError naming the node path.
func ParseJSON(data []byte) (*Doc, error) {
	if parseJSONHook != nil {
		parseJSONHook(data)
	}
	d, err := parseJSONStructure(data)
	if err != nil {
		return nil, err
	}
	canonicalize(d.Content)
	return d, nil
}

// CheckJSONStructure performs the same decoding and structural checks as
// ParseJSON without canonicalizing inline content. Its scratch tree is not
// returned: structural validation may normalize it in place.
func CheckJSONStructure(data []byte) error {
	_, err := parseJSONStructure(data)
	return err
}

func parseJSONStructure(data []byte) (*Doc, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var d Doc
	if err := dec.Decode(&d); err != nil {
		return nil, &ValidationError{Path: "$", Message: "malformed tree: " + err.Error()}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, &ValidationError{Path: "$", Message: "trailing data after the tree"}
	}
	if err := validateStructure(&d); err != nil {
		return nil, err
	}
	return &d, nil
}

// MarshalJSON encodes a tree. Map keys are sorted, so equal trees encode to
// equal bytes.
func MarshalJSON(d *Doc) ([]byte, error) {
	c := *d
	if c.Content == nil {
		c.Content = []*Node{}
	}
	return json.Marshal(&c)
}

// Validate checks d against the registry and normalizes it in place into
// the canonical form FromMarkdown produces: numeric attributes become int,
// missing optional attributes get their default, NUL and invalid UTF-8
// become U+FFFD, code line endings become `\n`, and inline content is
// rewritten as it reads back from its own Markdown (equal-mark text
// merged, whitespace at line edges and mark edges placed as the parser
// places it, link titles and reference labels on one line). So
// FromMarkdown(ToMarkdown(d)) equals d apart from ids.
func Validate(d *Doc) error {
	if err := validateStructure(d); err != nil {
		return err
	}
	canonicalize(d.Content)
	return nil
}

func validateStructure(d *Doc) error {
	if d.SchemaVersion != SchemaVersion {
		return &ValidationError{Path: "schemaVersion", Message: fmt.Sprintf("unsupported schema version %d (want %d)", d.SchemaVersion, SchemaVersion)}
	}
	v := validator{ids: map[string]string{}}
	if err := v.blocks(d.Content, "content", flowOnly); err != nil {
		return err
	}
	return nil
}

// cleanString replaces NUL and invalid UTF-8 with U+FFFD, as CommonMark
// reads them.
func cleanString(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
}

func cleanAttrs(a map[string]any) {
	for k, v := range a {
		if s, ok := v.(string); ok {
			a[k] = cleanString(s)
		}
	}
}

func inlineCtxOf(typ string) inlineCtx {
	switch typ {
	case TypeHeading, TypeToggleSummary:
		return ctxHeading
	case TypeTableHeader, TypeTableCell:
		return ctxTable
	}
	return ctxPara
}

// canonicalize rewrites valid blocks into FromMarkdown's form.
func canonicalize(nodes []*Node) {
	for _, n := range nodes {
		cleanAttrs(n.Attrs)
		switch registry[n.Type].Content {
		case ContentInline:
			for _, c := range n.Content {
				c.Text = cleanString(c.Text)
				cleanAttrs(c.Attrs)
				for _, m := range c.Marks {
					cleanAttrs(m.Attrs)
				}
			}
			n.Content = canonicalInline(n.Content, inlineCtxOf(n.Type))
			if n.Type == TypeParagraph && isNBSPOnly(n.Content) {
				n.Content = nil // reads back as an empty paragraph
			}
		case ContentText:
			// HTML source is kept exactly, including carriage returns and NUL.
			if n.Type != TypeHTMLBlock {
				for _, c := range n.Content {
					c.Text = strings.ReplaceAll(strings.ReplaceAll(cleanString(c.Text), "\r\n", "\n"), "\r", "\n")
				}
			}
		default:
			canonicalize(n.Content)
		}
		if n.Type == TypeImage {
			n.Attrs["alt"] = singleLine(attrString(n, "alt"))
			n.Attrs["title"] = singleLine(attrString(n, "title"))
		}
	}
}

// canonicalInline is inline content as it reads back from its own
// Markdown.
//
// One pass can still move whitespace across a mark edge, which changes
// the next rendering, so it repeats until the Markdown stops changing; the
// result then reads back as itself.
func canonicalInline(in []*Node, ctx inlineCtx) []*Node {
	prev := ""
	for range 4 {
		out := readBack(in, ctx)
		md := renderInline(out, ctx)
		if md == prev {
			return out
		}
		in, prev = out, md
	}
	return in
}

func readBack(in []*Node, ctx inlineCtx) []*Node {
	// Trim line-edge whitespace first: rendered, leading spaces would read
	// as an indented code block.
	in = normalizeInline(in)
	if len(in) == 0 {
		return nil
	}
	md := renderInline(in, ctx)
	if ctx == ctxTable {
		md = "| " + md + " |\n| --- |\n"
	}
	src := []byte(md)
	root := mdParser.Parse(text.NewReader(src))
	var host ast.Node = root.FirstChild()
	if ctx == ctxTable {
		if t, ok := host.(*east.Table); ok && t.FirstChild() != nil {
			host = t.FirstChild().FirstChild()
		} else {
			host = nil
		}
	} else if _, ok := host.(*ast.Paragraph); !ok || host.NextSibling() != nil {
		host = nil
	}
	if host == nil {
		if strings.TrimSpace(md) == "" || ctx == ctxTable && strings.Trim(md, "| -\n") == "" {
			return nil // whitespace only: the parser reads no content
		}
		return normalizeInline(in) // unexpected: keep the text as it is
	}
	out := (&conv{src: src}).inlines(host)
	if ctx == ctxHeading {
		out = oneLine(out)
	}
	return out
}

type validator struct {
	ids map[string]string // block id -> path of first use
}

type childRule int

const (
	flowOnly childRule = iota
	toggleRule
)

func (v *validator) blocks(nodes []*Node, path string, rule childRule) error {
	for i, n := range nodes {
		p := fmt.Sprintf("%s[%d]", path, i)
		if n == nil {
			return &ValidationError{Path: p, Message: "null node"}
		}
		s, ok := registry[n.Type]
		if !ok {
			return &ValidationError{Path: p + ".type", Message: fmt.Sprintf("unknown type %q", n.Type)}
		}
		if s.Kind != KindBlock {
			return &ValidationError{Path: p + ".type", Message: fmt.Sprintf("%s is not a block", n.Type)}
		}
		if rule == toggleRule && i == 0 {
			if n.Type != TypeToggleSummary {
				return &ValidationError{Path: p + ".type", Message: "a toggle starts with a toggleSummary"}
			}
		} else if !s.Flow {
			return &ValidationError{Path: p + ".type", Message: fmt.Sprintf("%s is not allowed here", n.Type)}
		}
		if err := v.block(n, s, p); err != nil {
			return err
		}
	}
	return nil
}

func (v *validator) block(n *Node, s *Spec, p string) error {
	if n.Text != "" || len(n.Marks) > 0 {
		return &ValidationError{Path: p, Message: "a block has no text or marks"}
	}
	if err := attrs(&n.Attrs, s, p, true); err != nil {
		return err
	}
	id := n.Attrs["id"].(string)
	if first, dup := v.ids[id]; dup {
		return &ValidationError{Path: p + ".attrs.id", Message: "duplicate block id, first used at " + first}
	}
	v.ids[id] = p
	cp := p + ".content"
	switch s.Content {
	case ContentNone:
		if len(n.Content) > 0 {
			return &ValidationError{Path: cp, Message: n.Type + " has no content"}
		}
	case ContentText:
		if len(n.Content) > 1 {
			return &ValidationError{Path: cp, Message: n.Type + " holds at most one text node"}
		}
		for i, c := range n.Content {
			cpi := fmt.Sprintf("%s[%d]", cp, i)
			if c == nil || c.Type != TypeText || len(c.Marks) > 0 || len(c.Attrs) > 0 || len(c.Content) > 0 || c.Text == "" {
				return &ValidationError{Path: cpi, Message: n.Type + " holds one unmarked, non-empty text node"}
			}
		}
	case ContentInline:
		if err := v.inlines(n, cp); err != nil {
			return err
		}
	case ContentBlocks:
		rule := flowOnly
		if n.Type == TypeToggle {
			rule = toggleRule
			if len(n.Content) == 0 {
				return &ValidationError{Path: cp, Message: "a toggle starts with a toggleSummary"}
			}
		}
		if n.Type == TypeListItem || n.Type == TypeTaskItem {
			// ProseMirror items start with a paragraph; an empty item is one
			// empty paragraph.
			if len(n.Content) == 0 {
				n.Content = []*Node{{Type: TypeParagraph, Attrs: map[string]any{"id": NewID()}}}
			}
			if n.Content[0] == nil || n.Content[0].Type != TypeParagraph {
				return &ValidationError{Path: cp, Message: "a " + n.Type + " starts with a paragraph"}
			}
		}
		if err := v.blocks(n.Content, cp, rule); err != nil {
			return err
		}
	case ContentChildren:
		if len(n.Content) == 0 {
			return &ValidationError{Path: cp, Message: n.Type + " needs at least one child"}
		}
		for i, c := range n.Content {
			cpi := fmt.Sprintf("%s[%d]", cp, i)
			if c == nil {
				return &ValidationError{Path: cpi, Message: "null node"}
			}
			cs, ok := registry[c.Type]
			if !ok {
				return &ValidationError{Path: cpi + ".type", Message: fmt.Sprintf("unknown type %q", c.Type)}
			}
			if !slices.Contains(s.Children, c.Type) {
				return &ValidationError{Path: cpi + ".type", Message: fmt.Sprintf("%s is not allowed in %s", c.Type, n.Type)}
			}
			if err := v.block(c, cs, cpi); err != nil {
				return err
			}
		}
		if n.Type == TypeTable {
			if err := tableShape(n, cp); err != nil {
				return err
			}
		}
		if n.Type == TypeOrderedList {
			if last := attrInt(n, "start", 1) + len(n.Content) - 1; last > 999999999 {
				return &ValidationError{Path: p + ".attrs.start", Message: fmt.Sprintf("the last item would be numbered %d; markers have at most 9 digits", last)}
			}
		}
	}
	return nil
}

// tableShape checks that the first row is header cells, later rows are body
// cells, and every row has the same width.
func tableShape(t *Node, cp string) error {
	width := len(t.Content[0].Content)
	for i, row := range t.Content {
		if len(row.Content) != width {
			return &ValidationError{Path: fmt.Sprintf("%s[%d].content", cp, i), Message: fmt.Sprintf("row has %d cells, the header has %d", len(row.Content), width)}
		}
		want := TypeTableCell
		if i == 0 {
			want = TypeTableHeader
		}
		for j, c := range row.Content {
			if c.Type != want {
				return &ValidationError{Path: fmt.Sprintf("%s[%d].content[%d].type", cp, i, j), Message: "the first row holds tableHeader cells, later rows tableCell"}
			}
		}
	}
	return nil
}

func (v *validator) inlines(parent *Node, cp string) error {
	for i, c := range parent.Content {
		p := fmt.Sprintf("%s[%d]", cp, i)
		if c == nil {
			return &ValidationError{Path: p, Message: "null node"}
		}
		s, ok := registry[c.Type]
		if !ok {
			return &ValidationError{Path: p + ".type", Message: fmt.Sprintf("unknown type %q", c.Type)}
		}
		if s.Kind != KindInline {
			return &ValidationError{Path: p + ".type", Message: fmt.Sprintf("%s is not inline", c.Type)}
		}
		if len(c.Content) > 0 {
			return &ValidationError{Path: p + ".content", Message: "inline nodes have no content"}
		}
		if err := attrs(&c.Attrs, s, p, false); err != nil {
			return err
		}
		switch c.Type {
		case TypeText:
			if c.Text == "" {
				return &ValidationError{Path: p + ".text", Message: "empty text node"}
			}
			if strings.ContainsAny(c.Text, "\r\n") {
				return &ValidationError{Path: p + ".text", Message: "line breaks in text are hardBreak nodes"}
			}
		default:
			if c.Text != "" {
				return &ValidationError{Path: p + ".text", Message: c.Type + " has no text field"}
			}
		}
		if c.Type == TypeHardBreak && (parent.Type == TypeHeading || parent.Type == TypeToggleSummary) {
			return &ValidationError{Path: p, Message: "a " + parent.Type + " is one line"}
		}
		if err := marks(c, p); err != nil {
			return err
		}
	}
	return nil
}

func marks(c *Node, p string) error {
	if len(c.Marks) == 0 {
		c.Marks = nil
		return nil
	}
	if c.Type == TypeHardBreak {
		return &ValidationError{Path: p + ".marks", Message: "a hardBreak has no marks"}
	}
	seen := map[string]bool{}
	for i := range c.Marks {
		m := &c.Marks[i]
		mp := fmt.Sprintf("%s.marks[%d]", p, i)
		s, ok := registry[m.Type]
		if !ok || s.Kind != KindMark {
			return &ValidationError{Path: mp + ".type", Message: fmt.Sprintf("unknown mark %q", m.Type)}
		}
		if seen[m.Type] {
			return &ValidationError{Path: mp + ".type", Message: "duplicate mark " + m.Type}
		}
		seen[m.Type] = true
		if c.Type != TypeText && (m.Type == MarkLink || m.Type == MarkCode) {
			return &ValidationError{Path: mp + ".type", Message: c.Type + " cannot carry a " + m.Type + " mark"}
		}
		if err := attrs(&m.Attrs, s, mp, false); err != nil {
			return err
		}
	}
	sortMarks(c.Marks)
	return nil
}

func sortMarks(ms []Mark) {
	slices.SortStableFunc(ms, func(a, b Mark) int { return markRank(a.Type) - markRank(b.Type) })
}

// attrs validates and normalizes one attrs map against s.
func attrs(m *map[string]any, s *Spec, p string, block bool) error {
	ap := p + ".attrs"
	if *m == nil {
		*m = map[string]any{}
	}
	a := *m
	if block {
		id, ok := a["id"].(string)
		if !ok {
			return &ValidationError{Path: ap + ".id", Message: "missing block id"}
		}
		if !IsBlockID(id) {
			return &ValidationError{Path: ap + ".id", Message: fmt.Sprintf("bad block id %q: want a lowercase UUIDv7", id)}
		}
	}
	for k := range a {
		if block && k == "id" {
			continue
		}
		if !slices.ContainsFunc(s.Attrs, func(d Attr) bool { return d.Name == k }) {
			return &ValidationError{Path: ap + "." + k, Message: fmt.Sprintf("unknown attribute %q on %s", k, s.Name)}
		}
	}
	for _, d := range s.Attrs {
		kp := ap + "." + d.Name
		raw, ok := a[d.Name]
		if !ok || raw == nil {
			if d.Required {
				return &ValidationError{Path: kp, Message: "missing required attribute"}
			}
			a[d.Name] = d.Default
			continue
		}
		val, err := coerce(raw, d.Kind)
		if err != nil {
			return &ValidationError{Path: kp, Message: err.Error()}
		}
		if d.Check != nil {
			if err := d.Check(val); err != nil {
				return &ValidationError{Path: kp, Message: err.Error()}
			}
		}
		a[d.Name] = val
	}
	if !block && len(a) == 0 {
		*m = nil
	}
	return nil
}

func coerce(raw any, k AttrKind) (any, error) {
	switch k {
	case AttrString:
		if s, ok := raw.(string); ok {
			return s, nil
		}
		return nil, fmt.Errorf("want a string")
	case AttrBool:
		if b, ok := raw.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("want a boolean")
	case AttrInt:
		switch n := raw.(type) {
		case int:
			return n, nil
		case float64:
			if n == math.Trunc(n) && math.Abs(n) < 1e15 {
				return int(n), nil
			}
		case json.Number:
			if i, err := strconv.Atoi(n.String()); err == nil {
				return i, nil
			}
		}
		return nil, fmt.Errorf("want an integer")
	}
	return nil, fmt.Errorf("unknown attribute kind")
}

// AssignIDs gives a fresh id to every block that has none.
func AssignIDs(d *Doc) {
	walkBlocks(d.Content, func(n *Node) {
		if n.Attrs == nil {
			n.Attrs = map[string]any{}
		}
		if _, ok := n.Attrs["id"]; !ok {
			n.Attrs["id"] = NewID()
		}
	})
}

// walkBlocks calls fn on every block, parents before children.
func walkBlocks(nodes []*Node, fn func(*Node)) {
	for _, n := range nodes {
		if s, ok := registry[n.Type]; ok && s.Kind != KindBlock {
			continue
		}
		fn(n)
		walkBlocks(n.Content, fn)
	}
}

// isBlock reports whether n is a registered block.
func isBlock(n *Node) bool {
	s, ok := registry[n.Type]
	return ok && s.Kind == KindBlock
}

func attrString(n *Node, k string) string {
	s, _ := n.Attrs[k].(string)
	return s
}

func attrInt(n *Node, k string, def int) int {
	switch v := n.Attrs[k].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return def
}

func attrBool(n *Node, k string) bool {
	b, _ := n.Attrs[k].(bool)
	return b
}
