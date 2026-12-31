package doc

import (
	"fmt"
	"regexp"
	"strings"
)

// Kind says where a registered type may appear.
type Kind int

const (
	// KindBlock is a block node; every block carries attrs.id.
	KindBlock Kind = iota + 1
	// KindInline is an inline node; inline nodes carry no id.
	KindInline
	// KindMark is a mark on an inline node.
	KindMark
)

// Projection is how a type appears in canonical Markdown (AD-9).
type Projection int

const (
	// ProjectionNone is the zero value: a type registered with it fails the
	// corpus test.
	ProjectionNone Projection = iota
	// RoundTrip types are written and read back with no loss.
	RoundTrip
	// Reference types keep their data in their own entity and appear as a
	// `:::type{id=…}` directive plus a read-only preview.
	Reference
	// InlineReference types store only a target id and project as a
	// nucleus:// link.
	InlineReference
)

func (p Projection) String() string {
	switch p {
	case RoundTrip:
		return "round-trip"
	case Reference:
		return "reference"
	case InlineReference:
		return "inline-reference"
	}
	return "none"
}

// Content is what a node may contain.
type Content int

const (
	// ContentNone means no content.
	ContentNone Content = iota
	// ContentInline is inline nodes (text, hard break, references).
	ContentInline
	// ContentText is at most one unmarked text node, kept byte-exact.
	ContentText
	// ContentBlocks is any flow block (Spec.Flow).
	ContentBlocks
	// ContentChildren is only the types listed in Spec.Children.
	ContentChildren
)

// AttrKind is the JSON type of an attribute value.
type AttrKind int

const (
	AttrString AttrKind = iota + 1
	AttrInt
	AttrBool
)

// Attr declares one attribute. Values are string, int or bool after
// validation; a missing optional attribute is filled with Default.
type Attr struct {
	Name     string
	Kind     AttrKind
	Required bool
	Default  any
	// OmitDefault leaves the attribute out where it has its default, so that
	// trees from before it was added stay the same bytes.
	OmitDefault bool
	Check       func(v any) error
}

// Spec is one registered block, inline or mark type.
type Spec struct {
	Name       string
	Kind       Kind
	Projection Projection
	Content    Content
	// Children lists the allowed child types for ContentChildren.
	Children []string
	// Flow marks a block allowed wherever ContentBlocks is.
	Flow  bool
	Attrs []Attr
}

var (
	registry = map[string]*Spec{}
	order    []string
)

// Register adds a type. It panics on a duplicate name; it is meant for
// package init.
func Register(s Spec) {
	if _, dup := registry[s.Name]; dup {
		panic("doc: type registered twice: " + s.Name)
	}
	c := s
	registry[s.Name] = &c
	order = append(order, s.Name)
}

// Lookup returns a registered type.
func Lookup(name string) (Spec, bool) {
	s, ok := registry[name]
	if !ok {
		return Spec{}, false
	}
	return *s, true
}

// Types returns every registered type in registration order.
func Types() []Spec {
	out := make([]Spec, 0, len(order))
	for _, n := range order {
		out = append(out, *registry[n])
	}
	return out
}

// markRank orders marks canonically (registration order); a node's marks
// are always stored sorted by it.
func markRank(name string) int {
	for i, n := range order {
		if n == name {
			return i
		}
	}
	return len(order)
}

// Block, inline and mark type names.
const (
	TypeParagraph      = "paragraph"
	TypeHeading        = "heading"
	TypeBulletList     = "bulletList"
	TypeOrderedList    = "orderedList"
	TypeTaskList       = "taskList"
	TypeListItem       = "listItem"
	TypeTaskItem       = "taskItem"
	TypeBlockquote     = "blockquote"
	TypeHorizontalRule = "horizontalRule"
	TypeTable          = "table"
	TypeTableRow       = "tableRow"
	TypeTableHeader    = "tableHeader"
	TypeTableCell      = "tableCell"
	TypeCodeBlock      = "codeBlock"
	TypeHTMLBlock      = "htmlBlock"
	TypeCallout        = "callout"
	TypeToggle         = "toggle"
	TypeToggleSummary  = "toggleSummary"
	TypeImage          = "image"
	TypeAttachment     = "attachment"
	TypeVideoEmbed     = "videoEmbed"

	TypeText        = "text"
	TypeHardBreak   = "hardBreak"
	TypePageLink    = "pageLink"
	TypeSectionLink = "sectionLink"
	TypeIssueRef    = "issueRef"

	MarkLink      = "link"
	MarkBold      = "bold"
	MarkItalic    = "italic"
	MarkStrike    = "strike"
	MarkHighlight = "highlight"
	MarkCode      = "code"
)

// CalloutTypes are the GitHub alert kinds a callout may take.
var CalloutTypes = []string{"NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION"}

func checkUUID(v any) error {
	if !isCanonicalUUID(v.(string)) {
		return fmt.Errorf("must be a lowercase canonical UUID")
	}
	return nil
}

func checkLevel(v any) error {
	if n := v.(int); n < 1 || n > 6 {
		return fmt.Errorf("must be 1 to 6")
	}
	return nil
}

func checkStart(v any) error {
	if n := v.(int); n < 0 || n > 999999999 {
		return fmt.Errorf("must be 0 to 999999999")
	}
	return nil
}

func checkCalloutType(v any) error {
	for _, t := range CalloutTypes {
		if v.(string) == t {
			return nil
		}
	}
	return fmt.Errorf("must be one of %s", strings.Join(CalloutTypes, ", "))
}

var languageRe = regexp.MustCompile(`^[A-Za-z0-9_+#.-]*$`)

func checkLanguage(v any) error {
	if !languageRe.MatchString(v.(string)) {
		return fmt.Errorf("must be letters, digits and _+#.- only")
	}
	return nil
}

func checkHref(v any) error {
	if !safeURL(v.(string)) {
		return fmt.Errorf("unsafe or malformed URL")
	}
	return nil
}

func checkSrc(v any) error {
	s := v.(string)
	if s == "" || !safeURL(s) {
		return fmt.Errorf("unsafe or malformed URL")
	}
	return nil
}

func checkVideoURL(v any) error {
	if !IsVideoURL(v.(string)) {
		return fmt.Errorf("must be a YouTube, Vimeo or Loom URL")
	}
	return nil
}

func checkSingleLine(v any) error {
	if strings.ContainsAny(v.(string), "\r\n") {
		return fmt.Errorf("must be one line")
	}
	return nil
}

func init() {
	inlineText := Attr{Name: "text", Kind: AttrString, Default: "", Check: checkSingleLine}

	// Blocks.
	Register(Spec{Name: TypeParagraph, Kind: KindBlock, Projection: RoundTrip, Content: ContentInline, Flow: true})
	Register(Spec{Name: TypeHeading, Kind: KindBlock, Projection: RoundTrip, Content: ContentInline, Flow: true,
		Attrs: []Attr{{Name: "level", Kind: AttrInt, Required: true, Check: checkLevel}}})
	Register(Spec{Name: TypeBulletList, Kind: KindBlock, Projection: RoundTrip, Content: ContentChildren, Flow: true,
		Children: []string{TypeListItem}})
	Register(Spec{Name: TypeOrderedList, Kind: KindBlock, Projection: RoundTrip, Content: ContentChildren, Flow: true,
		Children: []string{TypeListItem},
		Attrs:    []Attr{{Name: "start", Kind: AttrInt, Default: 1, Check: checkStart}}})
	Register(Spec{Name: TypeTaskList, Kind: KindBlock, Projection: RoundTrip, Content: ContentChildren, Flow: true,
		Children: []string{TypeTaskItem},
		Attrs:    []Attr{{Name: "choice", Kind: AttrString, Default: ChoiceNone, OmitDefault: true, Check: checkChoice}}})
	Register(Spec{Name: TypeListItem, Kind: KindBlock, Projection: RoundTrip, Content: ContentBlocks})
	Register(Spec{Name: TypeTaskItem, Kind: KindBlock, Projection: RoundTrip, Content: ContentBlocks,
		Attrs: []Attr{{Name: "checked", Kind: AttrBool, Default: false}}})
	Register(Spec{Name: TypeBlockquote, Kind: KindBlock, Projection: RoundTrip, Content: ContentBlocks, Flow: true})
	Register(Spec{Name: TypeHorizontalRule, Kind: KindBlock, Projection: RoundTrip, Content: ContentNone, Flow: true})
	Register(Spec{Name: TypeTable, Kind: KindBlock, Projection: RoundTrip, Content: ContentChildren, Flow: true,
		Children: []string{TypeTableRow}})
	Register(Spec{Name: TypeTableRow, Kind: KindBlock, Projection: RoundTrip, Content: ContentChildren,
		Children: []string{TypeTableHeader, TypeTableCell}})
	Register(Spec{Name: TypeTableHeader, Kind: KindBlock, Projection: RoundTrip, Content: ContentInline})
	Register(Spec{Name: TypeTableCell, Kind: KindBlock, Projection: RoundTrip, Content: ContentInline})
	Register(Spec{Name: TypeCodeBlock, Kind: KindBlock, Projection: RoundTrip, Content: ContentText, Flow: true,
		Attrs: []Attr{{Name: "language", Kind: AttrString, Default: "", Check: checkLanguage}}})
	Register(Spec{Name: TypeHTMLBlock, Kind: KindBlock, Projection: RoundTrip, Content: ContentText, Flow: true})
	Register(Spec{Name: TypeCallout, Kind: KindBlock, Projection: RoundTrip, Content: ContentBlocks, Flow: true,
		Attrs: []Attr{{Name: "type", Kind: AttrString, Default: "NOTE", Check: checkCalloutType}}})
	Register(Spec{Name: TypeToggle, Kind: KindBlock, Projection: RoundTrip, Content: ContentBlocks, Flow: true})
	Register(Spec{Name: TypeToggleSummary, Kind: KindBlock, Projection: RoundTrip, Content: ContentInline})
	Register(Spec{Name: TypeImage, Kind: KindBlock, Projection: RoundTrip, Content: ContentNone, Flow: true,
		Attrs: []Attr{
			{Name: "src", Kind: AttrString, Required: true, Check: checkSrc},
			{Name: "alt", Kind: AttrString, Default: "", Check: checkSingleLine},
			{Name: "title", Kind: AttrString, Default: "", Check: checkSingleLine},
		}})
	Register(Spec{Name: TypeAttachment, Kind: KindBlock, Projection: Reference, Content: ContentNone, Flow: true,
		Attrs: []Attr{{Name: "fileId", Kind: AttrString, Required: true, Check: checkUUID}}})
	Register(Spec{Name: TypeVideoEmbed, Kind: KindBlock, Projection: RoundTrip, Content: ContentNone, Flow: true,
		Attrs: []Attr{{Name: "url", Kind: AttrString, Required: true, Check: checkVideoURL}}})

	// Inline nodes.
	Register(Spec{Name: TypeText, Kind: KindInline, Projection: RoundTrip})
	Register(Spec{Name: TypeHardBreak, Kind: KindInline, Projection: RoundTrip})
	Register(Spec{Name: TypePageLink, Kind: KindInline, Projection: InlineReference,
		Attrs: []Attr{{Name: "pageId", Kind: AttrString, Required: true, Check: checkUUID}, inlineText}})
	Register(Spec{Name: TypeSectionLink, Kind: KindInline, Projection: InlineReference,
		Attrs: []Attr{
			{Name: "pageId", Kind: AttrString, Required: true, Check: checkUUID},
			{Name: "blockId", Kind: AttrString, Required: true, Check: checkUUID},
			inlineText,
		}})
	Register(Spec{Name: TypeIssueRef, Kind: KindInline, Projection: InlineReference,
		Attrs: []Attr{{Name: "issueId", Kind: AttrString, Required: true, Check: checkUUID}, inlineText}})

	// Marks, in canonical order: link outermost, code innermost.
	Register(Spec{Name: MarkLink, Kind: KindMark, Projection: RoundTrip,
		Attrs: []Attr{
			{Name: "href", Kind: AttrString, Required: true, Check: checkHref},
			{Name: "title", Kind: AttrString, Default: "", Check: checkSingleLine},
		}})
	Register(Spec{Name: MarkBold, Kind: KindMark, Projection: RoundTrip})
	Register(Spec{Name: MarkItalic, Kind: KindMark, Projection: RoundTrip})
	Register(Spec{Name: MarkStrike, Kind: KindMark, Projection: RoundTrip})
	Register(Spec{Name: MarkHighlight, Kind: KindMark, Projection: RoundTrip})
	Register(Spec{Name: MarkCode, Kind: KindMark, Projection: RoundTrip})
}

var videoURLRe = regexp.MustCompile(`^https?://(?:` +
	`(?:www\.|m\.)?youtube\.com/(?:watch\?v=|embed/|shorts/)[A-Za-z0-9_-]+(?:&[A-Za-z0-9_=-]+)*` +
	`|youtu\.be/[A-Za-z0-9_-]+` +
	`|(?:www\.|player\.)?vimeo\.com/(?:video/)?[0-9]+` +
	`|(?:www\.)?loom\.com/(?:share|embed)/[A-Za-z0-9]+` +
	`)$`)

// IsVideoURL reports whether u is a YouTube, Vimeo or Loom URL that becomes
// a video embed when it stands alone in a paragraph.
func IsVideoURL(u string) bool { return videoURLRe.MatchString(u) }

var schemeRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*):`)

// safeURL allows http, https, mailto, nucleus and scheme-less URLs, and
// nothing with control characters, spaces or angle brackets.
func safeURL(u string) bool {
	for _, r := range u {
		if r < 0x20 || r == 0x7f || r == ' ' || r == '<' || r == '>' {
			return false
		}
	}
	m := schemeRe.FindStringSubmatch(u)
	if m == nil {
		return true
	}
	switch strings.ToLower(m[1]) {
	case "http", "https", "mailto", "nucleus":
		return true
	}
	return false
}
