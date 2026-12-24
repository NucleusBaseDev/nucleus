// Package doc is the Nucleus document model (AD-7..AD-9): the versioned
// block tree, the registry of block, inline and mark types with their
// Markdown projections, and the one converter between the tree and
// canonical Markdown. It is pure: no I/O.
package doc

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"uuid"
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
