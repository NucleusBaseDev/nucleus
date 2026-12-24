package doc

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Resolver resolves the human targets an agent may write, such as
// `nucleus://issue/ENG-7` or `nucleus://page/Docs/Setup`, to ids. The
// caller supplies it; doc does no lookups of its own. A target it cannot
// resolve stays a plain link.
type Resolver interface {
	// ResolveIssue maps an issue key (PREFIX-N) to the issue id.
	ResolveIssue(key string) (id string, ok bool)
	// ResolvePage maps a page path (slash-separated, URL-decoded) to the
	// page id.
	ResolvePage(path string) (id string, ok bool)
}

// SectionResolver is implemented by a Resolver that can also resolve a
// section link by heading, such as `nucleus://page/Ops/Runbook#Deploy`: it
// maps a heading reference (block id, text or path, AD-31) on the page with
// the id to the heading's block id. Without it, only a fragment that is
// already a block id makes a section link.
type SectionResolver interface {
	ResolveSection(pageID, ref string) (blockID string, ok bool)
}

// FileResolver is implemented by a Resolver that knows uploaded files
// (AD-20): an attachment directive whose file is not already in the old
// tree is kept when KnownFile reports the file exists in the organization
// and the writer can read the item it belongs to. Without it, such a
// directive is dropped.
type FileResolver interface {
	KnownFile(id string) bool
}

// SelfResolver is implemented by a Resolver converting a page's own
// content: SelfPage is that page's id. A same-page link (`[x](#Rules)`), or a
// section link to the page itself, then resolves against the page's new
// tree, after conversion. Without it, such a link stays a plain link.
type SelfResolver interface {
	SelfPage() string
}

// WarnUnresolvedLink prefixes the warning for a page, section or issue link
// that resolved to nothing and stays a plain link; the link's href follows.
const WarnUnresolvedLink = "unresolved_link:"

var mdParser = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(
		parser.WithBlockParsers(
			// Before the marker parser, which takes every other directive.
			util.Prioritized(htmlParser{}, 840),
			util.Prioritized(markerParser{}, 850),
		),
		parser.WithInlineParsers(
			util.Prioritized(highlightParser{}, 500),
			// Before the link parser (200), which takes every other `[`.
			util.Prioritized(keyParser{}, 150),
		),
	),
).Parser()

// FromMarkdown parses Markdown (canonical or not) into a tree with fresh
// block ids. Raw HTML is dropped, apart from `<br>` (a hard break) and the
// `<details>` toggle. Explicit nucleus:// issue and page links, and a bare
// `[PREFIX-N]` whose key resolves, become inline references, resolving keys
// and paths through r (which may be nil). An unresolved target stays a plain
// link or plain text.
func FromMarkdown(md string, r Resolver) (*Doc, error) {
	d, _, err := FromMarkdownWithWarnings(md, r)
	return d, err
}

// FromMarkdownWithWarnings reports content or formatting discarded by conversion.
func FromMarkdownWithWarnings(md string, r Resolver) (*Doc, []string, error) {
	d, warnings, pending, err := prepareMarkdown(md).convert(r)
	if err != nil {
		return nil, nil, err
	}
	if err := resolvePending(d, pending, &warnings); err != nil {
		return nil, nil, err
	}
	return d, warnings, nil
}

// parsedMarkdown keeps the source bytes used by Goldmark together with its AST.
type parsedMarkdown struct {
	src                 []byte
	root                ast.Node
	replacedInvalidText bool
	summaries           map[string]*parsedInline
}

// mainParseHook is nil in production; tests use it to observe all main parses.
var mainParseHook func()

func prepareMarkdown(md string) *parsedMarkdown {
	if mainParseHook != nil {
		mainParseHook()
	}
	replacedInvalidText := !utf8.ValidString(md) || strings.ContainsRune(md, '\x00')
	// CommonMark reads NUL and invalid UTF-8 as U+FFFD; do it up front so
	// the tree holds only valid text.
	md = strings.ReplaceAll(strings.ToValidUTF8(md, "\uFFFD"), "\x00", "\uFFFD")
	md = strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n")
	src := []byte(md)
	root := mdParser.Parse(text.NewReader(src))
	return &parsedMarkdown{src: src, root: root, replacedInvalidText: replacedInvalidText}
}

// convert returns the tree with its same-page links still pending:
// resolvePending finishes them against the final tree.
func (p *parsedMarkdown) convert(r Resolver) (*Doc, []string, map[string]pendingLink, error) {
	warnings := []string{}
	c := &conv{src: p.src, r: r, warnings: &warnings, summaries: p.summaries}
	if s, ok := r.(SelfResolver); ok && r != nil {
		if c.self = strings.ToLower(s.SelfPage()); isCanonicalUUID(c.self) {
			c.pending = map[string]pendingLink{}
		} else {
			c.self = ""
		}
	}
	if p.replacedInvalidText {
		c.warn("invalid_text_replaced")
	}
	d := &Doc{SchemaVersion: SchemaVersion, Content: c.blocks(p.root)}
	if c.tooDeep {
		return nil, nil, nil, tooDeep()
	}
	if c.refused != nil {
		return nil, nil, nil, c.refused
	}
	if d.Content == nil {
		d.Content = []*Node{}
	}
	AssignIDs(d)
	if err := Validate(d); err != nil {
		return nil, nil, nil, err
	}
	return d, warnings, c.pending, nil
}

type conv struct {
	src []byte
	r   Resolver
	// Prepared syntax contains no resolved references or converted nodes.
	summaries map[string]*parsedInline
	// literalKeys keeps a bare `[KEY]` as text: inside a link, and in text
	// that cannot hold a reference (an image's alt text).
	literalKeys bool
	// depth counts nested quotes, lists, toggles and directives; tooDeep
	// records that it passed MaxNesting, where conversion stops descending.
	depth   int
	tooDeep bool
	// refused is why the Markdown cannot be converted, or nil.
	refused             *ValidationError
	warnings            *[]string
	taskCheckboxHandled bool
	// self is the id of the page being converted ("" when not a page, or
	// unknown); pending holds its same-page links by placeholder block id.
	self    string
	pending map[string]pendingLink
}

func (c *conv) warn(code string) {
	if c.warnings != nil && !slices.Contains(*c.warnings, code) {
		*c.warnings = append(*c.warnings, code)
	}
}
