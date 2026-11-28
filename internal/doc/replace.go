package doc

import (
	"slices"
	"strings"
	"unicode"
)

// maxLCSCells bounds the LCS table; past it only the common prefix and
// suffix and same-index edits keep their ids.
const maxLCSCells = 4 << 20

// Replace parses newMarkdown as the new content of old (nil means empty)
// and keeps block ids per AD-8: blocks matched by an LCS over (type,
// normalized text) keep their ids; between two matched blocks, an
// unmatched block of the same type in the same position (or, when blocks
// were inserted or removed there, the most similar one) is an in-place edit
// and keeps its id; every other block gets a new id. Matching recurses into
// the children of kept blocks.
//
// Reference blocks are edited only through their own commands (AD-9): an
// attachment directive whose file is not already in old is dropped, and an
// omitted one simply leaves the tree; the file entity is never touched.
func Replace(old *Doc, newMarkdown string, r Resolver) (*Doc, error) {
	if old == nil {
		old = &Doc{SchemaVersion: SchemaVersion}
	}
	d, err := FromMarkdown(newMarkdown, r)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	walkBlocks(old.Content, func(n *Node) {
		if n.Type == TypeAttachment {
			known[attrString(n, "fileId")] = true
		}
	})
	d.Content = dropUnknownRefs(d.Content, known)
	matchIDs(old.Content, d.Content)
	if err := Validate(d); err != nil {
		return nil, err
	}
	return d, nil
}

func dropUnknownRefs(nodes []*Node, known map[string]bool) []*Node {
	out := nodes[:0]
	for _, n := range nodes {
		if n.Type == TypeAttachment && !known[attrString(n, "fileId")] {
			continue
		}
		if isBlock(n) && len(n.Content) > 0 {
			n.Content = dropUnknownRefs(n.Content, known)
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

func keep(o, n *Node) {
	n.Attrs["id"] = o.Attrs["id"]
	matchIDs(blockChildren(o), blockChildren(n))
}

func matchIDs(old, nw []*Node) {
	if len(old) == 0 || len(nw) == 0 {
		return
	}
	ok := make([]string, len(old))
	nk := make([]string, len(nw))
	for i, n := range old {
		ok[i] = blockKey(n)
	}
	for i, n := range nw {
		nk[i] = blockKey(n)
	}
	// Anchors: the common prefix and suffix, then an LCS over the middle.
	var anchors [][2]int
	lo := 0
	for lo < len(old) && lo < len(nw) && ok[lo] == nk[lo] {
		anchors = append(anchors, [2]int{lo, lo})
		lo++
	}
	oh, nh := len(old), len(nw)
	var suffix [][2]int
	for oh > lo && nh > lo && ok[oh-1] == nk[nh-1] {
		oh, nh = oh-1, nh-1
		suffix = append(suffix, [2]int{oh, nh})
	}
	slices.Reverse(suffix)
	if a, b := oh-lo, nh-lo; a > 0 && b > 0 && (a+1)*(b+1) <= maxLCSCells {
		for _, p := range lcs(ok[lo:oh], nk[lo:nh]) {
			anchors = append(anchors, [2]int{lo + p[0], lo + p[1]})
		}
	}
	anchors = append(anchors, suffix...)
	// Unmatched blocks pair only within the gap between two anchors.
	po, pn := 0, 0
	for _, a := range append(anchors, [2]int{len(old), len(nw)}) {
		pairGap(old[po:a[0]], nw[pn:a[1]])
		if a[0] < len(old) {
			keep(old[a[0]], nw[a[1]])
		}
		po, pn = a[0]+1, a[1]+1
	}
}

// pairGap pairs the unmatched blocks of one gap. Gaps of equal length are
// in-place edits, paired by position when the types agree. Otherwise
// blocks pair by an alignment that maximizes word overlap between blocks of
// the same type, so an inserted block does not take an edited block's id.
func pairGap(old, nw []*Node) {
	if len(old) == 0 || len(nw) == 0 {
		return
	}
	if len(old) == len(nw) {
		for i := range old {
			if old[i].Type == nw[i].Type {
				keep(old[i], nw[i])
			}
		}
		return
	}
	n, m := len(old), len(nw)
	if (n+1)*(m+1) > maxLCSCells {
		return
	}
	ow := make([]map[string]bool, n)
	for i, b := range old {
		ow[i] = words(b)
	}
	nwds := make([]map[string]bool, m)
	for j, b := range nw {
		nwds[j] = words(b)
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
			keep(old[i], nw[j])
			i, j = i+1, j+1
		case t[(i+1)*w+j] >= t[i*w+j+1]:
			i++
		default:
			j++
		}
	}
}

// minSimilarity is the word overlap below which two blocks in a gap of
// unequal length are not the same block.
const minSimilarity = 0.3

func words(n *Node) map[string]bool {
	var b strings.Builder
	plainText(n, &b)
	out := map[string]bool{}
	for _, f := range strings.FieldsFunc(strings.ToLower(b.String()), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		out[f] = true
	}
	return out
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

// lcs returns the index pairs of one longest common subsequence of a and b.
func lcs(a, b []string) [][2]int {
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
func blockKey(n *Node) string {
	var b strings.Builder
	plainText(n, &b)
	return n.Type + "\x00" + strings.Join(strings.Fields(b.String()), " ")
}

func plainText(n *Node, b *strings.Builder) {
	switch n.Type {
	case TypeText:
		b.WriteString(n.Text)
	case TypeHardBreak:
		b.WriteString(" ")
	case TypePageLink, TypeSectionLink, TypeIssueRef:
		b.WriteString(attrString(n, "text"))
	case TypeImage:
		b.WriteString(attrString(n, "src") + " " + attrString(n, "alt"))
	case TypeAttachment:
		b.WriteString(attrString(n, "fileId"))
	case TypeVideoEmbed:
		b.WriteString(attrString(n, "url"))
	}
	for i, c := range n.Content {
		if i > 0 && isBlock(c) {
			b.WriteString(" ")
		}
		plainText(c, b)
	}
}
