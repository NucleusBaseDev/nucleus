package doc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
)

// Choice lists: task lists that ask the reader to choose, instead of listing
// work to do. The kind covers a list's own items; a task list nested in one of
// them is a list of its own, with its own kind. In Markdown the kind is a
// fence around the list:
//
//	:::choose-one
//	- [ ] Red
//	- [x] Blue
//	:::

// The kinds of a task list, the values of its attribute `choice`.
const (
	// ChoiceNone is a list of things to do; the attribute is then left out.
	ChoiceNone = ""
	// ChoiceAny lets any number of items be ticked.
	ChoiceAny = "any"
	// ChoiceOne lets one item be ticked at a time.
	ChoiceOne = "one"
)

const choiceFence = "choose-"

func checkChoice(v any) error {
	switch v.(string) {
	case ChoiceNone, ChoiceAny, ChoiceOne:
		return nil
	}
	return fmt.Errorf("must be %q or %q, or left out for a list of things to do", ChoiceOne, ChoiceAny)
}

// maxQuotedItem caps an item's text in a message, in characters.
const maxQuotedItem = 80

func quotedItem(n *Node) string {
	text := taskText(n)
	if r := []rune(text); len(r) > maxQuotedItem {
		text = string(r[:maxQuotedItem]) + "…"
	}
	return fmt.Sprintf("%q", text)
}

// oneChosen refuses a choose-one list, whose items are at path cp, with two
// ticked items: which of them was meant is not for the server to guess.
func oneChosen(n *Node, cp string) error {
	if attrString(n, "choice") != ChoiceOne {
		return nil
	}
	var first *Node
	for i, it := range n.Content {
		switch {
		case !attrBool(it, "checked"):
		case first == nil:
			first = it
		default:
			return &ValidationError{Path: fmt.Sprintf("%s[%d].attrs.checked", cp, i),
				Message: fmt.Sprintf("a choose-one list has one ticked item at most, but %s and %s are both ticked", quotedItem(first), quotedItem(it))}
		}
	}
	return nil
}

// tick sets the items to checked and reports whether any item changed. In a
// choose-one list a ticked item takes the place of the one ticked before; two
// of the items in one such list are refused, and nothing is changed.
func tick(scope, items []*Node, checked bool) (bool, error) {
	changed := false
	set := func(n *Node, to bool) {
		if attrBool(n, "checked") != to {
			n.Attrs["checked"] = to
			changed = true
		}
	}
	if checked {
		lists := map[*Node]*Node{} // item of a choose-one list -> the list
		walkBlocks(scope, func(n *Node) {
			if n.Type == TypeTaskList && attrString(n, "choice") == ChoiceOne {
				for _, it := range n.Content {
					lists[it] = n
				}
			}
		})
		chosen := map[*Node]*Node{} // list -> the item to tick
		for _, it := range items {
			list := lists[it]
			if other := chosen[list]; list != nil && other != nil && other != it {
				return false, &ValidationError{Path: "items",
					Message: fmt.Sprintf("a choose-one list takes one ticked item: tick %s or %s, not both", quotedItem(other), quotedItem(it))}
			}
			chosen[list] = it
		}
		delete(chosen, nil)
		for list, it := range chosen {
			for _, other := range list.Content {
				if other != it {
					set(other, false)
				}
			}
		}
	}
	for _, it := range items {
		set(it, checked)
	}
	return changed, nil
}

// ChoicesDigest identifies what d's choice lists offer and what is ticked in
// them: their kinds, and each item's own text and tick, in document order. ""
// says d has no choice list. The rest of the tree, block ids and formatting
// included, doesn't count.
func ChoicesDigest(d *Doc) string {
	type item struct {
		Text    string
		Checked bool
	}
	type list struct {
		Kind  string
		Items []item
	}
	var lists []list
	walkBlocks(d.Content, func(n *Node) {
		kind := attrString(n, "choice")
		if n.Type != TypeTaskList || kind == ChoiceNone {
			return
		}
		l := list{Kind: kind}
		for _, it := range n.Content {
			l.Items = append(l.Items, item{Text: taskText(it), Checked: attrBool(it, "checked")})
		}
		lists = append(lists, l)
	})
	if lists == nil {
		return ""
	}
	b, err := json.Marshal(lists)
	if err != nil {
		panic("doc: encoding choices: " + err.Error()) // Strings and booleans always encode.
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ---- Markdown ---------------------------------------------------------------

// renderChoice renders a choice list between its fence lines; in is where the
// fence is.
func renderChoice(n *Node, kind string, in container) string {
	return ":::" + choiceFence + kind + "\n" + renderList(n, false, in.in(false).in(true)) + "\n:::"
}

var (
	longChoiceRe = regexp.MustCompile(`^(:{4,})(` + choiceFence + `(?:one|any))(?:\{([^}\n]*)\})?[ \t]*\r?\n?$`)
	longCloseRe  = regexp.MustCompile(`^(:{4,})[ \t]*\r?\n?$`)
)

// openChoices is the stack of fences open since the outermost choice fence, as
// their numbers of colons: a longer closing line is one only among them.
var openChoices = parser.NewContextKey()

func choiceStack(pc parser.Context) []int {
	stack, _ := pc.Get(openChoices).([]int)
	return stack
}

// longChoiceMarker reads a choice fence of more than three colons; nil for any
// other line.
func longChoiceMarker(line []byte, pc parser.Context) *markerNode {
	if m := longChoiceRe.FindSubmatch(line); m != nil {
		return &markerNode{marker: markDirectiveOpen, text: string(m[2]), attrs: string(m[3]), fence: len(m[1])}
	}
	if m := longCloseRe.FindSubmatch(line); m != nil && len(choiceStack(pc)) > 0 {
		return &markerNode{marker: markDirectiveClose, fence: len(m[1])}
	}
	return nil
}

// trackChoice keeps the stack of open choice fences.
func trackChoice(n *markerNode, pc parser.Context) {
	stack := choiceStack(pc)
	switch {
	case n.marker == markDirectiveOpen && (len(stack) > 0 || choiceKind(n.text) != ChoiceNone):
		pc.Set(openChoices, append(stack, n.fence))
	case n.marker == markDirectiveClose && len(stack) > 0:
		pc.Set(openChoices, stack[:len(stack)-1])
	}
}

// choiceKind is the kind a directive's name gives a list, ChoiceNone for any
// other directive.
func choiceKind(name string) string {
	switch kind := strings.TrimPrefix(name, choiceFence); {
	case kind == name:
	case kind == ChoiceOne, kind == ChoiceAny:
		return kind
	}
	return ChoiceNone
}

// choice converts a choice fence, whose body ends at the marker end (nil when
// it is never closed). A fence around anything but one task list is refused:
// dropping it would turn a question into work to do.
func (c *conv) choice(m *markerNode, body []ast.Node, end *markerNode) []*Node {
	if end == nil || end.fence < m.fence {
		c.refuse("a :::%s fence is not closed: end it with a line of %d colons after the list", m.text, m.fence)
		return nil
	}
	if strings.TrimSpace(m.attrs) != "" {
		c.warn("choice_attributes_dropped")
	}
	blocks := c.nested(body)
	if len(blocks) != 1 || blocks[0].Type != TypeTaskList || attrString(blocks[0], "choice") != ChoiceNone {
		c.refuse("a :::%s fence holds one checklist and nothing else: lines that start with \"- [ ]\" or \"- [x]\"", m.text)
		return nil
	}
	blocks[0].Attrs["choice"] = choiceKind(m.text)
	return blocks
}
