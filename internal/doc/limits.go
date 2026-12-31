// The limits checked on agent Markdown before it is parsed.

package doc

import (
	"errors"
	"fmt"
	"strings"
)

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
	// lineWork is the fixed charge per line, for block and tree processing.
	lineWork = 131072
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
	if len(md) > MaxMarkdownBytes {
		return 0, ErrMarkdownTooLarge
	}
	md = strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n")
	s := limitScan{html: map[string]bool{}, containers: map[int]int{}}
	for line := range strings.SplitSeq(md, "\n") {
		if err := s.line(line); err != nil {
			return 0, err
		}
	}
	// Lines the scan took for code skipped this check.
	if s.work > MaxMarkdownWork {
		return 0, ErrMarkdownTooComplex
	}
	return s.work, nil
}

// limitScan is what CheckMarkdown knows after the lines read so far.
type limitScan struct {
	work  int64
	fence *openFence
	// unsure says a line may have opened a fence the scan could not place.
	unsure bool
	// html holds what would end each raw HTML block the parser may be in
	// ("" for a blank line): a fence inside one opens nothing.
	html map[string]bool
	// containers counts open toggles and directives by quote depth: a
	// closing line closes only one of its own container.
	containers map[int]int
	open       int // the sum of containers
	// longChoices counts the open choice fences of more than three colons:
	// only while there is one can a longer line of colons close anything.
	longChoices int
	block       blockScan
}

// blockScan counts what costs the parser time within one block.
type blockScan struct {
	square         int // `[` still open
	round          int // `(` still open
	bytes, markers int64
}

// line checks one line. The order of the steps decides which limit a line
// over several of them is refused for, and what a line of code still counts
// towards.
func (s *limitScan) line(line string) error {
	quotes := 0
	if s.fence != nil {
		quotes = s.fence.quotes
	}
	p := scanPrefix(line, quotes)
	if p.markers > maxLineMarkers {
		return tooDeep()
	}
	rest := line[p.end:]
	if s.fence != nil && s.readsAsCode(rest, &p) {
		return nil
	}
	s.charge(line, rest, &p)
	blank := strings.Trim(line, asciiSpace) == ""
	if blank {
		s.block = blockScan{}
		if p.quotes == 0 {
			s.closeQuoted()
		}
	}
	if p.markers > 0 && p.markers+max(0, p.spaces-p.markers)/2+s.open > MaxNesting {
		return tooDeep()
	}
	if s.opensCode(rest, &p) {
		return nil
	}
	marker := rest + "\n"
	s.trackHTML(line, rest, marker, blank)
	if !s.trackContainers(marker, &p) || !s.block.countBrackets(rest) {
		return tooDeep()
	}
	if s.work > MaxMarkdownWork {
		return ErrMarkdownTooComplex
	}
	return nil
}

// readsAsCode reports whether the line belongs to the open fence, closing it
// included. When it does not, the fence is no longer open.
func (s *limitScan) readsAsCode(rest string, p *linePrefix) bool {
	f := s.fence
	switch {
	case p.leading < f.quotes, f.unsure && closesEarlier(rest, f):
		s.fence = nil // its quote ended, and the fence with it; or see certainFence
	case f.mayHaveEnded(p):
		s.fence, s.unsure = nil, true
	case p.quotes != f.quotes || p.markers != p.quotes || !closesFence(rest, f):
		return true
	case f.closesAt(p):
		s.fence = nil
		return true
	default:
		// Indented too far, perhaps, to close it.
		s.fence, s.unsure = nil, true
	}
	return false
}

// charge adds the line to the work estimate. A Markdown inline delimiter may
// make the parser rescan the rest of its paragraph, so the charge is the
// product of paragraph length and delimiter count, plus lineWork.
func (s *limitScan) charge(line, rest string, p *linePrefix) {
	// An empty list marker cannot interrupt a paragraph. Goldmark treats it
	// as continuation text, so it must not reset the paragraph estimate.
	item := p.markers > p.quotes && strings.Trim(rest, asciiSpace) != ""
	// An unambiguous ATX heading or list item starts its own block, even
	// without a blank line. A plain prefix excludes indented code and
	// list markers which cannot interrupt a paragraph.
	if p.plain && len(s.html) == 0 && (item || isATXHeading(rest)) {
		s.block = blockScan{}
	}
	b := &s.block
	previous := b.bytes * (b.markers + 1)
	charged := rest
	if p.markers > p.quotes && !item {
		charged = line
	}
	b.bytes += int64(len(charged) + 1)
	b.markers += inlineDelimiters(charged)
	s.work += lineWork + b.bytes*(b.markers+1) - previous
}

func isATXHeading(s string) bool {
	n := len(s) - len(strings.TrimLeft(s, "#"))
	return n > 0 && n <= 6 && (n == len(s) || s[n] == ' ' || s[n] == '\t')
}

// inlineDelimiters counts the unescaped characters that may open or close
// inline Markdown.
func inlineDelimiters(s string) int64 {
	var n int64
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if strings.ContainsRune("[]()*_~=`<", rune(s[i])) {
			n++
		}
	}
	return n
}

// closeQuoted closes the containers inside quotes: an unquoted blank line
// ends them, and later quotes are siblings, not children of the preceding
// quote.
func (s *limitScan) closeQuoted() {
	for depth, count := range s.containers {
		if depth > 0 {
			s.open -= count
			delete(s.containers, depth)
		}
	}
}

// opensCode reports whether the line opens a fence the parser is sure to read
// as one.
func (s *limitScan) opensCode(rest string, p *linePrefix) bool {
	f, ok := opensFence(rest)
	if !ok {
		return false
	}
	if !certainFence(&f, *p, s.unsure, len(s.html) > 0) {
		s.unsure = true
		return false
	}
	s.fence, s.block = &f, blockScan{}
	return true
}

// trackHTML notes the raw HTML blocks the line ends and the one it may open;
// marker is rest as a whole line.
func (s *limitScan) trackHTML(line, rest, marker string, blank bool) {
	if blank {
		delete(s.html, "")
	}
	for end := range s.html {
		if end != "" && strings.Contains(strings.ToLower(line), end) {
			delete(s.html, end)
		}
	}
	if strings.HasPrefix(rest, "<") && !detailsOpenRe.MatchString(marker) &&
		!summaryRe.MatchString(marker) && !detailsCloseRe.MatchString(marker) {
		if end := htmlEnd(rest); end == "" || !strings.Contains(strings.ToLower(rest), end) {
			s.html[end] = true
		}
	}
}

// trackContainers opens or closes the toggle or directive the line marks, and
// reports whether the nesting is still within MaxNesting.
func (s *limitScan) trackContainers(marker string, p *linePrefix) bool {
	long := longChoiceRe.MatchString(marker)
	switch {
	case detailsOpenRe.MatchString(marker), directiveOpenRe.MatchString(marker), long:
		if long {
			s.longChoices++
		}
		s.containers[p.quotes]++
		s.open++
		return s.open+p.markers <= MaxNesting
	case s.longChoices > 0 && longCloseRe.MatchString(marker):
		s.longChoices--
		fallthrough
	case detailsCloseRe.MatchString(marker), directiveCloseRe.MatchString(marker):
		if s.containers[p.quotes] > 0 {
			s.containers[p.quotes]--
			s.open--
		}
	}
	return true
}

// countBrackets follows the brackets of a line, and reports whether those
// still open stay within maxOpenBrackets.
func (b *blockScan) countBrackets(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '[':
			b.square++
		case ']':
			b.square = max(0, b.square-1)
		case '(':
			b.round++
		case ')':
			b.round = max(0, b.round-1)
		}
		if b.square > maxOpenBrackets || b.round > maxOpenBrackets {
			return false
		}
	}
	return true
}
