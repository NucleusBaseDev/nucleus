package doc

// Inline references (AD-9) with the block that holds them, for the links
// module's derived rows (AD-24, AD-29).

// Reference target kinds.
const (
	RefPage  = "page"
	RefIssue = "issue"
)

// Ref is one inline reference in a tree: the id of the block whose inline
// content holds it, and its target. TargetBlockID is the heading block id of
// a section link, "" otherwise.
type Ref struct {
	BlockID       string
	TargetKind    string
	TargetID      string
	TargetBlockID string
}

// References lists the page links, section links and issue references of
// d, in document order, each (block, target) pair once.
func References(d *Doc) []Ref {
	var out []Ref
	seen := map[Ref]bool{}
	var walk func(nodes []*Node, block string)
	walk = func(nodes []*Node, block string) {
		for _, n := range nodes {
			var r Ref
			switch n.Type {
			case TypePageLink:
				r = Ref{BlockID: block, TargetKind: RefPage, TargetID: attrString(n, "pageId")}
			case TypeSectionLink:
				r = Ref{BlockID: block, TargetKind: RefPage, TargetID: attrString(n, "pageId"), TargetBlockID: attrString(n, "blockId")}
			case TypeIssueRef:
				r = Ref{BlockID: block, TargetKind: RefIssue, TargetID: attrString(n, "issueId")}
			default:
				inner := block
				if isBlock(n) {
					inner = attrString(n, "id")
				}
				walk(n.Content, inner)
				continue
			}
			if r.TargetID != "" && !seen[r] {
				seen[r] = true
				out = append(out, r)
			}
		}
	}
	walk(d.Content, "")
	return out
}
