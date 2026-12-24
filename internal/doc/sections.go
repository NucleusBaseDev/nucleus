// Sections (AD-31).

package doc

import (
	"strings"

	fold "golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Section is one heading of a tree. Its section is the heading block plus
// every following block, in the same container, up to the next heading of the
// same or higher level. Path is the texts of the headings it sits under and
// its own, joined by PathSeparator.
type Section struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
	Path  string `json:"path"`
}

// PathSeparator joins the heading texts of a section path.
const PathSeparator = " > "

// MaxCandidates caps the candidates a SectionError lists.
const MaxCandidates = 100

// SectionError says a section reference named no heading, or more than one.
// Candidates are the matches when ambiguous, else the tree's sections (at
// most MaxCandidates).
type SectionError struct {
	Ambiguous  bool
	Candidates []Section
}

// Error does not quote the reference: it is page content.
func (e *SectionError) Error() string {
	if e.Ambiguous {
		return "the section matches more than one heading: name it by its id or a longer path"
	}
	return "no heading matches the section"
}

// section is a Section with where its blocks are.
type section struct {
	Section
	// chain holds the heading texts of Path.
	chain  []string
	blocks []*Node
	// parent holds the section's container (nil for the tree itself), and
	// blocks are its content[start:end].
	parent     *Node
	start, end int
}

// walkSections returns every heading of d in document order, those inside
// quotes, callouts, toggles and lists included.
func walkSections(d *Doc) []section {
	var out []section
	type open struct {
		level int
		text  string
	}
	var walk func(parent *Node, nodes []*Node, above []string)
	walk = func(parent *Node, nodes []*Node, above []string) {
		var stack []open // the headings of this container still open
		chain := func() []string {
			c := append([]string(nil), above...)
			for _, o := range stack {
				c = append(c, o.text)
			}
			return c
		}
		for i, n := range nodes {
			if n.Type != TypeHeading {
				if isBlock(n) && len(n.Content) > 0 && isBlock(n.Content[0]) {
					walk(n, n.Content, chain())
				}
				continue
			}
			level, text := attrInt(n, "level", 1), headingText(n)
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, open{level, text})
			end := i + 1
			for end < len(nodes) && !(nodes[end].Type == TypeHeading && attrInt(nodes[end], "level", 1) <= level) {
				end++
			}
			c := chain()
			out = append(out, section{
				Section: Section{ID: attrString(n, "id"), Level: level, Text: text, Path: strings.Join(c, PathSeparator)},
				chain:   c,
				blocks:  nodes[i:end],
				parent:  parent,
				start:   i,
				end:     end,
			})
		}
	}
	walk(nil, d.Content, nil)
	return out
}

// headingText is a heading's text without inline marks, its whitespace
// collapsed.
func headingText(n *Node) string {
	var b strings.Builder
	plainText(n, &b)
	return singleLine(b.String())
}

// Sections is the section index of d.
func Sections(d *Doc) []Section {
	all := walkSections(d)
	out := make([]Section, len(all))
	for i, s := range all {
		out[i] = s.Section
	}
	return out
}

// sectionKey is the form headings and references are compared in: NFC,
// whitespace collapsed (none around ">"), case folded.
func sectionKey(s string) string {
	parts := strings.Split(norm.NFC.String(s), ">")
	for i, p := range parts {
		parts[i] = singleLine(p)
	}
	return norm.NFC.String(fold.Fold().String(strings.Join(parts, ">")))
}

// ResolveSection finds the section ref names: a heading block id, or a
// heading's text, or a path ending in it (`Parent > Child`), ignoring case
// and extra whitespace. It returns the section and its blocks (shared with
// d). No match or more than one is a *SectionError.
func ResolveSection(d *Doc, ref string) (Section, []*Node, error) {
	s, err := resolveSection(d, ref)
	if err != nil {
		return Section{}, nil, err
	}
	return s.Section, s.blocks, nil
}

// resolveSection is ResolveSection with where the section sits.
func resolveSection(d *Doc, ref string) (section, error) {
	all := walkSections(d)
	id := strings.TrimSpace(ref)
	if IsBlockID(strings.ToLower(id)) {
		for _, s := range all {
			if strings.EqualFold(s.ID, id) {
				return s, nil
			}
		}
	}
	want := sectionKey(ref)
	var found []section
	if want != "" {
		for _, s := range all {
			// The heading's text alone, or with any number of its parents.
			for i := range s.chain {
				if sectionKey(strings.Join(s.chain[i:], PathSeparator)) == want {
					found = append(found, s)
					break
				}
			}
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	e := &SectionError{Ambiguous: len(found) > 1}
	if !e.Ambiguous {
		found = all
	}
	e.Candidates = []Section{}
	for _, s := range found[:min(len(found), MaxCandidates)] {
		e.Candidates = append(e.Candidates, s.Section)
	}
	return section{}, e
}
