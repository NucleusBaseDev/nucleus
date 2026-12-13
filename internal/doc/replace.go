package doc

import (
	"errors"
	"math"
	"math/bits"
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// maxLCSCells bounds the LCS table; past it only the common prefix and
// suffix and same-index edits keep their ids.
const maxLCSCells = 4 << 20

// MaxIDMatchWork bounds the cumulative text scanning, dynamic-programming
// cells and word-set comparisons across the entire replacement tree. Unlike
// the existing LCS-size fallback, exhausting this budget rejects the write:
// silently choosing different block IDs would violate the replacement contract.
const MaxIDMatchWork int64 = 64 << 20

// MaxIDMatchCells bounds the total dynamic-programming cells allocated by one
// replacement, including nested matches. Cells are at most eight bytes each.
const MaxIDMatchCells int64 = 8 << 20

// ErrIDMatchTooComplex means matching would exceed MaxIDMatchWork.
var ErrIDMatchTooComplex = errors.New("block ID matching exceeds the complexity limit")

type idMatcher struct {
	remaining      int64
	remainingCells int64
}

func newIDMatcher() *idMatcher {
	return &idMatcher{remaining: MaxIDMatchWork, remainingCells: MaxIDMatchCells}
}

func (m *idMatcher) charge(n int64) error {
	if n < 0 || n > m.remaining {
		return ErrIDMatchTooComplex
	}
	m.remaining -= n
	return nil
}

func (m *idMatcher) chargeCells(cells, traceback int64) error {
	if cells < 0 || cells > m.remainingCells {
		return ErrIDMatchTooComplex
	}
	if err := m.charge(cells + traceback); err != nil {
		return err
	}
	m.remainingCells -= cells
	return nil
}

// Replace parses newMarkdown as the new content of old (nil means empty)
// and keeps block ids per AD-8: blocks matched by an LCS over (type,
// normalized text) keep their ids; between two matched blocks, an
// unmatched block of the same type in the same position (or, when blocks
// were inserted or removed there, the most similar one) is an in-place edit
// and keeps its id; every other block gets a new id. Matching recurses into
// the children of kept blocks.
//
// Reference blocks are edited only through their own commands (AD-9): an
// attachment directive whose file is not already in old is dropped (unless
// r is a FileResolver that knows the file), and an omitted one simply
// leaves the tree; the file entity is never touched.
func Replace(old *Doc, newMarkdown string, r Resolver) (*Doc, error) {
	d, _, err := ReplaceWithWarnings(old, newMarkdown, r)
	return d, err
}

// ReplaceWithWarnings reports discarded input while preserving block IDs.
func ReplaceWithWarnings(old *Doc, newMarkdown string, r Resolver) (*Doc, []string, error) {
	return replaceParsedWithWarnings(old, prepareMarkdown(newMarkdown), r)
}

func replaceParsedWithWarnings(old *Doc, parsed *parsedMarkdown, r Resolver) (*Doc, []string, error) {
	d, warnings, pending, err := replaceParsed(old, parsed, r)
	if err != nil {
		return nil, nil, err
	}
	if err := resolvePending(d, pending, &warnings); err != nil {
		return nil, nil, err
	}
	return d, warnings, nil
}

// replaceParsed is replaceParsedWithWarnings leaving same-page links
// pending, for a caller that places the result in a larger tree.
func replaceParsed(old *Doc, parsed *parsedMarkdown, r Resolver) (*Doc, []string, map[string]pendingLink, error) {
	if old == nil {
		old = &Doc{SchemaVersion: SchemaVersion}
	}
	d, warnings, pending, err := parsed.convert(r)
	if err != nil {
		return nil, nil, nil, err
	}
	known := map[string]bool{}
	walkBlocks(old.Content, func(n *Node) {
		if n.Type == TypeAttachment {
			known[attrString(n, "fileId")] = true
		}
	})
	files, _ := r.(FileResolver)
	var dropped bool
	d.Content = dropUnknownRefs(d.Content, known, files, &dropped)
	if dropped && !slices.Contains(warnings, "unknown_attachment_dropped") {
		warnings = append(warnings, "unknown_attachment_dropped")
	}
	// Exact structural equality can be checked in linear work. Avoid repeatedly
	// flattening the same large descendant text at each nested block level.
	if equalIgnoringIDs(old.Content, d.Content) {
		copyIDs(old.Content, d.Content)
		if err := Validate(d); err != nil {
			return nil, nil, nil, err
		}
		return d, warnings, pending, nil
	}
	matcher := newIDMatcher()
	if err := matcher.matchIDs(old.Content, d.Content); err != nil {
		return nil, nil, nil, err
	}
	if err := Validate(d); err != nil {
		return nil, nil, nil, err
	}
	return d, warnings, pending, nil
}

func equalIgnoringIDs(a, b []*Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		y := b[i]
		if x.Type != y.Type || x.Text != y.Text || !reflect.DeepEqual(x.Marks, y.Marks) {
			return false
		}
		for k, v := range x.Attrs {
			other, ok := y.Attrs[k]
			if k != "id" && (!ok || !reflect.DeepEqual(v, other)) {
				return false
			}
		}
		for k, v := range y.Attrs {
			other, ok := x.Attrs[k]
			if k != "id" && (!ok || !reflect.DeepEqual(v, other)) {
				return false
			}
		}
		if !equalIgnoringIDs(x.Content, y.Content) {
			return false
		}
	}
	return true
}

func copyIDs(a, b []*Node) {
	for i, x := range a {
		if isBlock(x) {
			b[i].Attrs["id"] = x.Attrs["id"]
		}
		copyIDs(x.Content, b[i].Content)
	}
}

func dropUnknownRefs(nodes []*Node, known map[string]bool, files FileResolver, dropped *bool) []*Node {
	out := nodes[:0]
	for _, n := range nodes {
		if n.Type == TypeAttachment {
			id := attrString(n, "fileId")
			if !known[id] {
				if files == nil || !files.KnownFile(id) {
					*dropped = true
					continue
				}
				known[id] = true
			}
		}
		if isBlock(n) && len(n.Content) > 0 {
			n.Content = dropUnknownRefs(n.Content, known, files, dropped)
		}
		out = append(out, n)
	}
	return out
}

func blockChildren(n *Node) []*Node {
	var out []*Node
	for _, c := range n.Content {
		if isBlock(c) {
			out = append(out, c)
		}
	}
	return out
}

func (m *idMatcher) keep(o, n *Node) error {
	n.Attrs["id"] = o.Attrs["id"]
	return m.matchIDs(blockChildren(o), blockChildren(n))
}

func (m *idMatcher) matchIDs(old, nw []*Node) error {
	if len(old) == 0 || len(nw) == 0 {
		return nil
	}
	if err := m.charge(int64(len(old) + len(nw))); err != nil {
		return err
	}
	ok := make([]string, len(old))
	nk := make([]string, len(nw))
	for i, n := range old {
		var err error
		if ok[i], err = m.blockKey(n); err != nil {
			return err
		}
	}
	for i, n := range nw {
		var err error
		if nk[i], err = m.blockKey(n); err != nil {
			return err
		}
	}
	// Intern keys once so every LCS comparison is an integer comparison, even
	// when adversarial blocks share long text prefixes.
	ids := map[string]int{}
	intern := func(key string) int {
		if id, ok := ids[key]; ok {
			return id
		}
		id := len(ids) + 1
		ids[key] = id
		return id
	}
	oi, ni := make([]int, len(ok)), make([]int, len(nk))
	for i, key := range ok {
		oi[i] = intern(key)
	}
	for i, key := range nk {
		ni[i] = intern(key)
	}
	// Anchors: the common prefix and suffix, then an LCS over the middle.
	var anchors [][2]int
	lo := 0
	for lo < len(old) && lo < len(nw) && oi[lo] == ni[lo] {
		anchors = append(anchors, [2]int{lo, lo})
		lo++
	}
	oh, nh := len(old), len(nw)
	var suffix [][2]int
	for oh > lo && nh > lo && oi[oh-1] == ni[nh-1] {
		oh, nh = oh-1, nh-1
		suffix = append(suffix, [2]int{oh, nh})
	}
	slices.Reverse(suffix)
	if a, b := oh-lo, nh-lo; a > 0 && b > 0 && (a+1)*(b+1) <= maxLCSCells {
		if err := m.chargeCells(int64(a+1)*int64(b+1), int64(a+b)); err != nil {
			return err
		}
		for _, p := range lcs(oi[lo:oh], ni[lo:nh]) {
			anchors = append(anchors, [2]int{lo + p[0], lo + p[1]})
		}
	}
	anchors = append(anchors, suffix...)
	// Unmatched blocks pair only within the gap between two anchors.
	po, pn := 0, 0
	for _, a := range append(anchors, [2]int{len(old), len(nw)}) {
		if err := m.pairGap(old[po:a[0]], nw[pn:a[1]], ok[po:a[0]], nk[pn:a[1]]); err != nil {
			return err
		}
		if a[0] < len(old) {
			if err := m.keep(old[a[0]], nw[a[1]]); err != nil {
				return err
			}
		}
		po, pn = a[0]+1, a[1]+1
	}
	return nil
}

// pairGap pairs the unmatched blocks of one gap. Gaps of equal length are
// in-place edits, paired by position when the types agree. Otherwise
// blocks pair by an alignment that maximizes word overlap between blocks of
// the same type, so an inserted block does not take an edited block's id.
func (matcher *idMatcher) pairGap(old, nw []*Node, oldKeys, newKeys []string) error {
	if len(old) == 0 || len(nw) == 0 {
		return nil
	}
	if len(old) == len(nw) {
		if err := matcher.charge(int64(len(old))); err != nil {
			return err
		}
		for i := range old {
			if old[i].Type == nw[i].Type {
				if err := matcher.keep(old[i], nw[i]); err != nil {
					return err
				}
			}
		}
		return nil
	}
	n, m := len(old), len(nw)
	if (n+1)*(m+1) > maxLCSCells {
		return nil
	}
	if err := matcher.chargeCells(int64(n+1)*int64(m+1), int64(n+m)); err != nil {
		return err
	}
	var keyBytes int64
	for _, key := range oldKeys {
		keyBytes += int64(len(key))
	}
	for _, key := range newKeys {
		keyBytes += int64(len(key))
	}
	if err := matcher.charge(3 * keyBytes); err != nil {
		return err
	}
	wordIDs := map[string]int{}
	ow := make([][]int, n)
	for i, key := range oldKeys {
		ow[i] = words(key, wordIDs)
		if err := matcher.charge(int64(len(ow[i])) * int64(bits.Len(uint(len(ow[i]))))); err != nil {
			return err
		}
		slices.Sort(ow[i])
	}
	nwds := make([][]int, m)
	for j, key := range newKeys {
		nwds[j] = words(key, wordIDs)
		if err := matcher.charge(int64(len(nwds[j])) * int64(bits.Len(uint(len(nwds[j]))))); err != nil {
			return err
		}
		slices.Sort(nwds[j])
	}
	// Precharge an upper bound for all sorted-set comparisons before allocating
	// the alignment table, without an n*m preflight.
	type lengths struct {
		count, sum, max int64
	}
	byType := map[string]*lengths{}
	for j, node := range nw {
		group := byType[node.Type]
		if group == nil {
			group = &lengths{}
			byType[node.Type] = group
		}
		size := int64(len(nwds[j]))
		group.count++
		group.sum += size
		group.max = max(group.max, size)
	}
	var checks, maxChecks int64
	for i, node := range old {
		group := byType[node.Type]
		if group == nil {
			continue
		}
		size := int64(len(ow[i]))
		checks += group.sum + group.count*size
		maxChecks = max(maxChecks, size+group.max)
	}
	checks += int64(n+m) * maxChecks // At most n+m scores on the traceback.
	if err := matcher.charge(checks); err != nil {
		return err
	}
	score := func(i, j int) float64 {
		if old[i].Type != nw[j].Type {
			return 0
		}
		if s := jaccard(ow[i], nwds[j]); s >= minSimilarity {
			return s
		}
		return 0
	}
	w := m + 1
	t := make([]float64, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			best := max(t[(i+1)*w+j], t[i*w+j+1])
			if s := score(i, j); s > 0 {
				best = max(best, t[(i+1)*w+j+1]+s)
			}
			t[i*w+j] = best
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		s := score(i, j)
		switch {
		case s > 0 && t[i*w+j] == t[(i+1)*w+j+1]+s:
			if err := matcher.keep(old[i], nw[j]); err != nil {
				return err
			}
			i, j = i+1, j+1
		case t[(i+1)*w+j] >= t[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return nil
}

// minSimilarity is the word overlap below which two blocks in a gap of
// unequal length are not the same block.
const minSimilarity = 0.3

func words(key string, ids map[string]int) []int {
	_, text, _ := strings.Cut(key, "\x00")
	unique := map[int]bool{}
	for _, f := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		id := ids[f]
		if id == 0 {
			id = len(ids) + 1
			ids[f] = id
		}
		unique[id] = true
	}
	out := make([]int, 0, len(unique))
	for id := range unique {
		out = append(out, id)
	}
	return out
}

func jaccard(a, b []int) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	inter := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			inter++
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// lcs returns the index pairs of one longest common subsequence of a and b.
func lcs(a, b []int) [][2]int {
	n, m := len(a), len(b)
	w := m + 1
	t := make([]int32, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				t[i*w+j] = t[(i+1)*w+j+1] + 1
			} else {
				t[i*w+j] = max(t[(i+1)*w+j], t[i*w+j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case t[(i+1)*w+j] >= t[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// blockKey is (type, normalized text): the block's text with whitespace
// collapsed, plus the targets of references and embeds.
func (m *idMatcher) blockKey(n *Node) (string, error) {
	var b strings.Builder
	if err := m.plainText(n, &b); err != nil {
		return "", err
	}
	// Fields, Join, and map hashing each scan at most the text length.
	if err := m.charge(3 * int64(b.Len()+len(n.Type))); err != nil {
		return "", err
	}
	return n.Type + "\x00" + strings.Join(strings.Fields(b.String()), " "), nil
}

func (m *idMatcher) plainText(n *Node, b *strings.Builder) error {
	if err := m.charge(1); err != nil {
		return err
	}
	var text string
	switch n.Type {
	case TypeText:
		text = n.Text
	case TypeHardBreak:
		text = " "
	case TypePageLink, TypeSectionLink, TypeIssueRef:
		text = attrString(n, "text")
	case TypeImage:
		text = attrString(n, "src") + " " + attrString(n, "alt")
	case TypeAttachment:
		text = attrString(n, "fileId")
	case TypeVideoEmbed:
		text = attrString(n, "url")
	}
	if err := m.charge(int64(len(text))); err != nil {
		return err
	}
	b.WriteString(text)
	for i, c := range n.Content {
		if i > 0 && isBlock(c) {
			if err := m.charge(1); err != nil {
				return err
			}
			b.WriteString(" ")
		}
		if err := m.plainText(c, b); err != nil {
			return err
		}
	}
	return nil
}

// plainText is also used for section labels, outside ID matching.
func plainText(n *Node, b *strings.Builder) {
	_ = (&idMatcher{remaining: math.MaxInt64}).plainText(n, b)
}
