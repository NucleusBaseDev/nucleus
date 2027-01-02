package http

import (
	"context"
	nethttp "net/http"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// getToday reads the groups of Today, of one workspace or of all. It never
// counts as a visit: the web app sends issues.OpenToday when the screen opens.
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
	l, ok, err := a.issues.Today(r.Context(), actor, r.PathValue("orgId"), r.URL.Query().Get("workspaceId"), cursor, limit,
		todayHistory(a.history.As(actor, r.PathValue("orgId"))))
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

// todayHistory gives issues what Today shows from the activity, through
// history's reader, which applies the activity access rule.
func todayHistory(v history.Viewer) issues.TodayHistory {
	return issues.TodayHistory{
		Changed: func(ctx context.Context, workspaceID string, since time.Time) ([]issues.TodayChange, bool, error) {
			items, partial, err := v.ChangedItems(ctx, workspaceID, since)
			out := make([]issues.TodayChange, len(items))
			for k, it := range items {
				out[k] = issues.TodayChange{ItemKind: it.Item.Kind, ItemID: it.Item.ID, ItemName: it.Name, Changes: it.Changes,
					Last: issues.TodayLastChange{At: it.Last.At, ActorID: it.Last.ActorID, ActorLabel: it.Last.ActorLabel, ActorKind: it.Last.ActorKind,
						Client: it.Last.Client, Command: it.Last.Command, Action: it.Last.Action, ChangedFields: it.Last.ChangedFields, Changes: it.Last.Changes}}
			}
			return out, partial, err
		},
		StatusSince: v.StatusSince,
	}
}
