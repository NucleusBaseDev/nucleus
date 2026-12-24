// How CheckMarkdown reads one line: the markers that open it, and the fences
// and raw HTML it may open or close.

package doc

import (
	"strings"
)

// asciiSpace is what the parser counts as blank. A vertical tab or a form feed
// is text to it: counting one as blank here would close a fence, or end a
// paragraph, that the parser keeps open.
const asciiSpace = " \t\n\r"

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
		gap := p.skipSpacing(line)
		inList := p.markers > p.quotes
		quote := p.end < len(line) && line[p.end] == '>'
		if p.indent < 0 && p.end < len(line) && !(quote && !inList && p.leading < quotes) {
			p.indent = p.column
		}
		if quote {
			p.addQuote(gap, inList)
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

// skipSpacing moves past spaces and tabs, and returns their width in columns.
func (p *linePrefix) skipSpacing(line string) int {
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
	if gap > 4 || gap > 3 && p.markers == 0 {
		p.plain = false
	}
	return gap
}

// addQuote moves past a quote marker that gap columns come before.
func (p *linePrefix) addQuote(gap int, inList bool) {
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

// mayHaveEnded reports whether the quote or list item around the fence may
// have ended before the line p opens.
func (f *openFence) mayHaveEnded(p *linePrefix) bool {
	if f.quotes > 0 {
		return p.gap != f.gap || p.loose > 0 && p.loose <= f.quotes
	}
	return p.indent >= 0 && p.indent < f.column || p.tab >= 0 && p.tab < f.column
}

// closesAt reports whether a closing line p opens is sure to be read as one.
func (f *openFence) closesAt(p *linePrefix) bool {
	if p.quotes > 0 {
		return p.last <= 4 && p.column == f.column
	}
	return p.column == f.column || p.column <= 3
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
