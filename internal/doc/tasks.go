package doc

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"

	fold "golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Task items (checkbox list items), ticked one at a time without rewriting
// the rest of the tree.

// TaskRef names a task item: by N, its 1-based position among the task items
// in scope (in document order, nested ones included), or by Text, its plain
// text compared after collapsing whitespace and ignoring case. N wins when
// both are given.
type TaskRef struct {
	N    int    `json:"n,omitempty"`
	Text string `json:"text,omitempty"`
}

// TaskItem is one task item in scope, as a TaskError lists it.
type TaskItem struct {
	N       int    `json:"n"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

// TaskError says some TaskRefs named no task item, or more than one. Items
// lists the task items in scope (at most MaxCandidates).
type TaskError struct {
	// Unknown are the references (as given) that named no item; Ambiguous
	// those whose text names more than one.
	Unknown   []TaskRef
	Ambiguous []TaskRef
	Items     []TaskItem
}

func (e *TaskError) Error() string {
	if len(e.Unknown) == 0 {
		return "a task item's text matches more than one item: name it by its number"
	}
	return "no task item matches"
}

// taskItems lists the task items among nodes in document order.
func taskItems(nodes []*Node) []*Node {
	var out []*Node
	walkBlocks(nodes, func(n *Node) {
		if n.Type == TypeTaskItem {
			out = append(out, n)
		}
	})
	return out
}

// CountStoredTaskItems is CountTaskItems on a stored tree, made for counting
// in hundreds of them: it decodes only the top-level blocks with a heading or
// a task item in them, since no other block says where a section is or adds to
// the count, and it doesn't validate the tree.
func CountStoredTaskItems(content []byte, section string) (done, total int, err error) {
	if !bytes.Contains(content, quotedTaskItem) {
		return 0, 0, nil
	}
	blocks, err := storedBlocks(content)
	if err != nil {
		return 0, 0, err
	}
	done, total = CountTaskItems(taskDoc(blocks), section)
	return done, total, nil
}

// storedBlock is a top-level block of a stored tree. Its node is decoded only
// when it has a heading or a task item in it.
type storedBlock struct {
	raw  json.RawMessage
	node *Node
}

// decoded is the block's node, decoded now if it wasn't.
func (b storedBlock) decoded() (*Node, error) {
	if b.node != nil {
		return b.node, nil
	}
	var n Node
	err := json.Unmarshal(b.raw, &n)
	return &n, err
}

func storedBlocks(content []byte) ([]storedBlock, error) {
	var stored struct {
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(content, &stored); err != nil {
		return nil, err
	}
	out := make([]storedBlock, len(stored.Content))
	for k, raw := range stored.Content {
		out[k].raw = raw
		if !bytes.Contains(raw, quotedHeading) && !bytes.Contains(raw, quotedTaskItem) {
			continue
		}
		var err error
		if out[k].node, err = out[k].decoded(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// taskDoc is the tree of the decoded blocks alone.
func taskDoc(blocks []storedBlock) *Doc {
	d := &Doc{SchemaVersion: SchemaVersion}
	for _, b := range blocks {
		if b.node != nil {
			d.Content = append(d.Content, b.node)
		}
	}
	return d
}

// OnlyTicksDiffer reports whether two stored trees are the same but for which
// task items of the section named by section are checked. It decodes the blocks
// that CountStoredTaskItems does, and of the others only one that differs.
func OnlyTicksDiffer(a, b []byte, section string) (bool, error) {
	before, err := storedBlocks(a)
	if err != nil {
		return false, err
	}
	after, err := storedBlocks(b)
	if err != nil || len(before) != len(after) {
		return false, err
	}
	clearTicks(taskDoc(before), section)
	clearTicks(taskDoc(after), section)
	for k := range before {
		if bytes.Equal(before[k].raw, after[k].raw) {
			continue
		}
		was, err := before[k].decoded()
		if err != nil {
			return false, err
		}
		is, err := after[k].decoded()
		if err != nil || !reflect.DeepEqual(was, is) {
			return false, err
		}
	}
	return true, nil
}

// clearTicks takes the checked state off the section's task items.
func clearTicks(d *Doc, section string) {
	s, err := resolveSection(d, section)
	if err != nil {
		return
	}
	for _, n := range taskItems(s.blocks) {
		delete(n.Attrs, "checked")
	}
}

// How a node's type stands in a stored tree.
var (
	quotedHeading  = []byte(`"` + TypeHeading + `"`)
	quotedTaskItem = []byte(`"` + TypeTaskItem + `"`)
)

// CountTaskItems counts the task items of the section named by section, as
// SetTaskItems finds them, and those that are checked. A section that names no
// heading, or more than one, has none.
func CountTaskItems(d *Doc, section string) (done, total int) {
	s, err := resolveSection(d, section)
	if err != nil {
		return 0, 0
	}
	items := taskItems(s.blocks)
	for _, n := range items {
		if attrBool(n, "checked") {
			done++
		}
	}
	return done, len(items)
}

// taskText is a task item's own text, without nested lists, on one line.
func taskText(n *Node) string {
	var b strings.Builder
	for _, c := range n.Content {
		switch c.Type {
		case TypeBulletList, TypeOrderedList, TypeTaskList:
			continue
		}
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		plainText(c, &b)
	}
	return singleLine(b.String())
}

func taskKey(s string) string {
	return norm.NFC.String(fold.Fold().String(norm.NFC.String(singleLine(s))))
}

// SetTaskItems sets the checked state of the task items refs name, among the
// task items of the section named by section (AD-31), or of the whole tree
// when section is "". It changes d in place and reports whether any item
// changed: setting an item to the state it has changes nothing. A section
// that names no heading is a *SectionError; references that name no item, or
// more than one, a *TaskError; two items to tick in one choose-one list a
// *ValidationError; and then nothing is changed.
func SetTaskItems(d *Doc, section string, refs []TaskRef, checked bool) (bool, error) {
	scope := d.Content
	if section != "" {
		s, err := resolveSection(d, section)
		if err != nil {
			return false, err
		}
		scope = s.blocks
	}
	items := taskItems(scope)
	keys := make([]string, len(items))
	for i, n := range items {
		keys[i] = taskKey(taskText(n))
	}
	var targets []*Node
	e := &TaskError{}
	for _, ref := range refs {
		if ref.N != 0 {
			if ref.N < 1 || ref.N > len(items) {
				e.Unknown = append(e.Unknown, ref)
				continue
			}
			targets = append(targets, items[ref.N-1])
			continue
		}
		want := taskKey(ref.Text)
		var found []*Node
		for i, k := range keys {
			if want != "" && k == want {
				found = append(found, items[i])
			}
		}
		switch len(found) {
		case 0:
			e.Unknown = append(e.Unknown, ref)
		case 1:
			targets = append(targets, found[0])
		default:
			e.Ambiguous = append(e.Ambiguous, ref)
		}
	}
	if len(e.Unknown) > 0 || len(e.Ambiguous) > 0 {
		e.Items = []TaskItem{}
		for i, n := range items[:min(len(items), MaxCandidates)] {
			e.Items = append(e.Items, TaskItem{N: i + 1, Text: taskText(n), Checked: attrBool(n, "checked")})
		}
		return false, e
	}
	return tick(scope, targets, checked)
}
