package doc

import (
	"reflect"
	"slices"
)

// Replace parses newMarkdown as the new content of old (nil means empty)
// and keeps block ids per AD-8: blocks matched by an LCS over (type,
// normalized text) keep their ids; between two matched blocks, an
// unmatched block of the same type in the same position (or, when blocks
// were inserted or removed there, the most similar one) is an in-place edit
// and keeps its id; every other block gets a new id. Matching recurses into
// the children of kept blocks.
//
// Reference blocks are edited only through their own commands (AD-9): an
// attachment directive whose file is not already in old is dropped (unless
// r is a FileResolver that knows the file), and an omitted one simply
// leaves the tree; the file entity is never touched.
func Replace(old *Doc, newMarkdown string, r Resolver) (*Doc, error) {
	d, _, err := ReplaceWithWarnings(old, newMarkdown, r)
	return d, err
}

// ReplaceWithWarnings reports discarded input while preserving block IDs.
func ReplaceWithWarnings(old *Doc, newMarkdown string, r Resolver) (*Doc, []string, error) {
	return replaceParsedWithWarnings(old, prepareMarkdown(newMarkdown), r)
}

func replaceParsedWithWarnings(old *Doc, parsed *parsedMarkdown, r Resolver) (*Doc, []string, error) {
	d, warnings, pending, err := replaceParsed(old, parsed, r)
	if err != nil {
		return nil, nil, err
	}
	if err := resolvePending(d, pending, &warnings); err != nil {
		return nil, nil, err
	}
	return d, warnings, nil
}

// replaceParsed is replaceParsedWithWarnings leaving same-page links
// pending, for a caller that places the result in a larger tree.
func replaceParsed(old *Doc, parsed *parsedMarkdown, r Resolver) (*Doc, []string, map[string]pendingLink, error) {
	if old == nil {
		old = &Doc{SchemaVersion: SchemaVersion}
	}
	d, warnings, pending, err := parsed.convert(r)
	if err != nil {
		return nil, nil, nil, err
	}
	known := map[string]bool{}
	walkBlocks(old.Content, func(n *Node) {
		if n.Type == TypeAttachment {
			known[attrString(n, "fileId")] = true
		}
	})
	files, _ := r.(FileResolver)
	var dropped bool
	d.Content = dropUnknownRefs(d.Content, known, files, &dropped)
	if dropped && !slices.Contains(warnings, "unknown_attachment_dropped") {
		warnings = append(warnings, "unknown_attachment_dropped")
	}
	// Exact structural equality can be checked in linear work. Avoid repeatedly
	// flattening the same large descendant text at each nested block level.
	if equalIgnoringIDs(old.Content, d.Content) {
		copyIDs(old.Content, d.Content)
		if err := Validate(d); err != nil {
			return nil, nil, nil, err
		}
		return d, warnings, pending, nil
	}
	matcher := newIDMatcher()
	if err := matcher.matchIDs(old.Content, d.Content); err != nil {
		return nil, nil, nil, err
	}
	if err := Validate(d); err != nil {
		return nil, nil, nil, err
	}
	return d, warnings, pending, nil
}

func equalIgnoringIDs(a, b []*Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		y := b[i]
		if x.Type != y.Type || x.Text != y.Text || !reflect.DeepEqual(x.Marks, y.Marks) {
			return false
		}
		for k, v := range x.Attrs {
			other, ok := y.Attrs[k]
			if k != "id" && (!ok || !reflect.DeepEqual(v, other)) {
				return false
			}
		}
		for k, v := range y.Attrs {
			other, ok := x.Attrs[k]
			if k != "id" && (!ok || !reflect.DeepEqual(v, other)) {
				return false
			}
		}
		if !equalIgnoringIDs(x.Content, y.Content) {
			return false
		}
	}
	return true
}

func copyIDs(a, b []*Node) {
	for i, x := range a {
		if isBlock(x) {
			b[i].Attrs["id"] = x.Attrs["id"]
		}
		copyIDs(x.Content, b[i].Content)
	}
}

func dropUnknownRefs(nodes []*Node, known map[string]bool, files FileResolver, dropped *bool) []*Node {
	out := nodes[:0]
	for _, n := range nodes {
		if n.Type == TypeAttachment {
			id := attrString(n, "fileId")
			if !known[id] {
				if files == nil || !files.KnownFile(id) {
					*dropped = true
					continue
				}
				known[id] = true
			}
		}
		if isBlock(n) && len(n.Content) > 0 {
			n.Content = dropUnknownRefs(n.Content, known, files, dropped)
		}
		out = append(out, n)
	}
	return out
}
