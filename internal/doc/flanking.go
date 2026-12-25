package doc

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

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

// flankingWorkHook is nil in production. Tests set it to add up what the
// correction examines: delimiter runs, and bytes of output written. Both must
// grow in step with the input, which allocation counts alone do not show.
var flankingWorkHook func(runs, bytes int)

func flankingExamined(runs, bytes int) {
	if flankingWorkHook != nil {
		flankingWorkHook(runs, bytes)
	}
}

// fixFlanking makes every delimiter run open or close as intended. A run
// between a word character and punctuation, as in `a**(b)**c`, cannot open
// (or close) under CommonMark's flanking rules, so the word character
// becomes a numeric character reference, which counts as punctuation.
//
// Corrections are recorded against the original string and written once,
// by one builder pass at the end: no correction copies the string.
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
	flankingExamined(i-j, 0)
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
	flankingExamined(0, b.Len())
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

// flankingGroup is contiguous delimiter runs of one character, which the
// parser reads as one run, and the characters around it.
type flankingGroup struct {
	start, end              int
	needOpen, needClose     bool
	before, after           rune
	beforeWidth, afterWidth int
}

// fixFlankingDense finds every remaining correction with an index of the
// delimiter groups, starting from the corrections already made (escaped,
// which it may extend), and writes the result once.
func fixFlankingDense(s string, runs []delimRun, escaped map[int]flankingEscape) string {
	adjacent := make(map[int][]int)
	groups := flankingGroups(s, runs, adjacent)
	if len(groups) == 0 {
		return writeEscapes(s, escaped)
	}
	if escaped == nil {
		escaped = make(map[int]flankingEscape)
	}
	queue := newGroupQueue(len(groups))
	for len(queue.heap) > 0 {
		flankingExamined(1, 0) // a queued group, one run or a few
		pos, r, width := groups[queue.pop()].fix(s, escaped)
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
			queue.push(j)
		}
	}
	return writeEscapes(s, escaped)
}

// flankingGroups returns the delimiter groups of runs. It adds to adjacent the
// groups beside each character, by its byte offset.
func flankingGroups(s string, runs []delimRun, adjacent map[int][]int) []flankingGroup {
	flankingExamined(len(runs), 0)
	groups := make([]flankingGroup, 0, len(runs))
	for i := 0; i < len(runs); i++ {
		g := flankingGroup{start: runs[i].start, end: runs[i].end, needOpen: runs[i].open, needClose: !runs[i].open}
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
	return groups
}

// fix is flankingGroupFix for g with the escaped characters already written
// as references.
func (g *flankingGroup) fix(s string, escaped map[int]flankingEscape) (pos int, r rune, w int) {
	before, after := g.before, g.after
	if _, ok := escaped[g.start-g.beforeWidth]; ok && g.beforeWidth > 0 {
		before = ';'
	}
	if _, ok := escaped[g.end]; ok && g.afterWidth > 0 {
		after = '&'
	}
	return flankingGroupFix(s[g.start], g.start, g.end, g.needOpen, g.needClose, before, after, g.beforeWidth, g.afterWidth)
}

// groupQueue is a queue of group indexes, lowest first, each in it at most
// once.
type groupQueue struct {
	heap   []int
	queued []bool
}

// newGroupQueue returns a queue holding 0 to n-1.
func newGroupQueue(n int) groupQueue {
	q := groupQueue{heap: make([]int, n), queued: make([]bool, n)}
	for i := range q.heap {
		q.heap[i] = i
		q.queued[i] = true
	}
	return q
}

func (q *groupQueue) push(i int) {
	if q.queued[i] {
		return
	}
	q.queued[i] = true
	h := append(q.heap, i)
	q.heap = h
	for j := len(h) - 1; j > 0; {
		p := (j - 1) / 2
		if h[p] <= h[j] {
			break
		}
		h[p], h[j] = h[j], h[p]
		j = p
	}
}

func (q *groupQueue) pop() int {
	x := q.heap[0]
	last := q.heap[len(q.heap)-1]
	h := q.heap[:len(q.heap)-1]
	q.heap = h
	if len(h) > 0 {
		h[0] = last
		for i := 0; ; {
			j := i*2 + 1
			if j >= len(h) {
				break
			}
			if j+1 < len(h) && h[j+1] < h[j] {
				j++
			}
			if h[i] <= h[j] {
				break
			}
			h[i], h[j] = h[j], h[i]
			i = j
		}
	}
	q.queued[x] = false
	return x
}

// flankingGroupFix is the correction one delimiter group needs, given the
// characters around it (an escaped neighbor reads as ';' before and '&'
// after), or pos -1.
func flankingGroupFix(delim byte, start, end int, needOpen, needClose bool, before, after rune, bw, aw int) (pos int, r rune, w int) {
	bSpace := bw == 0 || unicode.IsSpace(before)
	aSpace := aw == 0 || unicode.IsSpace(after)
	bPunct, aPunct := isPunctRune(before), isPunctRune(after)
	left, right := flanking(delim, bSpace, bPunct, aSpace, aPunct)
	switch {
	case needClose && !right && !aSpace && !aPunct:
		return end, after, aw
	case needOpen && !left && !bSpace && !bPunct:
		return start - bw, before, bw
	}
	return -1, 0, 0
}

// flanking is CommonMark's rule for whether a delimiter run may open (left)
// and close (right), given whether the characters before and after it are
// whitespace or punctuation.
func flanking(delim byte, bSpace, bPunct, aSpace, aPunct bool) (left, right bool) {
	left = !aSpace && (!aPunct || bSpace || bPunct)
	right = !bSpace && (!bPunct || aSpace || aPunct)
	if delim == '_' {
		// `_` also needs the other side free: no intraword emphasis.
		return left && (!right || bPunct), right && (!left || aPunct)
	}
	return left, right
}

// flankingFixFrom finds the first word character that keeps a delimiter run
// from opening or closing, or returns pos -1. It reads s with the escaped
// characters already written as references, starting at run from (the first
// run of a group).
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
			flankingExamined(i+1-from, 0)
			return pos, r, w, first
		}
	}
	flankingExamined(len(runs)-from, 0)
	return -1, 0, 0, 0
}
