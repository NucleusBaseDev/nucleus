package doc

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

type inlineCtx int

const (
	ctxPara inlineCtx = iota
	ctxHeading
	ctxTable
)

// prepareInline copies nodes for rendering: whitespace-only text loses its
// delimiter marks, adjacent text with equal marks merges, and leading and
// trailing hard breaks go.
func prepareInline(nodes []*Node) []*Node {
	out := make([]*Node, 0, len(nodes))
	var merged strings.Builder
	merging := false
	flush := func() {
		if merging {
			out[len(out)-1].Text = merged.String()
			merged.Reset()
			merging = false
		}
	}
	for i, n := range nodes {
		c := *n
		if c.Type == TypeText && strings.TrimSpace(c.Text) == "" && !hasCode(&c) {
			c.Marks = spaceMarks(nodes, i)
		}
		if k := len(out) - 1; k >= 0 && c.Type == TypeText && out[k].Type == TypeText && marksEqual(out[k].Marks, c.Marks) {
			if !merging {
				merged.WriteString(out[k].Text)
				merging = true
			}
			merged.WriteString(c.Text)
			continue
		}
		flush()
		out = append(out, &c)
	}
	flush()
	for len(out) > 0 && out[0].Type == TypeHardBreak {
		out = out[1:]
	}
	for len(out) > 0 && out[len(out)-1].Type == TypeHardBreak {
		out = out[:len(out)-1]
	}
	return out
}

// spaceMarks are the marks whitespace-only text at i renders with. Whitespace
// cannot start or end a delimiter mark, so it keeps its delimiter marks only
// when they are exactly the ones both neighbours share; otherwise a shared
// mark would have to close and reopen around it.
func spaceMarks(nodes []*Node, i int) []Mark {
	marks := nodes[i].Marks
	var shared []Mark
	if i > 0 && i+1 < len(nodes) {
		for _, m := range delimMarks(nodes[i-1].Marks) {
			if hasMark(nodes[i+1].Marks, m) {
				shared = append(shared, m)
			}
		}
	}
	if len(shared) > 0 && marksEqual(shared, delimMarks(marks)) {
		return marks
	}
	return slices.DeleteFunc(slices.Clone(marks), func(m Mark) bool {
		_, delim := delimiters[m.Type]
		return delim
	})
}

// writtenMark is an open mark, and whether it is written with `_` instead of
// `*`.
type writtenMark struct {
	Mark
	under bool
}

// inlineWriter renders the inline nodes of one block, opening and closing
// marks between them.
type inlineWriter struct {
	nodes []*Node
	ctx   inlineCtx
	b     strings.Builder
	stack []writtenMark // the open marks
	runs  []delimRun
	// pending is whitespace that ends the last node, written once the marks
	// it cannot stand inside are closed.
	pending string
}

func renderInline(in []*Node, ctx inlineCtx) string {
	w := inlineWriter{nodes: prepareInline(in), ctx: ctx}
	for i := range w.nodes {
		w.node(i)
	}
	w.closeTo(0)
	w.b.WriteString(w.pending)
	out := fixFlanking(w.b.String(), w.runs)
	if ctx == ctxPara {
		return guardReference(out)
	}
	return out
}

// guardReference keeps inline Markdown that is parsed as a paragraph from
// reading as a reference definition. A code span in a link label may contain
// ]:, which at the start of a paragraph the block parser takes for one before
// it parses the code span, discarding the paragraph. An empty link has no
// document content and keeps the following link out of that position.
func guardReference(s string) string {
	if strings.HasPrefix(s, "[") && strings.Contains(s, "]:") {
		return "[]()" + s
	}
	return s
}

// node writes node i, first closing the marks it does not share with the
// node before it.
func (w *inlineWriter) node(i int) {
	n := w.nodes[i]
	marks := stackMarks(n)
	k := 0
	for k < len(w.stack) && hasMark(marks, w.stack[k].Mark) {
		k++
	}
	w.closeTo(k)
	w.b.WriteString(w.pending)
	w.pending = ""

	if a, ok := autolink(w.nodes, i); ok {
		w.b.WriteString("<" + a + ">")
		return
	}
	var open []Mark
	for _, m := range marks {
		if !w.isOpen(m) {
			open = append(open, m)
		}
	}
	// Marks that run further open first, so they close last.
	slices.SortStableFunc(open, func(a, b Mark) int { return runLen(w.nodes, i, b) - runLen(w.nodes, i, a) })
	lead, core, trail := w.splitSpace(i, marks, open)
	w.b.WriteString(escText(lead, w.ctx, w.atLineStart()))
	for _, m := range open {
		w.open(m)
	}
	w.content(n, core)
	w.pending = escText(trail, w.ctx, false)
}

// splitSpace splits the text of node i into the whitespace that must stay
// before the marks it opens, the text itself, and the whitespace that must
// stay after the marks that end with it.
func (w *inlineWriter) splitSpace(i int, marks, open []Mark) (lead, core, trail string) {
	n := w.nodes[i]
	core = n.Text
	if n.Type != TypeText || hasCode(n) {
		return "", core, ""
	}
	if opensDelimiter(open) {
		t := strings.TrimLeftFunc(core, unicode.IsSpace)
		lead, core = core[:len(core)-len(t)], t
	}
	var next []Mark
	if i+1 < len(w.nodes) {
		next = stackMarks(w.nodes[i+1])
	}
	if closesDelimiter(marks, next) {
		t := strings.TrimRightFunc(core, unicode.IsSpace)
		core, trail = t, core[len(t):]
	}
	return lead, core, trail
}

func (w *inlineWriter) atLineStart() bool {
	s := w.b.String()
	return s == "" || s[len(s)-1] == '\n'
}

// closeTo closes the innermost marks until k are open.
func (w *inlineWriter) closeTo(k int) {
	for j := len(w.stack) - 1; j >= k; j-- {
		refBefore(&w.b, w.stack[j].Mark)
		w.delim(w.stack[j], false)
	}
	w.stack = w.stack[:k]
}

func (w *inlineWriter) isOpen(m Mark) bool {
	for i := range w.stack {
		if markEqual(w.stack[i].Mark, m) {
			return true
		}
	}
	return false
}

func (w *inlineWriter) inLink() bool {
	for i := range w.stack {
		if w.stack[i].Type == MarkLink {
			return true
		}
	}
	return false
}

func (w *inlineWriter) open(m Mark) {
	refBefore(&w.b, m)
	if m.Type == MarkLink {
		bangBefore(&w.b)
	}
	wm := writtenMark{Mark: m, under: (m.Type == MarkBold || m.Type == MarkItalic) && w.underscore()}
	w.delim(wm, true)
	w.stack = append(w.stack, wm)
}

// underscore reports whether emphasis opening here is written with `_`.
// Nested emphasis alternates `*` and `_`, and a run right after a closing run
// of the same character switches too, so runs never merge into ambiguous ones
// like `*****`.
func (w *inlineWriter) underscore() bool {
	us := false
	for j := len(w.stack) - 1; j >= 0; j-- {
		if w.stack[j].Type == MarkBold || w.stack[j].Type == MarkItalic {
			us = !w.stack[j].under
			break
		}
	}
	if k := len(w.runs) - 1; k >= 0 && !w.runs[k].open && w.runs[k].end == w.b.Len() {
		last := w.b.String()[w.b.Len()-1]
		if last == '*' && !us || last == '_' && us {
			us = !us
		}
	}
	return us
}

// delim writes the opening or closing delimiter of m.
func (w *inlineWriter) delim(m writtenMark, open bool) {
	var d string
	if open {
		d = openMark(m.Mark)
	} else {
		d = closeMark(m.Mark, w.ctx)
	}
	if m.under {
		d = strings.Repeat("_", len(d))
	}
	if _, ok := delimiters[m.Type]; ok {
		if w.runs == nil {
			w.runs = make([]delimRun, 0, 2) // a run that opens is also closed
		}
		w.runs = append(w.runs, delimRun{w.b.Len(), w.b.Len() + len(d), open})
	}
	w.b.WriteString(d)
}

// content writes the node itself; core is its text without the whitespace
// splitSpace took off.
func (w *inlineWriter) content(n *Node, core string) {
	switch n.Type {
	case TypeText:
		if hasCode(n) {
			w.b.WriteString(codeSpan(core, w.ctx))
		} else {
			w.b.WriteString(escTextIn(core, w.ctx, w.atLineStart(), w.inLink()))
		}
	case TypeHardBreak:
		w.hardBreak()
	case TypePageLink:
		w.ref(n, "nucleus://page/"+attrString(n, "pageId"))
	case TypeSectionLink:
		w.ref(n, "nucleus://page/"+attrString(n, "pageId")+"#"+attrString(n, "blockId"))
	case TypeIssueRef:
		w.ref(n, "nucleus://issue/"+attrString(n, "issueId"))
	}
}

func (w *inlineWriter) hardBreak() {
	switch w.ctx {
	case ctxTable:
		w.b.WriteString("<br>")
	case ctxHeading:
		w.b.WriteString(" ")
	default:
		// A backslash hard break right after an escaped backslash
		// does not parse; that backslash becomes a reference.
		if t := w.b.String(); strings.HasSuffix(t, `\\`) {
			w.b.Reset()
			w.b.WriteString(t[:len(t)-2] + "&#92;")
		}
		w.b.WriteString("\\\n")
	}
}

func (w *inlineWriter) ref(n *Node, href string) {
	bangBefore(&w.b)
	w.b.WriteString(refLink(attrString(n, "text"), href, w.ctx))
}

// bangBefore escapes a `!` written right before a link, which would
// otherwise make it an image.
func bangBefore(b *strings.Builder) {
	s := b.String()
	if !strings.HasSuffix(s, "!") {
		return
	}
	n := len(s) - 1 - len(strings.TrimRight(s[:len(s)-1], `\`))
	if n%2 == 0 { // the `!` is not already escaped
		b.Reset()
		b.WriteString(s[:len(s)-1] + `\!`)
	}
}

// refBefore handles a strike or highlight run written right after an
// escaped `~` or `=`: GFM will not take `~~` or `==` there, so that
// character becomes a numeric reference.
func refBefore(b *strings.Builder, m Mark) {
	if m.Type != MarkStrike && m.Type != MarkHighlight {
		return
	}
	c := delimiters[m.Type][0]
	if s := b.String(); strings.HasSuffix(s, `\`+string(c)) {
		b.Reset()
		b.WriteString(s[:len(s)-2] + fmt.Sprintf("&#%d;", c))
	}
}

// runLen is how many nodes from i on carry m.
func runLen(nodes []*Node, i int, m Mark) int {
	n := 0
	for ; i < len(nodes) && hasMark(nodes[i].Marks, m); i++ {
		n++
	}
	return n
}

func opensDelimiter(open []Mark) bool {
	for _, m := range open {
		if _, ok := delimiters[m.Type]; ok {
			return true
		}
	}
	return false
}

// closesDelimiter reports whether moving from marks cur to next closes a
// delimiter mark.
func closesDelimiter(cur, next []Mark) bool {
	for _, m := range cur {
		if _, ok := delimiters[m.Type]; ok && !hasMark(next, m) {
			return true
		}
	}
	return false
}

// autolink returns the URL when node i is a whole link whose text is its
// http(s) href, which renders as `<href>`.
func autolink(nodes []*Node, i int) (string, bool) {
	n := nodes[i]
	if n.Type != TypeText || len(n.Marks) != 1 || n.Marks[0].Type != MarkLink {
		return "", false
	}
	m := n.Marks[0]
	href := attrOf(m.Attrs, "href")
	if href != n.Text || attrOf(m.Attrs, "title") != "" || strings.ContainsAny(href, "\\&<> |") {
		return "", false
	}
	if !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "https://") {
		return "", false
	}
	for _, j := range []int{i - 1, i + 1} {
		if j >= 0 && j < len(nodes) && hasMark(nodes[j].Marks, m) {
			return "", false
		}
	}
	return href, true
}

func openMark(m Mark) string {
	if m.Type == MarkLink {
		return "["
	}
	return delimiters[m.Type]
}

func closeMark(m Mark, ctx inlineCtx) string {
	if m.Type == MarkLink {
		return "](" + linkDest(attrOf(m.Attrs, "href"), attrOf(m.Attrs, "title"), ctx) + ")"
	}
	return delimiters[m.Type]
}

func refLink(text, href string, ctx inlineCtx) string {
	return "[" + escTextIn(text, ctx, false, true) + "](" + href + ")"
}

// linkDest renders a link destination and optional title.
func linkDest(href, title string, ctx inlineCtx) string {
	var b strings.Builder
	if href == "" {
		b.WriteString("<>")
	}
	for i := 0; i < len(href); i++ {
		switch c := href[i]; c {
		case '\\', '(', ')', '|':
			b.WriteByte('\\')
			b.WriteByte(c)
		case '&':
			if entityRe.MatchString(href[i:]) {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	if title != "" {
		b.WriteString(` "`)
		for i := 0; i < len(title); i++ {
			if c := title[i]; c == '"' || c == '\\' || c == '|' && ctx == ctxTable {
				b.WriteByte('\\')
			}
			b.WriteByte(title[i])
		}
		b.WriteString(`"`)
	}
	return b.String()
}

func codeSpan(code string, ctx inlineCtx) string {
	if ctx == ctxTable {
		code = strings.ReplaceAll(code, "|", `\|`)
	}
	ticks := strings.Repeat("`", longestRun(code, '`')+1)
	// goldmark strips one space from each end unless the content is all
	// blank (spaces and tabs), so only then is no padding needed.
	pad := strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") ||
		(strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.Trim(code, " \t") != "")
	if pad {
		return ticks + " " + code + " " + ticks
	}
	return ticks + code + ticks
}
