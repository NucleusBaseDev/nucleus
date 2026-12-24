// Section edits (AD-31).

package doc

import (
	"context"
	"strings"
)

// ErrNotASection refuses section Markdown that does not start with a heading.
var ErrNotASection = &ValidationError{Path: "markdown", Message: "a section's Markdown must start with its heading"}

// End is the Position.After that places a new section at the end of the tree.
const End = "end"

// IsEnd reports whether an after reference is End, ignoring case and
// surrounding space.
func IsEnd(after string) bool { return strings.EqualFold(strings.TrimSpace(after), End) }

// Position is where InsertSection puts a new section: after the extent of
// the section After names, or before the heading Before names, or at the
// end of the tree (After is End, or both are empty).
type Position struct {
	After  string
	Before string
}

// ReplaceSection replaces the section ref names (AD-31) with md: the
// section's heading and everything under it. Empty md (or only whitespace)
// deletes the section; otherwise md must start with a heading
// (ErrNotASection). Blocks outside the section keep their ids and content;
// blocks inside keep their ids by the AD-8 matching of Replace, applied to
// the section's blocks only. d is changed in place and returned, valid.
// ctx may hold md prepared by PrepareMarkdown. No match, or more than one, is
// a *SectionError.
func ReplaceSection(ctx context.Context, d *Doc, ref, md string, r Resolver) (*Doc, []string, error) {
	s, err := resolveSection(d, ref)
	if err != nil {
		return nil, nil, err
	}
	return splice(ctx, d, s.parent, s.start, s.end, s.blocks, md, r)
}

// InsertSection adds md, which must start with a heading, as a new section at
// pos (After is End ignoring case). d is changed in place and returned, valid.
// A Position reference that names no heading, or more than one, is a
// *SectionError.
func InsertSection(ctx context.Context, d *Doc, pos Position, md string, r Resolver) (*Doc, []string, error) {
	if strings.TrimSpace(md) == "" {
		return nil, nil, ErrNotASection
	}
	var parent *Node
	at := len(d.Content)
	switch {
	case pos.After != "" && !IsEnd(pos.After):
		s, err := resolveSection(d, pos.After)
		if err != nil {
			return nil, nil, err
		}
		parent, at = s.parent, s.end
	case pos.After == "" && pos.Before != "":
		s, err := resolveSection(d, pos.Before)
		if err != nil {
			return nil, nil, err
		}
		parent, at = s.parent, s.start
	}
	return splice(ctx, d, parent, at, at, nil, md, r)
}

// splice puts the tree of md in place of content[start:end] of parent (d
// itself when nil), matching ids against old, those blocks.
func splice(ctx context.Context, d *Doc, parent *Node, start, end int, old []*Node, md string, r Resolver) (*Doc, []string, error) {
	var fresh []*Node
	warnings := []string{}
	var pending map[string]pendingLink
	if strings.TrimSpace(md) != "" {
		parsed, err := preparedOrParsed(ctx, md)
		if err != nil {
			return nil, nil, err
		}
		section, w, p, err := replaceParsed(&Doc{SchemaVersion: SchemaVersion, Content: old}, parsed, r)
		if err != nil {
			return nil, nil, err
		}
		if len(section.Content) == 0 || section.Content[0].Type != TypeHeading {
			return nil, nil, ErrNotASection
		}
		fresh, warnings, pending = section.Content, w, p
	}
	content := d.Content
	if parent != nil {
		content = parent.Content
	}
	next := make([]*Node, 0, len(content)-(end-start)+len(fresh))
	next = append(append(append(next, content[:start]...), fresh...), content[end:]...)
	if parent != nil {
		parent.Content = next
	} else {
		d.Content = next
	}
	if err := Validate(d); err != nil {
		return nil, nil, err
	}
	if err := resolvePending(d, pending, &warnings); err != nil {
		return nil, nil, err
	}
	return d, warnings, nil
}
