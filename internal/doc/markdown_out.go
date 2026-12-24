package doc

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ToMarkdown renders d as canonical Markdown (AD-8): `-` bullets, ATX
// headings, `**` bold, `*` italic, fences longer than any backtick run in
// the code, and escaping that makes FromMarkdown(ToMarkdown(d)) equal d
// apart from ids. Empty paragraphs and leading or trailing hard breaks have
// no Markdown form and are dropped. d is assumed valid (see Validate).
func ToMarkdown(d *Doc) string {
	out := renderBlocks(d.Content, container{})
	if out == "" {
		return ""
	}
	return out + "\n"
}

// renderBlocks renders flow blocks separated by blank lines.
func renderBlocks(nodes []*Node, in container) string {
	var b strings.Builder
	var prev *Node
	prevAlt := false
	for _, n := range nodes {
		s, alt := renderBlock(n, prev, prevAlt, in)
		if b.Len() > 0 || prev != nil {
			b.WriteString("\n\n")
		}
		b.WriteString(s)
		prev, prevAlt = n, alt
	}
	return b.String()
}

// renderBlock renders one flow block. alt reports whether a list used its
// alternate marker; adjacent lists of the same type alternate markers so
// they stay separate lists.
func renderBlock(n, prev *Node, prevAlt bool, in container) (string, bool) {
	sameAsPrev := prev != nil && prev.Type == n.Type
	switch n.Type {
	case TypeParagraph:
		if s := renderInline(n.Content, ctxPara); s != "" {
			return s, false
		}
		return emptyMark, false
	case TypeHeading:
		h := strings.Repeat("#", attrInt(n, "level", 1))
		if s := renderInline(n.Content, ctxHeading); s != "" {
			h += " " + s
		}
		return h, false
	case TypeBulletList, TypeTaskList:
		alt := sameAsPrev && !prevAlt
		marker := "-"
		if alt {
			marker = "*"
		}
		items := make([]string, 0, len(n.Content))
		for _, it := range n.Content {
			items = append(items, renderItem(it, marker, in.in(true)))
		}
		return strings.Join(items, "\n"), alt
	case TypeOrderedList:
		alt := sameAsPrev && !prevAlt
		delim := "."
		if alt {
			delim = ")"
		}
		start := attrInt(n, "start", 1)
		items := make([]string, 0, len(n.Content))
		for i, it := range n.Content {
			items = append(items, renderItem(it, fmt.Sprintf("%d%s", start+i, delim), in.in(true)))
		}
		return strings.Join(items, "\n"), alt
	case TypeBlockquote:
		return quote(renderBlocks(n.Content, in.in(true))), false
	case TypeCallout:
		t := attrString(n, "type")
		if t == "" {
			t = "NOTE"
		}
		head := "[!" + t + "]"
		body := renderBlocks(n.Content, in.in(true))
		switch {
		case body == "":
			return quote(head), false
		case firstRendered(n.Content) == TypeParagraph:
			return quote(head + "\n" + body), false
		default:
			return quote(head + "\n\n" + body), false
		}
	case TypeToggle:
		var summary []*Node
		body := n.Content
		if len(body) > 0 && body[0].Type == TypeToggleSummary {
			summary, body = body[0].Content, body[1:]
		}
		s := "<details>\n<summary>" + renderInline(summary, ctxHeading) + "</summary>\n"
		if b := renderBlocks(body, in.in(false)); b != "" {
			s += "\n" + b + "\n\n"
		}
		return s + "</details>", false
	case TypeHorizontalRule:
		return "---", false
	case TypeCodeBlock:
		return renderCode(n), false
	case TypeHTMLBlock:
		var source string
		if len(n.Content) > 0 {
			source = n.Content[0].Text
		}
		return renderHTML(source, in), false
	case TypeTable:
		return renderTable(n), false
	case TypeImage:
		return "!" + "[" + escText(attrString(n, "alt"), ctxPara, false) + "](" + linkDest(attrString(n, "src"), attrString(n, "title"), ctxPara) + ")", false
	case TypeAttachment:
		id := attrString(n, "fileId")
		return ":::attachment{id=" + id + "}\n[attachment](nucleus://file/" + id + ") (read-only)\n:::", false
	case TypeVideoEmbed:
		return attrString(n, "url"), false
	}
	panic("doc: ToMarkdown has no rendering for block type " + n.Type)
}

// emptyMark is the Markdown of an empty paragraph or list item: a line
// holding only a no-break space, which reads back as the empty block.
const emptyMark = "&nbsp;"

// firstRendered is the type of the first block renderBlocks will emit.
func firstRendered(nodes []*Node) string {
	if len(nodes) == 0 {
		return ""
	}
	return nodes[0].Type
}

// renderItem renders a list or task item under marker (`-`, `*`, `3.`); in
// counts the item itself.
func renderItem(it *Node, marker string, in container) string {
	blocks := it.Content
	head := marker + " "
	var first string
	if it.Type == TypeTaskItem {
		box := "[ ]"
		if attrBool(it, "checked") {
			box = "[x]"
		}
		first = box
		if len(blocks) > 0 && blocks[0].Type == TypeParagraph {
			s, _ := renderBlock(blocks[0], nil, false, in)
			first += " " + s
			blocks = blocks[1:]
		}
	}
	var b strings.Builder
	b.WriteString(first)
	var prev *Node
	prevAlt := false
	prevPara := it.Type == TypeTaskItem
	for i, c := range blocks {
		s, alt := renderBlock(c, prev, prevAlt, in)
		if c.Type == TypeHorizontalRule && i == 0 && first == "" {
			// `- ---` and `* ***` would read as one rule.
			s = "***"
			if marker == "*" {
				s = "---"
			}
		}
		if b.Len() > 0 {
			if prevPara && interruptsParagraph(c) {
				b.WriteString("\n")
			} else {
				b.WriteString("\n\n")
			}
		}
		b.WriteString(s)
		prev, prevAlt = c, alt
		prevPara = c.Type == TypeParagraph
	}
	body := b.String()
	if body == "" {
		return head + emptyMark
	}
	return indentLines(body, head, strings.Repeat(" ", len(head)))
}

// interruptsParagraph reports whether a list n directly after a paragraph
// line in a list item starts a nested list rather than continuing the text.
func interruptsParagraph(n *Node) bool {
	switch n.Type {
	case TypeBulletList, TypeTaskList:
		return true
	case TypeOrderedList:
		return attrInt(n, "start", 1) == 1
	}
	return false
}

// indentLines prefixes the first line with first and later non-empty lines
// with rest.
func indentLines(s, first, rest string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		switch {
		case i == 0:
			lines[i] = first + l
		case l != "":
			lines[i] = rest + l
		}
	}
	return strings.Join(lines, "\n")
}

func quote(s string) string {
	if s == "" {
		return ">"
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l == "" {
			lines[i] = ">"
		} else {
			lines[i] = "> " + l
		}
	}
	return strings.Join(lines, "\n")
}

func longestRun(s string, c byte) int {
	best, cur := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			cur++
			best = max(best, cur)
		} else {
			cur = 0
		}
	}
	return best
}

func renderCode(n *Node) string {
	var code string
	if len(n.Content) > 0 {
		code = n.Content[0].Text
	}
	fence := strings.Repeat("`", max(3, longestRun(code, '`')+1))
	s := fence + attrString(n, "language") + "\n"
	if code != "" {
		s += code + "\n"
	}
	return s + fence
}

func renderTable(n *Node) string {
	var b strings.Builder
	for i, row := range n.Content {
		cells := make([]string, len(row.Content))
		for j, c := range row.Content {
			cells[j] = renderInline(c.Content, ctxTable)
		}
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |")
		if i == 0 {
			b.WriteString("\n|" + strings.Repeat(" --- |", len(cells)))
		}
	}
	return b.String()
}

type inlineCtx int

const (
	ctxPara inlineCtx = iota
	ctxHeading
	ctxTable
)

// delimiter marks wrap text in a symmetric delimiter and cannot start or end
// with whitespace.
var delimiters = map[string]string{MarkBold: "**", MarkItalic: "*", MarkStrike: "~~", MarkHighlight: "=="}

func hasMark(ms []Mark, m Mark) bool {
	for _, x := range ms {
		if markEqual(x, m) {
			return true
		}
	}
	return false
}

func markEqual(a, b Mark) bool {
	if a.Type != b.Type {
		return false
	}
	if a.Type != MarkLink {
		return true
	}
	return attrOf(a.Attrs, "href") == attrOf(b.Attrs, "href") && attrOf(a.Attrs, "title") == attrOf(b.Attrs, "title")
}

func attrOf(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func marksEqual(a, b []Mark) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !markEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// stackMarks are a node's marks other than code, which renders as a code
// span around the node's own text.
func stackMarks(n *Node) []Mark {
	var out []Mark
	for _, m := range n.Marks {
		if m.Type != MarkCode {
			out = append(out, m)
		}
	}
	return out
}

func hasCode(n *Node) bool {
	for _, m := range n.Marks {
		if m.Type == MarkCode {
			return true
		}
	}
	return false
}

func delimMarks(ms []Mark) []Mark {
	var out []Mark
	for _, m := range ms {
		if _, ok := delimiters[m.Type]; ok {
			out = append(out, m)
		}
	}
	return out
}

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
			// Whitespace cannot start or end a delimiter mark, so it keeps
			// its delimiter marks only when they are exactly the ones both
			// neighbours share; otherwise a shared mark would have to close
			// and reopen around it.
			var shared []Mark
			if i > 0 && i+1 < len(nodes) {
				for _, m := range delimMarks(nodes[i-1].Marks) {
					if hasMark(nodes[i+1].Marks, m) {
						shared = append(shared, m)
					}
				}
			}
			keep := slices.DeleteFunc(slices.Clone(c.Marks), func(m Mark) bool {
				_, delim := delimiters[m.Type]
				return delim
			})
			if len(shared) > 0 && marksEqual(shared, delimMarks(c.Marks)) {
				keep = c.Marks
			}
			c.Marks = keep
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

func renderInline(in []*Node, ctx inlineCtx) string {
	nodes := prepareInline(in)
	var b strings.Builder
	var stack []Mark
	var under []bool // stack[i] is written with `_` instead of `*`
	var runs []delimRun
	pending := ""
	delim := func(m Mark, open, us bool) {
		d := closeMark(m, ctx)
		if open {
			d = openMark(m)
		}
		if us {
			d = strings.Repeat("_", len(d))
		}
		if _, ok := delimiters[m.Type]; ok {
			runs = append(runs, delimRun{b.Len(), b.Len() + len(d), open})
		}
		b.WriteString(d)
	}
	atLineStart := func() bool {
		s := b.String()
		return s == "" || s[len(s)-1] == '\n'
	}
	for i, n := range nodes {
		marks := stackMarks(n)
		k := 0
		for k < len(stack) && hasMark(marks, stack[k]) {
			k++
		}
		for j := len(stack) - 1; j >= k; j-- {
			refBefore(&b, stack[j])
			delim(stack[j], false, under[j])
		}
		stack, under = stack[:k], under[:k]
		b.WriteString(pending)
		pending = ""

		if a, ok := autolink(nodes, i); ok {
			b.WriteString("<" + a + ">")
			continue
		}
		var open []Mark
		for _, m := range marks {
			if !hasMark(stack, m) {
				open = append(open, m)
			}
		}
		// Marks that run further open first, so they close last.
		slices.SortStableFunc(open, func(a, b Mark) int { return runLen(nodes, i, b) - runLen(nodes, i, a) })
		lead, core, trail := "", n.Text, ""
		if n.Type == TypeText && !hasCode(n) {
			if opensDelimiter(open) {
				t := strings.TrimLeftFunc(core, unicode.IsSpace)
				lead, core = core[:len(core)-len(t)], t
			}
			var next []Mark
			if i+1 < len(nodes) {
				next = stackMarks(nodes[i+1])
			}
			if closesDelimiter(marks, next) {
				t := strings.TrimRightFunc(core, unicode.IsSpace)
				core, trail = t, core[len(t):]
			}
		}
		b.WriteString(escText(lead, ctx, atLineStart()))
		for _, m := range open {
			refBefore(&b, m)
			if m.Type == MarkLink {
				bangBefore(&b)
			}
			us := false
			if m.Type == MarkBold || m.Type == MarkItalic {
				// Nested emphasis alternates `*` and `_`, and a run right
				// after a closing run of the same character switches too,
				// so runs never merge into ambiguous ones like `*****`.
				for j := len(stack) - 1; j >= 0; j-- {
					if stack[j].Type == MarkBold || stack[j].Type == MarkItalic {
						us = !under[j]
						break
					}
				}
				if k := len(runs) - 1; k >= 0 && !runs[k].open && runs[k].end == b.Len() {
					last := b.String()[b.Len()-1]
					if last == '*' && !us || last == '_' && us {
						us = !us
					}
				}
			}
			delim(m, true, us)
			stack, under = append(stack, m), append(under, us)
		}
		switch n.Type {
		case TypeText:
			if hasCode(n) {
				b.WriteString(codeSpan(core, ctx))
			} else {
				b.WriteString(escTextIn(core, ctx, atLineStart(), inLink(stack)))
			}
		case TypeHardBreak:
			switch ctx {
			case ctxTable:
				b.WriteString("<br>")
			case ctxHeading:
				b.WriteString(" ")
			default:
				// A backslash hard break right after an escaped backslash
				// does not parse; that backslash becomes a reference.
				if t := b.String(); strings.HasSuffix(t, `\\`) {
					b.Reset()
					b.WriteString(t[:len(t)-2] + "&#92;")
				}
				b.WriteString("\\\n")
			}
		case TypePageLink:
			bangBefore(&b)
			b.WriteString(refLink(attrString(n, "text"), "nucleus://page/"+attrString(n, "pageId"), ctx))
		case TypeSectionLink:
			bangBefore(&b)
			b.WriteString(refLink(attrString(n, "text"), "nucleus://page/"+attrString(n, "pageId")+"#"+attrString(n, "blockId"), ctx))
		case TypeIssueRef:
			bangBefore(&b)
			b.WriteString(refLink(attrString(n, "text"), "nucleus://issue/"+attrString(n, "issueId"), ctx))
		}
		pending = escText(trail, ctx, false)
	}
	for j := len(stack) - 1; j >= 0; j-- {
		refBefore(&b, stack[j])
		delim(stack[j], false, under[j])
	}
	b.WriteString(pending)
	out := fixFlanking(b.String(), runs)
	// A code span in a link label may contain ]:. At paragraph start the
	// block parser mistakes it for a reference definition before parsing the
	// code span, discarding the paragraph. An empty link has no document
	// content and keeps the following link out of that block-parser position.
	if ctx == ctxPara && strings.HasPrefix(out, "[") && strings.Contains(out, "]:") {
		out = "[]()" + out
	}
	return out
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

type delimRun struct {
	start, end int
	open       bool
}

func isPunctRune(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// flankingEscape is one word character, at a byte offset of the original
// string, written as a numeric character reference.
type flankingEscape struct {
	r     rune
	width int
}

// fixFlanking makes every delimiter run open or close as intended. A run
// between a word character and punctuation, as in `a**(b)**c`, cannot open
// (or close) under CommonMark's flanking rules, so the word character
// becomes a numeric character reference, which counts as punctuation.
//
// Corrections are recorded against the original string and written once,
// by one builder pass at the end: no correction copies the string (BEN-7).
// Each correction is the leftmost one still needed, as if the string had
// been rewritten after every earlier one; only the groups beside a
// correction can change, so the search resumes at the group before it.
func fixFlanking(s string, runs []delimRun) string {
	pos, r, width, at := flankingFixFrom(s, runs, nil, 0)
	if pos < 0 {
		return s
	}
	escaped := map[int]flankingEscape{}
	// A few hundred corrections are cheaper found one by one than by
	// indexing every delimiter group; past that, or when many are clearly
	// pending, the indexed pass finishes from the same corrections.
	const denseHandoff = 256
	for count := 0; count < denseHandoff; count++ {
		escaped[pos] = flankingEscape{r, width}
		pos, r, width, at = flankingFixFrom(s, runs, escaped, groupBefore(s, runs, at))
		if pos < 0 {
			return writeEscapes(s, escaped)
		}
		if count+1 == 64 && flankingManyPendingEscaped(s, runs, escaped, 128) {
			break
		}
	}
	return fixFlankingDense(s, runs, escaped)
}

// groupBefore is the index of the first run of the delimiter group before
// the group that starts at run i (0 when there is none).
func groupBefore(s string, runs []delimRun, i int) int {
	if i == 0 {
		return 0
	}
	j := i - 1
	for j > 0 && runs[j].start == runs[j-1].end && s[runs[j].start] == s[runs[j-1].start] {
		j--
	}
	return j
}

// writeEscapes writes s with its escaped characters as references.
func writeEscapes(s string, escaped map[int]flankingEscape) string {
	if len(escaped) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8*len(escaped))
	last := 0
	positions := make([]int, 0, len(escaped))
	for p := range escaped {
		positions = append(positions, p)
	}
	slices.Sort(positions)
	for _, p := range positions {
		e := escaped[p]
		b.WriteString(s[last:p])
		b.WriteString("&#")
		b.WriteString(strconv.Itoa(int(e.r)))
		b.WriteByte(';')
		last = p + e.width
	}
	b.WriteString(s[last:])
	return b.String()
}

// flankingManyPending counts currently invalid groups only up to limit. It
// selects the dense path early when another correction is unlikely to be the
// last; the hard handoff above bounds work even when neighbor effects hide
// fixes.
func flankingManyPending(s string, runs []delimRun, limit int) bool {
	return flankingManyPendingEscaped(s, runs, nil, limit)
}

func flankingManyPendingEscaped(s string, runs []delimRun, escaped map[int]flankingEscape, limit int) bool {
	for i := 0; i < len(runs); {
		j := i + 1
		for j < len(runs) && runs[j].start == runs[j-1].end && s[runs[j].start] == s[runs[i].start] {
			j++
		}
		if pos, _, _, _ := flankingFixFrom(s, runs[i:j], escaped, 0); pos >= 0 {
			limit--
			if limit == 0 {
				return true
			}
		}
		i = j
	}
	return false
}

// fixFlankingDense finds every remaining correction with an index of the
// delimiter groups, starting from the corrections already made (escaped,
// which it may extend), and writes the result once.
func fixFlankingDense(s string, runs []delimRun, escaped map[int]flankingEscape) string {
	type group struct {
		start, end              int
		needOpen, needClose     bool
		before, after           rune
		beforeWidth, afterWidth int
	}
	groups := make([]group, 0, len(runs))
	adjacent := make(map[int][]int)
	for i := 0; i < len(runs); i++ {
		g := group{start: runs[i].start, end: runs[i].end, needOpen: runs[i].open, needClose: !runs[i].open}
		for i+1 < len(runs) && runs[i+1].start == g.end && s[runs[i+1].start] == s[g.start] {
			i++
			g.end = runs[i].end
			g.needOpen = g.needOpen || runs[i].open
			g.needClose = g.needClose || !runs[i].open
		}
		g.before, g.beforeWidth = utf8.DecodeLastRuneInString(s[:g.start])
		g.after, g.afterWidth = utf8.DecodeRuneInString(s[g.end:])
		idx := len(groups)
		groups = append(groups, g)
		if g.beforeWidth > 0 {
			p := g.start - g.beforeWidth
			adjacent[p] = append(adjacent[p], idx)
		}
		if g.afterWidth > 0 {
			adjacent[g.end] = append(adjacent[g.end], idx)
		}
	}
	if len(groups) == 0 {
		return writeEscapes(s, escaped)
	}
	if escaped == nil {
		escaped = make(map[int]flankingEscape)
	}
	queue := make([]int, len(groups))
	queued := make([]bool, len(groups))
	for i := range queue {
		queue[i] = i
		queued[i] = true
	}
	push := func(i int) {
		if queued[i] {
			return
		}
		queued[i] = true
		queue = append(queue, i)
		for j := len(queue) - 1; j > 0; {
			p := (j - 1) / 2
			if queue[p] <= queue[j] {
				break
			}
			queue[p], queue[j] = queue[j], queue[p]
			j = p
		}
	}
	pop := func() int {
		x := queue[0]
		last := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if len(queue) > 0 {
			queue[0] = last
			for i := 0; ; {
				j := i*2 + 1
				if j >= len(queue) {
					break
				}
				if j+1 < len(queue) && queue[j+1] < queue[j] {
					j++
				}
				if queue[i] <= queue[j] {
					break
				}
				queue[i], queue[j] = queue[j], queue[i]
				i = j
			}
		}
		queued[x] = false
		return x
	}
	for len(queue) > 0 {
		i := pop()
		g := groups[i]
		before, after := g.before, g.after
		if _, ok := escaped[g.start-g.beforeWidth]; ok && g.beforeWidth > 0 {
			before = ';'
		}
		if _, ok := escaped[g.end]; ok && g.afterWidth > 0 {
			after = '&'
		}
		pos, r, width := flankingGroupFix(s[g.start], g.start, g.end, g.needOpen, g.needClose, before, after, g.beforeWidth, g.afterWidth)
		if pos < 0 {
			continue
		}
		if _, ok := escaped[pos]; ok {
			// An escaped boundary is punctuation, so a valid delimiter group
			// cannot request it again. Keep processing bounded if it does.
			continue
		}
		escaped[pos] = flankingEscape{r, width}
		for _, j := range adjacent[pos] {
			push(j)
		}
	}
	return writeEscapes(s, escaped)
}

// flankingGroupFix is the correction one delimiter group needs, given the
// characters around it (an escaped neighbor reads as ';' before and '&'
// after), or pos -1.
func flankingGroupFix(delim byte, start, end int, needOpen, needClose bool, before, after rune, bw, aw int) (pos int, r rune, w int) {
	bSpace := bw == 0 || unicode.IsSpace(before)
	aSpace := aw == 0 || unicode.IsSpace(after)
	bPunct, aPunct := isPunctRune(before), isPunctRune(after)
	left := !aSpace && (!aPunct || bSpace || bPunct)
	right := !bSpace && (!bPunct || aSpace || aPunct)
	if delim == '_' {
		// `_` also needs the other side free: no intraword emphasis.
		left, right = left && (!right || bPunct), right && (!left || aPunct)
	}
	switch {
	case needClose && !right && !aSpace && !aPunct:
		return end, after, aw
	case needOpen && !left && !bSpace && !bPunct:
		return start - bw, before, bw
	}
	return -1, 0, 0
}

// flankingFix finds the first word character that keeps a delimiter run
// from opening or closing, or returns pos -1.
func flankingFix(s string, runs []delimRun) (pos int, r rune, w int) {
	pos, r, w, _ = flankingFixFrom(s, runs, nil, 0)
	return pos, r, w
}

// flankingFixFrom is flankingFix over s with the escaped characters already
// written as references, starting at run from (the first run of a group).
// at is the index of the first run of the group that needs the correction.
func flankingFixFrom(s string, runs []delimRun, escaped map[int]flankingEscape, from int) (pos int, r rune, w, at int) {
	for i := from; i < len(runs); i++ {
		// Contiguous runs of one character form one delimiter run.
		first := i
		start, end := runs[i].start, runs[i].end
		needOpen, needClose := runs[i].open, !runs[i].open
		for i+1 < len(runs) && runs[i+1].start == end && s[runs[i+1].start] == s[start] {
			i++
			end = runs[i].end
			needOpen = needOpen || runs[i].open
			needClose = needClose || !runs[i].open
		}
		before, bw := utf8.DecodeLastRuneInString(s[:start])
		after, aw := utf8.DecodeRuneInString(s[end:])
		if len(escaped) > 0 {
			if _, ok := escaped[start-bw]; ok && bw > 0 {
				before = ';'
			}
			if _, ok := escaped[end]; ok && aw > 0 {
				after = '&'
			}
		}
		if pos, r, w := flankingGroupFix(s[start], start, end, needOpen, needClose, before, after, bw, aw); pos >= 0 {
			return pos, r, w, first
		}
	}
	return -1, 0, 0, 0
}

// runLen is how many nodes from i on carry m.
func runLen(nodes []*Node, i int, m Mark) int {
	n := 0
	for ; i < len(nodes) && hasMark(nodes[i].Marks, m); i++ {
		n++
	}
	return n
}

func inLink(stack []Mark) bool {
	for _, m := range stack {
		if m.Type == MarkLink {
			return true
		}
	}
	return false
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

var (
	entityRe  = regexp.MustCompile(`^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{0,31});`)
	orderedRe = regexp.MustCompile(`^[0-9]{1,9}[.)]( |\t|$)`)
)

func isWordRune(r rune) bool {
	return r != utf8.RuneError && !unicode.IsSpace(r) && !unicode.IsPunct(r) && !unicode.IsSymbol(r)
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// hasWordPrefix reports whether s[:i] ends with word and that word is not
// preceded by an ASCII letter or digit.
func hasWordPrefix(s string, i int, word string) bool {
	j := i - len(word)
	return j >= 0 && s[j:i] == word && (j == 0 || !isAlnum(s[j-1]))
}

// escText escapes plain text so it reads back as the same text: Markdown
// punctuation, line-start block markers, entity-like `&`, and anything
// GFM would autolink.
func escText(s string, ctx inlineCtx, lineStart bool) string {
	return escTextIn(s, ctx, lineStart, false)
}

// escTextIn is escText; inLink skips the autolink escapes, since GFM does
// not autolink inside a link label.
func escTextIn(s string, ctx inlineCtx, lineStart, inLink bool) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	force := -1 // index of a byte escaped because the text starts a line
	if lineStart {
		switch {
		case orderedRe.MatchString(s):
			force = strings.IndexAny(s, ".)")
		case strings.HasPrefix(s, ":::"), strings.IndexByte("#>-+|", s[0]) >= 0:
			force = 0
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		esc := false
		switch c {
		case '\\', '*', '`', '[', ']', '<', '~':
			esc = true
		case '#':
			esc = ctx == ctxHeading
		case '|':
			esc = ctx == ctxTable
		case '_':
			prev, _ := utf8.DecodeLastRuneInString(s[:i])
			next, _ := utf8.DecodeRuneInString(s[i+1:])
			esc = i == 0 || i == len(s)-1 || !isWordRune(prev) || !isWordRune(next)
		case '=':
			esc = i == 0 || i == len(s)-1 || s[i-1] == '=' || s[i+1] == '='
		case '&':
			esc = entityRe.MatchString(s[i:])
		case '@':
			esc = !inLink && i > 0 && !unicode.IsSpace(rune(s[i-1]))
		case ':':
			esc = !inLink && (hasWordPrefix(s, i, "http") || hasWordPrefix(s, i, "https") || hasWordPrefix(s, i, "ftp"))
		case '.':
			esc = !inLink && hasWordPrefix(s, i, "www")
		}
		if esc || i == force {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}
