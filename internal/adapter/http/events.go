package http

import (
	"encoding/json"
	"fmt"
	nethttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/events"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

type eventCursor struct{ instance, organization int64 }

func parseEventCursor(id, epoch string) (eventCursor, bool) {
	start := eventCursor{-1, -1}
	if id == "" {
		return start, true
	}
	id, matches := strings.CutPrefix(id, epoch+".")
	if !matches {
		return start, false
	}
	left, right, ok := strings.Cut(id, ".")
	a, errA := strconv.ParseInt(left, 10, 64)
	b, errB := strconv.ParseInt(right, 10, 64)
	if !ok || errA != nil || errB != nil || a < 0 || b < 0 {
		return start, false
	}
	return eventCursor{a, b}, true
}

// getEvents keeps no transaction open between polls. Both file cursors travel
// together in Last-Event-ID, including on an idle stream's first connection.
func (a *api) getEvents(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	ctx := r.Context()
	orgID := r.PathValue("orgId")
	if _, ok, err := a.org.Org(ctx, s.info.Actor(), orgID); err != nil {
		WriteError(w, err)
		return
	} else if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := nethttp.NewResponseController(w)
	epoch := w.Header().Get(epochHeader)
	cursor, valid := parseEventCursor(r.Header.Get("Last-Event-ID"), epoch)
	send := func(changes []pipeline.Event) error {
		data, err := json.Marshal(changes)
		if err != nil {
			return err
		}
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
		if _, err := fmt.Fprintf(w, "id: %s.%d.%d\ndata: %s\n\n", epoch, cursor.instance, cursor.organization, data); err != nil {
			return err
		}
		return controller.Flush()
	}
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	checked := time.Now()
	first := true
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.shutdown:
			return
		default:
		}
		instance, err := a.events.ReadEvents(ctx, pipeline.InstanceFile(), cursor.instance)
		if err != nil {
			return
		}
		batch, err := a.events.ReadEvents(ctx, pipeline.OrgFile(orgID), cursor.organization)
		if err != nil {
			if ctx.Err() == nil {
				_ = send([]pipeline.Event{{Kind: "resync"}})
			}
			return
		}
		changed := cursor.instance != instance.Cursor || cursor.organization != batch.Cursor
		cursor = eventCursor{instance.Cursor, batch.Cursor}
		heartbeat := time.Since(checked) >= 20*time.Second
		if first || changed || heartbeat {
			// A stream never extends a session's idle lifetime. Rebuild grants
			// before delivery, even if an instance invalidation is still queued.
			info, ok, err := a.org.Session(ctx, s.info.Hash, a.now())
			if err != nil || !ok {
				return
			}
			actor := info.Actor()
			if _, ok, err := a.org.Org(ctx, actor, orgID); err != nil {
				return
			} else if !ok {
				_ = send([]pipeline.Event{{Kind: "resync"}})
				return
			}
			var changes []pipeline.Event
			if !valid || batch.Resync || instance.Resync {
				changes = []pipeline.Event{{Kind: "resync"}}
				valid = true
			} else {
				changes = events.Visible(actor, orgID, batch.Events)
				changes = append(changes, events.InstanceKinds(actor, instance.Events)...)
			}
			if first || heartbeat || len(changes) > 0 {
				if len(changes) == 0 {
					changes = []pipeline.Event{}
				}
				if send(changes) != nil {
					return
				}
				checked = time.Now()
			}
			first = false
		}
		if len(batch.Events) == 256 || len(instance.Events) == 256 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-a.shutdown:
			return
		case <-ticker.C:
		}
	}
}
