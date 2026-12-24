package doc

import (
	"context"
	"errors"
	"fmt"
	"strings"

	fold "golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Sections (AD-31) and the limits checked on agent Markdown before it is
// parsed.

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

// ---- section edits ------------------------------------------------------------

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
// pos (After is End ignoring case). d is changed in place and returned, valid. A Position reference that
// names no heading, or more than one, is a *SectionError.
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

// ---- limits -------------------------------------------------------------------

const (
	// MaxMarkdownBytes caps one Markdown write while bounding parser work. It
	// leaves room for any tree up to the 2 MiB storage limit, also when its
	// HTML blocks are written as base64, a third longer than the HTML.
	MaxMarkdownBytes = 4 << 20
	// MaxNesting is the deepest quotes, lists, toggles and directives of
	// Markdown may nest.
	MaxNesting = 64
	// MaxMarkdownWork bounds delimiter-heavy paragraphs and large numbers of
	// non-code lines, including across a bulk write.
	MaxMarkdownWork int64 = 1 << 30
	// maxOpenBrackets caps the `[`, and the `(`, still open within one
	// block: links that nest or never close cost the parser quadratic time.
	// It is higher than MaxNesting because prose and tables leave some open.
	maxOpenBrackets = 256
	// maxLineMarkers caps the quote and list markers opening any one line,
	// code included.
	maxLineMarkers = 1000
)

// ErrMarkdownTooLarge refuses Markdown over MaxMarkdownBytes.
var ErrMarkdownTooLarge = errors.New("markdown is over the size limit")

// ErrMarkdownTooComplex reports the separate conversion work limit.
var ErrMarkdownTooComplex = errors.New("markdown exceeds the complexity limit")

func tooDeep() *ValidationError {
	return &ValidationError{Path: "markdown", Message: fmt.Sprintf("nested deeper than %d levels", MaxNesting)}
}

// Convert is the conversion of an agent's Markdown into the new tree of old
// (nil for new content): the limits, checked before parsing, then Replace.
// Too much Markdown is ErrMarkdownTooLarge; too deep, or otherwise not a
// valid tree, a *ValidationError.
func Convert(old *Doc, md string, r Resolver) (*Doc, error) {
	d, _, err := ConvertWithWarnings(old, md, r)
	return d, err
}

// ConvertWithWarnings performs the same conversion and reports discarded input.
func ConvertWithWarnings(old *Doc, md string, r Resolver) (*Doc, []string, error) {
	if err := CheckMarkdown(md); err != nil {
		return nil, nil, err
	}
	return ReplaceWithWarnings(old, md, r)
}

// openFence is a fenced code or HTML block the line scan is sure the parser is
// in.
type openFence struct {
	char   byte
	length int
	quotes int // quote markers around it
	gap    int // columns before the first of them
	column int // where the fence starts
	// unsure says an earlier line may have opened a fence that is still open;
	// see certainFence.
	unsure bool
}

// asciiSpace is what the parser counts as blank. A vertical tab or a form feed
// is text to it: counting one as blank here would close a fence, or end a
// paragraph, that the parser keeps open.
const asciiSpace = " \t\n\r"

// CheckMarkdown checks size and nesting without parsing: the parser and the
// converter take time and memory that grow with depth. It reads each line's
// container markers, toggle and directive lines, and the brackets still open
// in a block. Fenced code and HTML do not count, but only where the scan is sure of
// them: reading an ordinary line as code would skip its limits. After a line it
// cannot place, nothing counts as code.
func CheckMarkdown(md string) error {
	_, err := MarkdownWork(md)
	return err
}

// MarkdownWork checks the limits and returns a work estimate that can be
// aggregated across a bulk write before any item is written.
func MarkdownWork(md string) (int64, error) {
	var work int64
	if err := checkMarkdown(md, &work); err != nil {
		return 0, err
	}
	return work, nil
}

func checkMarkdown(md string, work *int64) error {
	if len(md) > MaxMarkdownBytes {
		return ErrMarkdownTooLarge
	}
	md = strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n")
	var (
		fence  *openFence
		unsure bool
		// html holds what would end each raw HTML block the parser may be in
		// ("" for a blank line): a fence inside one opens nothing.
		html = map[string]bool{}
		// containers counts open toggles and directives by quote depth: a
		// closing line closes only one of its own container.
		containers               = map[int]int{}
		open                     int // the sum of containers
		square                   int // `[` still open in this block
		round                    int // `(` still open in this block
		blockBytes, blockMarkers int64
	)
	for line := range strings.SplitSeq(md, "\n") {
		quotes := 0
		if fence != nil {
			quotes = fence.quotes
		}
		p := scanPrefix(line, quotes)
		if p.markers > maxLineMarkers {
			return tooDeep()
		}
		rest := line[p.end:]
		if fence != nil {
			switch {
			case p.leading < fence.quotes, fence.unsure && closesEarlier(rest, fence):
				fence = nil // its quote ended, and the fence with it; or see certainFence
			case fence.quotes > 0 && (p.gap != fence.gap || p.loose > 0 && p.loose <= fence.quotes),
				fence.quotes == 0 && p.indent >= 0 && p.indent < fence.column,
				fence.quotes == 0 && p.tab >= 0 && p.tab < fence.column:
				// Its quote or list item may have ended.
				fence, unsure = nil, true
			case p.quotes != fence.quotes || p.markers != p.quotes || !closesFence(rest, fence):
				continue
			case p.quotes > 0 && p.last <= 4 && p.column == fence.column,
				p.quotes == 0 && (p.column == fence.column || p.column <= 3):
				fence = nil
				continue
			default:
				// Indented too far, perhaps, to close it.
				fence, unsure = nil, true
			}
		}
		// A Markdown inline delimiter may make the parser rescan the rest of
		// its paragraph. Charge the product of paragraph length and delimiter
		// count, plus a fixed charge per line for block/tree processing. This
		// scan precedes conversion and excludes confidently identified fences.
		// An unambiguous ATX heading or list item starts its own block, even
		// without a blank line. A plain prefix excludes indented code and
		// list markers which cannot interrupt a paragraph.
		hashes := len(rest) - len(strings.TrimLeft(rest, "#"))
		heading := hashes > 0 && hashes <= 6 && (hashes == len(rest) || rest[hashes] == ' ' || rest[hashes] == '\t')
		// An empty list marker cannot interrupt a paragraph. Goldmark treats it
		// as continuation text, so it must not reset the paragraph estimate.
		item := p.markers > p.quotes && strings.Trim(rest, asciiSpace) != ""
		if p.plain && len(html) == 0 && (heading || item) {
			blockBytes, blockMarkers = 0, 0
			square, round = 0, 0
		}
		previous := blockBytes * (blockMarkers + 1)
		charged := rest
		if p.markers > p.quotes && !item {
			charged = line
		}
		blockBytes += int64(len(charged) + 1)
		for i := 0; i < len(charged); i++ {
			if charged[i] == '\\' {
				i++
				continue
			}
			if strings.ContainsRune("[]()*_~=`<", rune(charged[i])) {
				blockMarkers++
			}
		}
		*work += 131072 + blockBytes*(blockMarkers+1) - previous
		if strings.Trim(line, asciiSpace) == "" {
			square, round = 0, 0
			blockBytes, blockMarkers = 0, 0
		}
		// An unquoted blank line ends quoted containers; later quotes are
		// siblings, not children of the preceding quote.
		if p.quotes == 0 && strings.Trim(line, asciiSpace) == "" {
			for depth, count := range containers {
				if depth > 0 {
					open -= count
					delete(containers, depth)
				}
			}
		}
		if p.markers > 0 && p.markers+max(0, p.spaces-p.markers)/2+open > MaxNesting {
			return tooDeep()
		}
		if f, ok := opensFence(rest); ok {
			if certainFence(&f, p, unsure, len(html) > 0) {
				fence, square, round = &f, 0, 0
				blockBytes, blockMarkers = 0, 0
				continue
			}
			unsure = true
		}
		if strings.Trim(line, asciiSpace) == "" {
			delete(html, "")
		}
		for end := range html {
			if end != "" && strings.Contains(strings.ToLower(line), end) {
				delete(html, end)
			}
		}
		marker := rest + "\n"
		if strings.HasPrefix(rest, "<") && !detailsOpenRe.MatchString(marker) &&
			!summaryRe.MatchString(marker) && !detailsCloseRe.MatchString(marker) {
			if end := htmlEnd(rest); end == "" || !strings.Contains(strings.ToLower(rest), end) {
				html[end] = true
			}
		}
		switch {
		case detailsOpenRe.MatchString(marker), directiveOpenRe.MatchString(marker):
			containers[p.quotes]++
			open++
			if open+p.markers > MaxNesting {
				return tooDeep()
			}
		case detailsCloseRe.MatchString(marker), directiveCloseRe.MatchString(marker):
			if containers[p.quotes] > 0 {
				containers[p.quotes]--
				open--
			}
		}
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '\\':
				i++
			case '[':
				square++
			case ']':
				square = max(0, square-1)
			case '(':
				round++
			case ')':
				round = max(0, round-1)
			}
			if square > maxOpenBrackets || round > maxOpenBrackets {
				return tooDeep()
			}
		}
		if *work > MaxMarkdownWork {
			return ErrMarkdownTooComplex
		}
	}
	if *work > MaxMarkdownWork {
		return ErrMarkdownTooComplex
	}
	return nil
}

// htmlEnd is what ends the raw HTML block a line starting with "<" may open:
// a string, in lower case, that a line holds, or "" for a blank line.
func htmlEnd(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.HasPrefix(s, "<!--"):
		return "-->"
	case strings.HasPrefix(s, "<?"):
		return "?>"
	case strings.HasPrefix(s, "<![cdata["):
		return "]]>"
	case strings.HasPrefix(s, "<!"):
		return ">"
	}
	for _, tag := range []string{"pre", "script", "style", "textarea"} {
		if strings.HasPrefix(s, "<"+tag) {
			return "</" + tag + ">"
		}
	}
	return ""
}

// linePrefix is what opens a line: quote and list markers and their spacing.
type linePrefix struct {
	end     int // where the line's own content starts
	column  int // the same in columns
	markers int // quote and list markers
	quotes  int // quote markers
	spaces  int // columns of spaces and tabs
	// leading counts the quote markers before any list marker, gap the
	// columns before the first, and loose is the first of the others (from 1)
	// with more than one column before it; 0 for none.
	leading, gap, loose int
	last                int // columns between the last marker and the content
	// indent is the column of the first thing that is neither space nor one of
	// the open fence's quote markers; -1 when there is nothing else.
	indent int
	// tab is the column of the first tab among the spacing, or -1: how far a
	// tab reaches inside containers is not worked out here.
	tab int
	// plain says every marker opens its container wherever it is written: no
	// tab or run of spaces can make code of what follows, no list marker is
	// one that cannot interrupt a paragraph, and no quote sits inside a list.
	plain bool
}

// scanPrefix reads what opens a line, inside a fence that quotes quote
// markers surround (0 outside a fence).
func scanPrefix(line string, quotes int) linePrefix {
	p := linePrefix{plain: true, indent: -1, tab: -1}
	// `- - -` is a rule, not three lists.
	rule := isRule(line)
	for {
		from := p.column
		for p.end < len(line) && (line[p.end] == ' ' || line[p.end] == '\t') {
			if line[p.end] == '\t' {
				if p.tab < 0 {
					p.tab, p.plain = p.column, false
				}
				p.column = p.column/4*4 + 4
			} else {
				p.column++
			}
			p.end++
		}
		gap := p.column - from
		p.spaces += gap
		// Three columns may come first, and one more after a marker.
		wide := gap > 4 || gap > 3 && p.markers == 0
		if wide {
			p.plain = false
		}
		inList := p.markers > p.quotes
		quote := p.end < len(line) && line[p.end] == '>'
		if p.indent < 0 && p.end < len(line) && !(quote && !inList && p.leading < quotes) {
			p.indent = p.column
		}
		if quote {
			if inList {
				p.plain = false
			} else {
				p.leading++
				if p.leading == 1 {
					p.gap = gap
				} else if gap > 1 && p.loose == 0 {
					p.loose = p.leading
				}
			}
			p.markers, p.quotes, p.end, p.column = p.markers+1, p.quotes+1, p.end+1, p.column+1
			continue
		}
		n := listMarker(line[p.end:])
		if rule || n == 0 {
			p.last = gap
			return p
		}
		if n > 1 && line[p.end:p.end+n-1] != "1" {
			p.plain = false
		}
		p.markers, p.end, p.column = p.markers+1, p.end+n, p.column+n
	}
}

// listMarker is the length of the list marker s starts with, or 0.
func listMarker(s string) int {
	n := 0
	switch {
	case s == "":
		return 0
	case s[0] == '-' || s[0] == '*' || s[0] == '+':
		n = 1
	default:
		for n < len(s) && n < 9 && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n == 0 || n == len(s) || s[n] != '.' && s[n] != ')' {
			return 0
		}
		n++
	}
	if n < len(s) && s[n] != ' ' && s[n] != '\t' {
		return 0
	}
	return n
}

// isRule reports whether the line is a thematic break such as `* * *`.
func isRule(line string) bool {
	t := strings.Trim(line, " \t")
	if t == "" || t[0] != '-' && t[0] != '*' {
		return false
	}
	n := 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case t[0]:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

// certainFence places f, the fence the line p opens, and reports whether the
// parser is sure to read it as one. unsure and inHTML say the line may be
// inside code or a raw HTML block that an earlier line opened.
func certainFence(f *openFence, p linePrefix, unsure, inHTML bool) bool {
	// Inside quotes only a fence flush with them is certain: columns there do
	// not tell which list items hold it.
	flush := p.markers == p.quotes && p.loose == 0 && p.last <= 1
	if !p.plain || p.quotes > 0 && !flush || inHTML {
		return false
	}
	f.quotes, f.gap, f.column = p.quotes, p.gap, p.column
	if unsure {
		// A line at the very start opens an HTML block, ending every quote and
		// list before it, unless a fence outside them is still open. Then its
		// lines are that fence's, until one that may close it (closesEarlier):
		// up to there nothing counts either way.
		f.unsure = true
		return f.char == ':' && p.end == 0
	}
	return true
}

// closesEarlier reports whether a line that does not close f may close a fence
// an earlier line opened.
func closesEarlier(s string, f *openFence) bool {
	return !closesFence(s, f) && (strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") || strings.HasPrefix(s, ":::"))
}

func opensFence(s string) (openFence, bool) {
	if n, _, ok := opensHTML(s); ok {
		return openFence{char: ':', length: n}, true
	}
	if s == "" || s[0] != '`' && s[0] != '~' {
		return openFence{}, false
	}
	n := len(s) - len(strings.TrimLeft(s, s[:1]))
	if n < 3 || s[0] == '`' && strings.Contains(s[n:], "`") {
		return openFence{}, false
	}
	return openFence{char: s[0], length: n}, true
}

func closesFence(s string, f *openFence) bool {
	n := len(s) - len(strings.TrimLeft(s, string(f.char)))
	return n >= f.length && strings.Trim(s[n:], asciiSpace) == ""
}
