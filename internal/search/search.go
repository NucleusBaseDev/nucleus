// Package search owns organization-wide search (FR-52, FR-53, NFR-4,
// AD-24).
//
// The index is one FTS5 table per org file, a row per item title and per
// text block of its tree. kb and issues never import this package: the
// pipeline's derived-data step for "page" and "issue" items (Derived) runs
// inside every write that affects one, re-reading the title and, when the
// command wrote the tree (pipeline.ContentSource), rewriting only the
// blocks whose text changed. Queries run per org through Store and return
// only what the reader can read: live items under live containers, pages
// only in an enabled KB. An issue key (PREFIX-N) is an exact lookup, not a
// full-text match.
package search

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// PortSearch names the index's write port on one org file.
const PortSearch = "search"

// Item kinds the index holds.
const (
	KindPage  = "page"
	KindIssue = "issue"
)

// Limits.
const (
	// MaxResults is the most results one search returns.
	MaxResults = 20
	// MaxQuery is the longest query read, in characters; the rest is ignored.
	MaxQuery = 200
	// maxTerms is the most words of a query matched.
	maxTerms = 8
	// candidates is how many matching rows a search reads before access
	// is checked and items are deduplicated.
	candidates = 200
)

// Port is the index's write side on one org file, used inside a write
// transaction.
type Port interface {
	// Blocks returns the item's indexed block texts by block id (its title
	// row left out).
	Blocks(ctx context.Context, kind, id string) (map[string]string, error)
	// WriteBlocks inserts or replaces put and deletes the rows of del.
	WriteBlocks(ctx context.Context, kind, id string, put []Block, del []string) error
	// SyncTitle makes the item's title row match its stored title.
	SyncTitle(ctx context.Context, kind, id string) error
}

// Block is the text of one block of an item's tree, by its block id.
type Block struct {
	ID   string
	Text string
}

// Query is one search as the store runs it.
type Query struct {
	// Match is the FTS5 expression; empty matches nothing by text.
	Match string
	// KeyPrefix and KeyNumber name an issue key to find exactly.
	KeyPrefix string
	KeyNumber int
	// Filters; empty means all.
	WorkspaceIDs []string
	ProjectIDs   []string
	Kind         string
	Limit        int
}

// Row is one matching row: an item with its location and the matching
// text of one of its blocks (empty for a title or key match).
type Row struct {
	Kind          string
	ID            string
	Title         string
	Key           string
	WorkspaceID   string
	WorkspaceName string
	// ContainerID is the grant-bearing container read access is checked
	// on: the page's KB or the issue's project.
	ContainerID string
	ProjectID   string
	ProjectName string
	// StatusID, StatusName and StatusCategory are an issue's status.
	StatusID       string
	StatusName     string
	StatusCategory string
	FolderID       string
	FolderName     string
	// Block is the matching index row, for its snippet; 0 for a title
	// row or a key match.
	Block int64
}

// Store runs searches on an org file.
type Store interface {
	// Search returns matching rows, best first.
	Search(ctx context.Context, orgID string, q Query) ([]Row, error)
	// Snippets returns the matching text of the index rows blocks, by row,
	// with matches between MarkOpen and MarkClose. Only the few rows shown
	// get one: building a snippet is the costly part of a match.
	Snippets(ctx context.Context, orgID, match string, blocks []int64) (map[int64]string, error)
}

// Snippet markers: the store marks matches with these, and Reader turns
// them into segments.
const (
	MarkOpen  = "\x01"
	MarkClose = "\x02"
)

// Segment is a run of a snippet, matching or not.
type Segment struct {
	Text  string `json:"text"`
	Match bool   `json:"match,omitempty"`
}

// Result is one item found.
type Result struct {
	Kind          string `json:"kind"`
	ID            string `json:"id"`
	Title         string `json:"title"`
	Key           string `json:"key,omitempty"`
	WorkspaceID   string `json:"workspaceId"`
	WorkspaceName string `json:"workspaceName"`
	ProjectID     string `json:"projectId,omitempty"`
	ProjectName   string `json:"projectName,omitempty"`
	// Status is an issue's status now; nil for a page.
	Status     *Status   `json:"status,omitempty"`
	FolderID   string    `json:"folderId,omitempty"`
	FolderName string    `json:"folderName,omitempty"`
	Snippet    []Segment `json:"snippet"`
}

// Status is the status of an issue that was found.
type Status struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

// Results is a search's answer.
type Results struct {
	Query   string   `json:"query"`
	Results []Result `json:"results"`
}

// Input is a search request.
type Input struct {
	Q            string
	WorkspaceIDs []string
	ProjectIDs   []string
	// Kind is "page", "issue" or empty for both.
	Kind  string
	Limit int
}

// result is the row as it is sent, without its snippet.
func (row Row) result() Result {
	r := Result{
		Kind: row.Kind, ID: row.ID, Title: row.Title, Key: row.Key,
		WorkspaceID: row.WorkspaceID, WorkspaceName: row.WorkspaceName,
		ProjectID: row.ProjectID, ProjectName: row.ProjectName,
		FolderID: row.FolderID, FolderName: row.FolderName,
		Snippet: []Segment{},
	}
	if row.Kind == KindIssue {
		r.Status = &Status{ID: row.StatusID, Name: row.StatusName, Category: row.StatusCategory}
	}
	return r
}

// Reader answers searches.
type Reader struct{ store Store }

// NewReader returns a Reader over store.
func NewReader(s Store) *Reader { return &Reader{store: s} }

// Search finds the pages and issues of the organization matching in.Q
// that the actor can read, best first. An organization the actor can't
// see is not_found; a bad filter is invalid.
func (r *Reader) Search(ctx context.Context, a access.Actor, orgID string, in Input) (Results, error) {
	if a.IsAnonymous() || !access.Visible(a, access.Target{Kind: "org", ID: orgID, OrgID: orgID}) {
		return Results{}, shared.NotFound("organization")
	}
	if in.Kind != "" && in.Kind != KindPage && in.Kind != KindIssue {
		return Results{}, pipeline.Errorf(pipeline.CodeValidation, "kind must be page or issue")
	}
	if len(in.WorkspaceIDs) > 50 || len(in.ProjectIDs) > 50 {
		return Results{}, pipeline.Errorf(pipeline.CodeValidation, "at most 50 workspaces and 50 projects")
	}
	q := []rune(strings.TrimSpace(in.Q))
	if len(q) > MaxQuery {
		q = q[:MaxQuery]
	}
	out := Results{Query: string(q), Results: []Result{}}
	limit := in.Limit
	if limit <= 0 || limit > MaxResults {
		limit = MaxResults
	}
	query := Query{Match: Match(string(q)), WorkspaceIDs: in.WorkspaceIDs, ProjectIDs: in.ProjectIDs, Kind: in.Kind, Limit: candidates}
	query.KeyPrefix, query.KeyNumber = Key(string(q))
	if query.Match == "" && query.KeyPrefix == "" {
		return out, nil
	}
	rows, err := r.store.Search(ctx, orgID, query)
	if err != nil {
		return Results{}, err
	}
	readable := map[string]bool{}
	index := map[string]int{}
	// block is each result's best matching text row: a title row ranked
	// first lends its place, and the item's best text match its snippet.
	block := map[int]int64{}
	for _, row := range rows {
		k := row.Kind + ":" + row.ID
		if i, seen := index[k]; seen {
			if block[i] == 0 {
				block[i] = row.Block
			}
			continue
		}
		if len(out.Results) == limit {
			continue
		}
		target := access.Target{Kind: "kb", ID: row.ContainerID, OrgID: orgID}
		if row.Kind == KindIssue {
			target.Kind = "project"
		}
		ok, seen := readable[target.Kind+":"+target.ID]
		if !seen {
			ok = access.CanRead(a, target)
			readable[target.Kind+":"+target.ID] = ok
		}
		if !ok {
			continue
		}
		index[k] = len(out.Results)
		block[len(out.Results)] = row.Block
		out.Results = append(out.Results, row.result())
	}
	var blocks []int64
	for _, b := range block {
		if b != 0 {
			blocks = append(blocks, b)
		}
	}
	if len(blocks) == 0 {
		return out, nil
	}
	snips, err := r.store.Snippets(ctx, orgID, query.Match, blocks)
	if err != nil {
		return Results{}, err
	}
	for i, b := range block {
		if s := snips[b]; s != "" {
			out.Results[i].Snippet = Segments(s)
		}
	}
	return out, nil
}

// Terms splits a query into its words, lower-cased: runs of letters and
// digits, as the index's tokenizer splits text.
func Terms(q string) []string {
	words := strings.FieldsFunc(strings.ToLower(q), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if len(words) > maxTerms {
		words = words[:maxTerms]
	}
	return words
}

// Match builds the FTS5 expression for q: every word must appear, and the
// last one, when it has two characters or more, matches as a prefix so
// results follow typing.
func Match(q string) string {
	words := Terms(q)
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = `"` + w + `"`
		if i == len(words)-1 && len([]rune(w)) >= 2 {
			parts[i] += "*"
		}
	}
	return strings.Join(parts, " ")
}

// Key reads q as an issue key, PREFIX-N with any case; ok prefixes are
// upper-cased. It returns "" when q is not a key.
func Key(q string) (prefix string, number int) {
	p, n, ok := strings.Cut(strings.TrimSpace(q), "-")
	if !ok || p == "" || n == "" || len(p) > 10 {
		return "", 0
	}
	for i, r := range p {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r))) {
			return "", 0
		}
	}
	num, err := strconv.Atoi(n)
	if err != nil || num < 1 || strings.HasPrefix(n, "+") {
		return "", 0
	}
	return strings.ToUpper(p), num
}

// Segments splits a marked snippet into runs.
func Segments(s string) []Segment {
	out := []Segment{}
	for s != "" {
		i := strings.Index(s, MarkOpen)
		if i < 0 {
			out = append(out, Segment{Text: s})
			break
		}
		if i > 0 {
			out = append(out, Segment{Text: s[:i]})
		}
		s = s[i+len(MarkOpen):]
		j := strings.Index(s, MarkClose)
		if j < 0 {
			j = len(s)
		}
		if j > 0 {
			out = append(out, Segment{Text: s[:j], Match: true})
		}
		s = strings.TrimPrefix(s[j:], MarkClose)
	}
	return out
}
