package issues

import (
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Sort fields of a project's issue list (FR-47). Ties are broken by number,
// newest first, so pages never repeat or skip an issue.
const (
	SortNumber   = "number"
	SortTitle    = "title"
	SortStatus   = "status"
	SortType     = "type"
	SortPriority = "priority"
	SortAssignee = "assignee"
	SortDue      = "due"
	SortCreated  = "created"
	SortUpdated  = "updated"
	// SortManual is the order people give the issues by hand (issues.Reorder).
	SortManual = "manual"
)

// SortFields lists the sort fields.
var SortFields = []string{SortNumber, SortTitle, SortStatus, SortType, SortPriority, SortAssignee, SortDue, SortCreated, SortUpdated, SortManual}

// Group fields: the list or board groups by one of these (counts over the
// whole filtered list come with the first page).
const (
	GroupStatus   = "status"
	GroupType     = "type"
	GroupAssignee = "assignee"
	GroupPriority = "priority"
	GroupLabel    = "label"
	GroupNone     = "none"
)

// GroupFields lists the group fields.
var GroupFields = []string{GroupStatus, GroupType, GroupAssignee, GroupPriority, GroupLabel, GroupNone}

// Due date filters: overdue (before today, not done), due today, due within
// the next seven days from today, no due date, any due date.
const (
	DueOverdue = "overdue"
	DueToday   = "today"
	DueWeek    = "week"
	DueNone    = "none"
	DueAny     = "any"
)

// DueFilters lists the due date filters.
var DueFilters = []string{DueOverdue, DueToday, DueWeek, DueNone, DueAny}

// FilterNone in an assignee or label filter matches unassigned issues, or
// issues without a label.
const FilterNone = "none"

// Claim filters: claimed by anyone, or by no one.
const (
	ClaimedAny  = "any"
	ClaimedNone = "none"
)

// ClaimFilters lists the claim filters.
var ClaimFilters = []string{ClaimedAny, ClaimedNone}

// MaxFilterText caps the title text filter, in characters.
const MaxFilterText = 200

// ListQuery is what a caller asks of a project's issue list (FR-47): values
// within one filter match any (OR), filters all apply (AND). Statuses, types
// and labels are names or ids; assignees usernames or ids; FilterNone
// matches no assignee or no label.
type ListQuery struct {
	Statuses   []string
	Types      []string
	Assignees  []string
	Priorities []string
	Labels     []string
	Due        []string
	// Claimed is one of ClaimFilters, "" for both.
	Claimed string
	// Text matches titles containing it, case ignored.
	Text string
	// Sort is one of SortFields ("" is number); Dir is asc or desc ("" is
	// the field's own: newest first for number, created and updated, urgent
	// first for priority, otherwise ascending).
	Sort string
	Dir  string
	// Group asks for counts per value of one of GroupFields ("" or none:
	// no counts).
	Group string
	// Today is the caller's local date, YYYY-MM-DD, for the due filters;
	// "" is today in UTC.
	Today string
}

// IssueFilter is a ListQuery resolved against the project: ids only, with
// the display orders the sorts need. Store implementations build their
// query from it with bound arguments.
type IssueFilter struct {
	StatusIDs   []string
	TypeIDs     []string
	AssigneeIDs []string
	// Unassigned and NoLabel are the FilterNone choices.
	Unassigned bool
	Priorities []string
	LabelIDs   []string
	NoLabel    bool
	Due        []string
	// Claimed is one of ClaimFilters, "" for both.
	Claimed string
	// Today and WeekEnd bound the due filters (YYYY-MM-DD, WeekEnd six days
	// after Today).
	Today   string
	WeekEnd string
	Text    string
	Sort    string
	Desc    bool
	// StatusOrder, TypeOrder and AssigneeOrder are ids in display order:
	// the sort ranks of status, type and assignee.
	StatusOrder   []string
	TypeOrder     []string
	AssigneeOrder []string
	// After is the number of the last issue of the previous page (0 for
	// the first page) and AfterKey its sort key when that page was read (an
	// int64 or a string): the page continues after them in the sort order,
	// whatever happened to that issue since.
	After    int64
	AfterKey any
}

// GroupCount is the number of issues of the filtered list with one value of
// the grouped field: a status, type, label or user id, or a priority. ""
// is no assignee or no label. An issue with several labels counts once in
// each.
type GroupCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// defaultDesc is the field's own direction.
func defaultDesc(sort string) bool {
	return sort == SortNumber || sort == SortCreated || sort == SortUpdated || sort == SortPriority
}

func (q ListQuery) sortSpec() (string, bool, error) {
	sort := strings.ToLower(strings.TrimSpace(q.Sort))
	if sort == "" {
		sort = SortNumber
	}
	if !slices.Contains(SortFields, sort) {
		return "", false, shared.Invalid("sort", "sort %q is not one of %s", q.Sort, strings.Join(SortFields, ", ")).
			WithDetails(map[string]any{"reason": "sort", "valid": SortFields})
	}
	switch strings.ToLower(strings.TrimSpace(q.Dir)) {
	case "":
		return sort, defaultDesc(sort), nil
	case "asc":
		return sort, false, nil
	case "desc":
		return sort, true, nil
	}
	return "", false, shared.Invalid("dir", "dir %q is not asc or desc", q.Dir).
		WithDetails(map[string]any{"reason": "dir", "valid": []string{"asc", "desc"}})
}

// ListOrder names q's order as its cursors carry it: "" for newest first.
func ListOrder(q ListQuery) string {
	sort, desc, err := q.sortSpec()
	if err != nil || (sort == SortNumber && desc) {
		return ""
	}
	return orderName(sort, desc)
}

func orderName(sort string, desc bool) string {
	if desc {
		return sort + ".desc"
	}
	return sort + ".asc"
}

// cursorOf writes the cursor that continues after an issue: the plain
// number for the default order (as before sorting existed), else
// "sort.dir.key.number" with the issue's sort key as read with its page,
// "i" or "s" then the value, base64url.
func cursorOf(sort string, desc bool, key any, number int64) string {
	n := strconv.FormatInt(number, 10)
	if sort == SortNumber && desc {
		return n
	}
	var k string
	switch v := key.(type) {
	case int64:
		k = "i" + strconv.FormatInt(v, 10)
	case string:
		k = "s" + v
	case []byte:
		k = "s" + string(v)
	case float64:
		k = "i" + strconv.FormatInt(int64(v), 10)
	default:
		k = "s"
	}
	return orderName(sort, desc) + "." + base64.RawURLEncoding.EncodeToString([]byte(k)) + "." + n
}

// readCursor reads a cursor of the list ordered by sort and desc: the
// number and sort key of the issue it continues after.
func readCursor(cursor, sort string, desc bool) (int64, any, error) {
	if cursor == "" {
		return 0, nil, nil
	}
	if sort == SortNumber && desc {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != cursor {
			return 0, nil, badCursor()
		}
		return n, n, nil
	}
	prefix := orderName(sort, desc) + "."
	rest, ok := strings.CutPrefix(cursor, prefix)
	if !ok {
		return 0, nil, badCursor()
	}
	enc, num, ok := strings.Cut(rest, ".")
	if !ok {
		return 0, nil, badCursor()
	}
	n, err := strconv.ParseInt(num, 10, 64)
	raw, kerr := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || kerr != nil || n <= 0 || strconv.FormatInt(n, 10) != num || len(raw) == 0 {
		return 0, nil, badCursor()
	}
	switch k := string(raw[1:]); raw[0] {
	case 'i':
		v, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			return 0, nil, badCursor()
		}
		return n, v, nil
	case 's':
		return n, k, nil
	}
	return 0, nil, badCursor()
}

// orderedStatuses is the statuses in list order: category order, then rank.
func orderedStatuses(st []Status) []Status {
	out := slices.Clone(st)
	slices.SortStableFunc(out, func(a, b Status) int {
		if d := slices.Index(Categories, a.Category) - slices.Index(Categories, b.Category); d != 0 {
			return d
		}
		if c := strings.Compare(a.Rank, b.Rank); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

func orderedTypes(ty []IssueType) []IssueType {
	out := slices.Clone(ty)
	slices.SortStableFunc(out, func(a, b IssueType) int {
		if c := strings.Compare(a.Rank, b.Rank); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// clean drops empty values and repeats, keeping the order.
func clean(vs []string) []string {
	var out []string
	for _, v := range vs {
		v = strings.TrimSpace(v)
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// resolve checks every value of q against the project's lists and members
// and returns the filter the store runs; an unknown value is `validation`
// with the reason (status, type, assignee, priority, label, due, claimed, sort, dir,
// group, today, text) and, where a list exists, the valid values.
func (q ListQuery) resolve(parts IssueList, cursor string, now time.Time) (IssueFilter, string, error) {
	var f IssueFilter
	var err error
	if f.Sort, f.Desc, err = q.sortSpec(); err != nil {
		return f, "", err
	}
	group, err := q.group()
	if err != nil {
		return f, "", err
	}
	if f.After, f.AfterKey, err = readCursor(cursor, f.Sort, f.Desc); err != nil {
		return f, "", err
	}
	if err := q.resolveFields(&f, parts); err != nil {
		return f, "", err
	}
	if err := q.resolveDue(&f, now); err != nil {
		return f, "", err
	}
	if f.Claimed, err = q.claimed(); err != nil {
		return f, "", err
	}
	f.Text = strings.TrimSpace(q.Text)
	if utf8.RuneCountInString(f.Text) > MaxFilterText {
		return f, "", shared.Invalid("text", "text is longer than %d characters", MaxFilterText)
	}
	for _, s := range orderedStatuses(parts.Statuses) {
		f.StatusOrder = append(f.StatusOrder, s.ID)
	}
	for _, t := range orderedTypes(parts.Types) {
		f.TypeOrder = append(f.TypeOrder, t.ID)
	}
	for _, m := range parts.Members {
		f.AssigneeOrder = append(f.AssigneeOrder, m.UserID)
	}
	return f, group, nil
}

// group is the field to count by, "" for none.
func (q ListQuery) group() (string, error) {
	group := strings.ToLower(strings.TrimSpace(q.Group))
	if group == "" || group == GroupNone {
		return "", nil
	}
	if !slices.Contains(GroupFields, group) {
		return "", shared.Invalid("group", "group %q is not one of %s", q.Group, strings.Join(GroupFields, ", ")).
			WithDetails(map[string]any{"reason": "group", "valid": GroupFields})
	}
	return group, nil
}

// claimed is the claim filter, "" for none.
func (q ListQuery) claimed() (string, error) {
	c := strings.ToLower(strings.TrimSpace(q.Claimed))
	if c != "" && !slices.Contains(ClaimFilters, c) {
		return "", shared.Invalid("claimed", "claimed %q is not one of %s", q.Claimed, strings.Join(ClaimFilters, ", ")).
			WithDetails(map[string]any{"reason": "claimed", "valid": ClaimFilters})
	}
	return c, nil
}

// resolveFields fills in the filters on an issue's own fields, with names
// turned into ids.
func (q ListQuery) resolveFields(f *IssueFilter, parts IssueList) error {
	for _, ref := range clean(q.Statuses) {
		s, err := namedStatus(parts.Statuses, ref)
		if err != nil {
			return err
		}
		f.StatusIDs = append(f.StatusIDs, s.ID)
	}
	for _, ref := range clean(q.Types) {
		id, err := namedType(parts.Types, ref)
		if err != nil {
			return err
		}
		f.TypeIDs = append(f.TypeIDs, id)
	}
	for _, ref := range clean(q.Assignees) {
		if strings.EqualFold(ref, FilterNone) {
			f.Unassigned = true
			continue
		}
		m, ok := namedMember(parts.Members, ref, true)
		if !ok {
			// Their issues stay theirs, so the filter still finds them.
			m, ok = namedMember(parts.DeactivatedMembers, ref, true)
		}
		if !ok {
			return unknownMember(parts.Members, ref)
		}
		f.AssigneeIDs = append(f.AssigneeIDs, m.UserID)
	}
	for _, ref := range clean(q.Priorities) {
		p, err := namedPriority(ref)
		if err != nil {
			return err
		}
		f.Priorities = append(f.Priorities, p)
	}
	for _, ref := range clean(q.Labels) {
		if strings.EqualFold(ref, FilterNone) {
			f.NoLabel = true
			continue
		}
		l, ok := namedLabel(parts.Labels, ref)
		if !ok {
			return unknownLabel(parts.Labels, ref)
		}
		f.LabelIDs = append(f.LabelIDs, l.ID)
	}
	return nil
}

// resolveDue fills in the due date filters and the days they count from.
func (q ListQuery) resolveDue(f *IssueFilter, now time.Time) error {
	for _, d := range clean(q.Due) {
		d = strings.ToLower(d)
		if !slices.Contains(DueFilters, d) {
			return shared.Invalid("due", "due %q is not one of %s", d, strings.Join(DueFilters, ", ")).
				WithDetails(map[string]any{"reason": "due", "valid": DueFilters})
		}
		f.Due = append(f.Due, d)
	}
	today := strings.TrimSpace(q.Today)
	if today == "" {
		today = now.UTC().Format(time.DateOnly)
	} else if !ValidDate(today) {
		return shared.Invalid("today", "today %q is not a calendar date YYYY-MM-DD", q.Today)
	}
	t, _ := time.Parse(time.DateOnly, today) // ValidDate parsed it already.
	f.Today, f.WeekEnd = today, t.AddDate(0, 0, 6).Format(time.DateOnly)
	return nil
}

// priorityGroups is the order priority groups take: urgent first, none last.
var priorityGroups = []string{PriorityUrgent, PriorityHigh, PriorityMedium, PriorityLow, PriorityNone}

// orderGroups lists every value of the grouped field in display order, with
// its count (0 included), then values counted that the project's lists no
// longer name (an assignee who left), then "" (no assignee, no label).
func orderGroups(group string, parts IssueList, counts map[string]int) []GroupCount {
	var values []string
	switch group {
	case GroupStatus:
		for _, s := range orderedStatuses(parts.Statuses) {
			values = append(values, s.ID)
		}
	case GroupType:
		for _, t := range orderedTypes(parts.Types) {
			values = append(values, t.ID)
		}
	case GroupAssignee:
		for _, m := range parts.Members {
			values = append(values, m.UserID)
		}
	case GroupPriority:
		values = slices.Clone(priorityGroups)
	case GroupLabel:
		for _, l := range parts.Labels {
			values = append(values, l.ID)
		}
	}
	var others []string
	for v := range counts {
		if v != "" && !slices.Contains(values, v) {
			others = append(others, v)
		}
	}
	slices.Sort(others)
	values = append(values, others...)
	if group == GroupAssignee || group == GroupLabel {
		values = append(values, "")
	}
	out := make([]GroupCount, 0, len(values))
	for _, v := range values {
		out = append(out, GroupCount{Value: v, Count: counts[v]})
	}
	return out
}
