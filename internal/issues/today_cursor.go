package issues

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"sort"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The groups of Today, as a cursor names them. The due list has no name: its
// cursors are older than the other groups.
const (
	todayDue     = ""
	todayNeeds   = "needsYou"
	todayAgents  = "agentsAtWork"
	todayChanged = "changed"
)

// todayCursor is a place in one group of Today, after the item ID; without an
// ID it is the group's start. It binds the scope, identity and calendar date
// to the original page.
type todayCursor struct {
	Org, Workspace, User, Date, Due, ID string
	Group                               string `json:",omitempty"`
	// At is the time a group other than the due list sorts by.
	At string `json:",omitempty"`
}

func (c todayCursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// readTodayCursor reads a cursor of the list that page describes; "" is the
// zero cursor.
func readTodayCursor(cursor string, page todayCursor) (todayCursor, error) {
	if cursor == "" {
		return todayCursor{}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return todayCursor{}, badCursor()
	}
	var after todayCursor
	if json.Unmarshal(b, &after) != nil || !after.valid() {
		return todayCursor{}, badCursor()
	}
	page.Group, page.Due, page.At, page.ID = after.Group, after.Due, after.At, after.ID
	if after != page {
		return todayCursor{}, badCursor()
	}
	return after, nil
}

// valid checks the place, for its group.
func (c todayCursor) valid() bool {
	switch c.Group {
	case todayDue:
		return shared.IsUUIDv7(c.ID) && ValidDate(c.Due) && c.At == ""
	case todayNeeds, todayAgents, todayChanged:
		if c.ID == "" {
			return c.Due == "" && c.At == ""
		}
		_, err := time.Parse(time.RFC3339Nano, c.At)
		return shared.IsUUIDv7(c.ID) && c.Due == "" && err == nil
	}
	return false
}

// todayRef is an item of a group, before its row is read.
type todayRef struct {
	id        string
	projectID string
	due       string    // the due list's order, earliest first
	at        time.Time // the other groups' order, newest first
	change    *TodayChange
}

func (r todayRef) compare(o todayRef) int {
	if c := cmp.Or(cmp.Compare(r.due, o.due), o.at.Compare(r.at)); c != 0 {
		return c
	}
	if r.due != "" {
		return cmp.Compare(r.id, o.id)
	}
	return cmp.Compare(o.id, r.id)
}

// todayPlaces are the cursors of a page: the k-th continues after k items.
type todayPlaces []todayCursor

func (p todayPlaces) after(k int) string {
	if k < 0 || k >= len(p) {
		return ""
	}
	return p[k].encode()
}

// pageOf sorts a group and cuts the page of at most n items after the cursor.
// more says whether items follow it.
func pageOf(refs []todayRef, base, after todayCursor, n int) (page []todayRef, places todayPlaces, more bool) {
	sort.Slice(refs, func(i, j int) bool { return refs[i].compare(refs[j]) < 0 })
	start := base
	if after.ID != "" {
		start = after
		at, _ := time.Parse(time.RFC3339Nano, after.At) // valid checked it; "" for the due list.
		last := todayRef{id: after.ID, due: after.Due, at: at}
		refs = refs[sort.Search(len(refs), func(i int) bool { return refs[i].compare(last) > 0 }):]
	}
	if more = len(refs) > n; more {
		refs = refs[:n]
	}
	places = append(places, start)
	for _, r := range refs {
		c := base
		c.ID, c.Due = r.id, r.due
		if base.Group != todayDue {
			c.At = r.at.UTC().Format(time.RFC3339Nano)
		}
		places = append(places, c)
	}
	return refs, places, more
}
