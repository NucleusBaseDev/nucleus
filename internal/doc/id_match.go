// Which blocks of a replaced tree keep their ids (AD-8).

package doc

import (
	"errors"
	"math"
	"math/bits"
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

func (m *idMatcher) keep(o, n *Node) error {
	n.Attrs["id"] = o.Attrs["id"]
	return m.matchIDs(blockChildren(o), blockChildren(n))
}

// matchIDs gives the blocks nw the ids of the blocks of old they match, and
// recurses into the children of each pair. It makes the small slices itself,
// not in the steps it calls: here they stay off the heap.
func (m *idMatcher) matchIDs(old, nw []*Node) error {
	if len(old) == 0 || len(nw) == 0 {
		return nil
	}
	if err := m.charge(int64(len(old) + len(nw))); err != nil {
		return err
	}
	ok, nk := make([]string, len(old)), make([]string, len(nw))
	if err := m.blockKeys(old, ok); err != nil {
		return err
	}
	if err := m.blockKeys(nw, nk); err != nil {
		return err
	}
	oi, ni := make([]int, len(ok)), make([]int, len(nk))
	internKeys(ok, nk, oi, ni)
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
	return m.pairBlocks(old, nw, ok, nk, append(anchors, [2]int{len(old), len(nw)}))
}

// pairBlocks keeps the ids of the anchors, whose last entry is the end of
// both lists. Unmatched blocks pair only within the gap between two anchors.
func (m *idMatcher) pairBlocks(old, nw []*Node, ok, nk []string, anchors [][2]int) error {
	po, pn := 0, 0
	for _, a := range anchors {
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

// blockKeys sets each key to that of its node.
func (m *idMatcher) blockKeys(nodes []*Node, keys []string) error {
	for i, n := range nodes {
		var err error
		if keys[i], err = m.blockKey(n); err != nil {
			return err
		}
	}
	return nil
}

// internKeys numbers the keys ok and nk in oi and ni once, so that every LCS
// comparison is an integer comparison, even when adversarial blocks share
// long text prefixes.
func internKeys(ok, nk []string, oi, ni []int) {
	ids := map[string]int{}
	intern := func(key string) int {
		if id, ok := ids[key]; ok {
			return id
		}
		id := len(ids) + 1
		ids[key] = id
		return id
	}
	for i, key := range ok {
		oi[i] = intern(key)
	}
	for i, key := range nk {
		ni[i] = intern(key)
	}
}

// pairGap pairs the unmatched blocks of one gap. Gaps of equal length are
// in-place edits, paired by position when the types agree. Otherwise
// blocks pair by an alignment that maximizes word overlap between blocks of
// the same type, so an inserted block does not take an edited block's id.
func (m *idMatcher) pairGap(old, nw []*Node, oldKeys, newKeys []string) error {
	if len(old) == 0 || len(nw) == 0 {
		return nil
	}
	if len(old) == len(nw) {
		return m.pairByPosition(old, nw)
	}
	n, k := len(old), len(nw)
	if (n+1)*(k+1) > maxLCSCells {
		return nil
	}
	if err := m.chargeCells(int64(n+1)*int64(k+1), int64(n+k)); err != nil {
		return err
	}
	g := gap{old: old, nw: nw}
	if err := m.gapWords(&g, oldKeys, newKeys); err != nil {
		return err
	}
	if err := m.charge(g.comparisonWork()); err != nil {
		return err
	}
	return m.keepAligned(&g)
}

func (m *idMatcher) pairByPosition(old, nw []*Node) error {
	if err := m.charge(int64(len(old))); err != nil {
		return err
	}
	for i := range old {
		if old[i].Type == nw[i].Type {
			if err := m.keep(old[i], nw[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

// gap is the unmatched blocks between two anchors, with the sorted word set
// of each.
type gap struct {
	old, nw           []*Node
	oldWords, nwWords [][]int
}

func (m *idMatcher) gapWords(g *gap, oldKeys, newKeys []string) error {
	var keyBytes int64
	for _, key := range oldKeys {
		keyBytes += int64(len(key))
	}
	for _, key := range newKeys {
		keyBytes += int64(len(key))
	}
	if err := m.charge(3 * keyBytes); err != nil {
		return err
	}
	ids := map[string]int{}
	var err error
	if g.oldWords, err = m.wordSets(oldKeys, ids); err != nil {
		return err
	}
	g.nwWords, err = m.wordSets(newKeys, ids)
	return err
}

func (m *idMatcher) wordSets(keys []string, ids map[string]int) ([][]int, error) {
	sets := make([][]int, len(keys))
	for i, key := range keys {
		sets[i] = words(key, ids)
		if err := m.charge(int64(len(sets[i])) * int64(bits.Len(uint(len(sets[i]))))); err != nil {
			return nil, err
		}
		slices.Sort(sets[i])
	}
	return sets, nil
}

// comparisonWork is an upper bound for all sorted-set comparisons of the
// alignment, charged before its table is allocated and found without an n*m
// preflight.
func (g *gap) comparisonWork() int64 {
	type lengths struct {
		count, sum, max int64
	}
	byType := map[string]*lengths{}
	for j, node := range g.nw {
		group := byType[node.Type]
		if group == nil {
			group = &lengths{}
			byType[node.Type] = group
		}
		size := int64(len(g.nwWords[j]))
		group.count++
		group.sum += size
		group.max = max(group.max, size)
	}
	var checks, maxChecks int64
	for i, node := range g.old {
		group := byType[node.Type]
		if group == nil {
			continue
		}
		size := int64(len(g.oldWords[i]))
		checks += group.sum + group.count*size
		maxChecks = max(maxChecks, size+group.max)
	}
	return checks + int64(len(g.old)+len(g.nw))*maxChecks // At most n+m scores on the traceback.
}

// score is how alike old block i and new block j are; 0 for not the same
// block.
func (g *gap) score(i, j int) float64 {
	if g.old[i].Type != g.nw[j].Type {
		return 0
	}
	if s := jaccard(g.oldWords[i], g.nwWords[j]); s >= minSimilarity {
		return s
	}
	return 0
}

// keepAligned pairs the blocks of the alignment with the highest total score.
func (m *idMatcher) keepAligned(g *gap) error {
	n, k := len(g.old), len(g.nw)
	w := k + 1
	t := make([]float64, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		for j := k - 1; j >= 0; j-- {
			best := max(t[(i+1)*w+j], t[i*w+j+1])
			if s := g.score(i, j); s > 0 {
				best = max(best, t[(i+1)*w+j+1]+s)
			}
			t[i*w+j] = best
		}
	}
	for i, j := 0, 0; i < n && j < k; {
		s := g.score(i, j)
		switch {
		case s > 0 && t[i*w+j] == t[(i+1)*w+j+1]+s:
			if err := m.keep(g.old[i], g.nw[j]); err != nil {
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

func blockChildren(n *Node) []*Node {
	var out []*Node
	for _, c := range n.Content {
		if isBlock(c) {
			out = append(out, c)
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
