package doc

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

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
		return textContent(n, cp)
	case ContentInline:
		return v.inlines(n, cp)
	case ContentBlocks:
		return v.blockContent(n, cp)
	case ContentChildren:
		return v.children(n, s, p, cp)
	}
	return nil
}

// textContent checks a block holding raw text, such as code.
func textContent(n *Node, cp string) error {
	if len(n.Content) > 1 {
		return &ValidationError{Path: cp, Message: n.Type + " holds at most one text node"}
	}
	for i, c := range n.Content {
		if c == nil || c.Type != TypeText || len(c.Marks) > 0 || len(c.Attrs) > 0 || len(c.Content) > 0 || c.Text == "" {
			return &ValidationError{Path: fmt.Sprintf("%s[%d]", cp, i), Message: n.Type + " holds one unmarked, non-empty text node"}
		}
	}
	return nil
}

// blockContent checks a block holding flow blocks, giving an empty list item
// its paragraph.
func (v *validator) blockContent(n *Node, cp string) error {
	rule := flowOnly
	switch n.Type {
	case TypeToggle:
		rule = toggleRule
		if len(n.Content) == 0 {
			return &ValidationError{Path: cp, Message: "a toggle starts with a toggleSummary"}
		}
	case TypeListItem, TypeTaskItem:
		// ProseMirror items start with a paragraph; an empty item is one
		// empty paragraph.
		if len(n.Content) == 0 {
			n.Content = []*Node{{Type: TypeParagraph, Attrs: map[string]any{"id": NewID()}}}
		}
		if n.Content[0] == nil || n.Content[0].Type != TypeParagraph {
			return &ValidationError{Path: cp, Message: "a " + n.Type + " starts with a paragraph"}
		}
	}
	return v.blocks(n.Content, cp, rule)
}

// children checks a block, at path p, holding only blocks made for it: list
// items, table rows and cells.
func (v *validator) children(n *Node, s *Spec, p, cp string) error {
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
	switch n.Type {
	case TypeTable:
		return tableShape(n, cp)
	case TypeTaskList:
		return oneChosen(n, cp)
	case TypeOrderedList:
		if last := attrInt(n, "start", 1) + len(n.Content) - 1; last > 999999999 {
			return &ValidationError{Path: p + ".attrs.start", Message: fmt.Sprintf("the last item would be numbered %d; markers have at most 9 digits", last)}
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
			d.set(a, d.Default)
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
		d.set(a, val)
	}
	if !block && len(a) == 0 {
		*m = nil
	}
	return nil
}

// set stores the attribute's value, or takes the attribute out where its
// default is left out.
func (d Attr) set(attrs map[string]any, val any) {
	if d.OmitDefault && val == d.Default {
		delete(attrs, d.Name)
		return
	}
	attrs[d.Name] = val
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
