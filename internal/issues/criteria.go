package issues

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

// What a project's screen shows beside its issues: how many acceptance
// criteria each one has, and how many issues were done this week.

// Criteria counts an issue's acceptance criteria: the task items CheckCriteria
// ticks under DefaultCriteriaSection. Total is 0 when there are none.
type Criteria struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// StoredDescription is an issue's description as stored.
type StoredDescription struct {
	IssueID         string
	ContentRevision int64
	Content         json.RawMessage
}

// CriteriaStore reads what the criteria are counted in.
type CriteriaStore interface {
	// Descriptions calls each with the descriptions of the issues, in no
	// order, one at a time: together they may be too large to hold.
	Descriptions(ctx context.Context, orgID string, ids []string, each func(StoredDescription) error) error
}

// DoneWeek is how far back "done this week" goes.
const DoneWeek = 7 * 24 * time.Hour

// DoneStore counts finished issues.
type DoneStore interface {
	// DoneSince counts the project's live issues in a done status that came
	// there since then.
	DoneSince(ctx context.Context, orgID, projectID string, since time.Time) (int64, error)
}

// countCriteria counts in a stored description. One that can't be read has no
// criteria here: opening the issue is what reports it.
func countCriteria(ctx context.Context, content json.RawMessage) (Criteria, error) {
	release, err := doc.AcquireValidation(ctx, len(content))
	if err != nil {
		return Criteria{}, err
	}
	defer release()
	var c Criteria
	if c.Done, c.Total, err = doc.CountStoredTaskItems(content, DefaultCriteriaSection); err != nil {
		return Criteria{}, nil
	}
	return c, nil
}

// writtenCriteria counts in the description a command just wrote, nil for a
// large one, which would hold up the writer: the next read counts it. The
// count isn't cached, since the write may still be rolled back.
func writtenCriteria(ctx context.Context, p DescriptionPort, issueID string) (*Criteria, error) {
	content, _, _, err := p.Description(ctx, issueID)
	if err != nil || len(content) > doc.LargeDocumentBytes {
		return nil, err
	}
	c, err := countCriteria(ctx, content)
	return &c, err
}

// CountCriteria fills in the issue's Criteria.
func (v *IssueView) CountCriteria(ctx context.Context) error {
	c, err := countCriteria(ctx, v.Issue.Description)
	v.Issue.Criteria = &c
	return err
}

// ScreenIssues is Issues with what the web app's List and Board show beside
// the rows: each issue's Criteria, and DoneThisWeek.
func (r *Reader) ScreenIssues(ctx context.Context, a access.Actor, orgID, projectID string, q ListQuery, cursor string, limit int) (IssueList, bool, error) {
	l, ok, err := r.Issues(ctx, a, orgID, projectID, q, cursor, limit)
	if err != nil || !ok {
		return IssueList{}, false, err
	}
	if l.DoneThisWeek, err = r.store.DoneSince(ctx, orgID, projectID, now().Add(-DoneWeek)); err != nil {
		return IssueList{}, false, err
	}
	err = r.addCriteria(ctx, orgID, l.Issues)
	return l, err == nil, err
}

// addCriteria fills in the Criteria of the issues. It reads the descriptions
// of those alone whose count isn't cached.
func (r *Reader) addCriteria(ctx context.Context, orgID string, is []Issue) error {
	at := map[string]int{}
	var ids []string
	for k, i := range is {
		if c, ok := r.criteria.get(orgID, i.ID, i.ContentRevision); ok {
			is[k].Criteria = &c
			continue
		}
		at[i.ID] = k
		ids = append(ids, i.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	return r.store.Descriptions(ctx, orgID, ids, func(d StoredDescription) error {
		c, err := countCriteria(ctx, d.Content)
		if err != nil {
			return err
		}
		// Written since the issues were read, it may be newer than they are.
		r.criteria.put(orgID, d.IssueID, d.ContentRevision, c)
		is[at[d.IssueID]].Criteria = &c
		return nil
	})
}

// criteriaCacheSize is how many issues' counts one half of the cache holds:
// the cache takes a few MB when full.
const criteriaCacheSize = 20_000

type criteriaKey struct{ orgID, issueID string }

type countedCriteria struct {
	contentRevision int64
	criteria        Criteria
}

// criteriaCache keeps the newest count of each issue, with the content
// revision it was made of. It has two halves: when the recent one is full it
// becomes the old one, and what nobody asked for meanwhile is dropped.
type criteriaCache struct {
	mu          sync.Mutex
	recent, old map[criteriaKey]countedCriteria
}

func (c *criteriaCache) get(orgID, issueID string, contentRevision int64) (Criteria, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k := criteriaKey{orgID, issueID}
	v, ok := c.recent[k]
	if !ok {
		if v, ok = c.old[k]; ok {
			c.add(k, v)
		}
	}
	return v.criteria, ok && v.contentRevision == contentRevision
}

func (c *criteriaCache) put(orgID, issueID string, contentRevision int64, n Criteria) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.add(criteriaKey{orgID, issueID}, countedCriteria{contentRevision, n})
}

func (c *criteriaCache) add(k criteriaKey, v countedCriteria) {
	if c.recent == nil || len(c.recent) >= criteriaCacheSize {
		c.old, c.recent = c.recent, map[criteriaKey]countedCriteria{}
	}
	c.recent[k] = v
}
