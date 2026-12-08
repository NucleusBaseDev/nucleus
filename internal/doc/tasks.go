package doc

import (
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
// more than one, a *TaskError, and then nothing is changed.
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
	changed := false
	for _, n := range targets {
		if attrBool(n, "checked") != checked {
			n.Attrs["checked"] = checked
			changed = true
		}
	}
	return changed, nil
}
