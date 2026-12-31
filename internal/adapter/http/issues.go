package http

import (
	"context"
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func (a *api) getToday(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	actor := s.info.Actor()
	_, ok, err := a.org.Org(r.Context(), actor, r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, ok, err := a.issues.Today(r.Context(), actor, r.PathValue("orgId"), r.URL.Query().Get("workspaceId"), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "scope not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getProjects serves one page of a workspace's projects.
func (a *api) getProjects(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, ok, err := a.issues.Projects(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getIssues serves one page of a project's issues with its statuses and
// types, filtered and sorted by the query (FR-47): status, type, assignee,
// priority, label and due may repeat; q is title text; sort, dir, group and
// today (the viewer's date, YYYY-MM-DD) once each.
func (a *api) getIssues(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, ok, err := a.issues.Issues(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("projectId"), listQuery(r), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "project not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// listQuery reads the view of a project's issues from the URL.
func listQuery(r *nethttp.Request) issues.ListQuery {
	v := r.URL.Query()
	return issues.ListQuery{
		Statuses: v["status"], Types: v["type"], Assignees: v["assignee"], Priorities: v["priority"], Labels: v["label"],
		Due: v["due"], Text: v.Get("q"), Sort: v.Get("sort"), Dir: v.Get("dir"), Group: v.Get("group"), Today: v.Get("today"),
	}
}

// getIssueOverview serves the counts of a view of a project's issues, taking
// the same query as getIssues, and with issue (an id) that issue's position
// and neighbours in the layout: list or board.
func (a *api) getIssueOverview(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	v := r.URL.Query()
	q := issues.OverviewQuery{ListQuery: listQuery(r), Layout: v.Get("layout"), IssueID: v.Get("issue")}
	o, ok, err := a.issues.Overview(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("projectId"), q)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "project not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, o)
}

// getIssue serves one issue by its PREFIX-N key (case-insensitive).
func (a *api) getIssue(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	v, ok, err := a.issues.IssueByKey(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("key"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "issue not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, v)
}

// getTimeline serves one page of an issue's timeline: its comments and its
// activity, oldest first (FR-48).
func (a *api) getTimeline(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	// ?order=newest pages from the end: the issue view opens there.
	newest := r.URL.Query().Get("order") == "newest"
	actor, orgID, issueID := s.info.Actor(), r.PathValue("orgId"), r.PathValue("issueId")
	l, ok, err := a.issues.Timeline(r.Context(), actor, orgID, issueID, cursor, limit, newest, issueEvents(a.history.ItemEvents(actor, orgID, history.ItemIssue, issueID, issues.TimelineHiddenCommands)))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "issue not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// issueEvents reads an issue's activity for its timeline through history's
// item activity reader, which applies the activity access rule.
func issueEvents(page history.ItemEventPage) issues.EventSource {
	return func(ctx context.Context, after *issues.TimelineCursor, newest bool, limit int) ([]issues.TimelineEvent, bool, error) {
		var pos *history.ItemPosition
		if after != nil {
			pos = &history.ItemPosition{At: after.At, ID: after.ID}
		}
		evs, ok, err := page(ctx, pos, newest, limit)
		out := make([]issues.TimelineEvent, len(evs))
		for k, e := range evs {
			out[k] = issues.TimelineEvent(e)
		}
		return out, ok, err
	}
}

// getAttributes serves the custom issue attributes of the organization, or
// of the workspace named by ?workspaceId with the org's it inherits (FR-49).
func (a *api) getAttributes(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	l, ok, err := a.issues.Attributes(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.URL.Query().Get("workspaceId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}
