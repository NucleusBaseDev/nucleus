package http

import (
	"context"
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
	epoch := w.Header().Get(epochHeader)
	cursor, valid := parseEventCursor(r.Header.Get("Last-Event-ID"), epoch)
	st := &eventStream{
		a: a, w: w, controller: nethttp.NewResponseController(w),
		sessionHash: s.info.Hash, orgID: orgID, epoch: epoch,
		cursor: cursor, resync: !valid, first: true,
	}
	st.run(ctx)
}

// eventStream is one client's open stream.
type eventStream struct {
	a           *api
	w           nethttp.ResponseWriter
	controller  *nethttp.ResponseController
	sessionHash string
	orgID       string
	epoch       string
	cursor      eventCursor
	// resync is set until a client whose Last-Event-ID can't be used is told
	// to reload.
	resync bool
	// first is set until the opening frame, which is sent even when empty.
	first bool
	// checked is when the session was last checked and a frame sent.
	checked time.Time
}

// run polls until the client leaves, the server shuts down or the stream may
// no longer be served.
func (s *eventStream) run(ctx context.Context) {
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	s.checked = time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.a.shutdown:
			return
		default:
		}
		more, open := s.poll(ctx)
		if !open {
			return
		}
		if more {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.a.shutdown:
			return
		case <-ticker.C:
		}
	}
}

// poll reads what both files hold past the cursor and delivers it. more says
// that a file may hold further events now; open, that the stream goes on.
func (s *eventStream) poll(ctx context.Context) (more, open bool) {
	instance, err := s.a.events.ReadEvents(ctx, pipeline.InstanceFile(), s.cursor.instance)
	if err != nil {
		return false, false
	}
	batch, err := s.a.events.ReadEvents(ctx, pipeline.OrgFile(s.orgID), s.cursor.organization)
	if err != nil {
		if ctx.Err() == nil {
			_ = s.sendResync() // the stream ends either way
		}
		return false, false
	}
	changed := s.cursor.instance != instance.Cursor || s.cursor.organization != batch.Cursor
	s.cursor = eventCursor{instance.Cursor, batch.Cursor}
	heartbeat := time.Since(s.checked) >= 20*time.Second
	if s.first || changed || heartbeat {
		if !s.deliver(ctx, instance, batch, heartbeat) {
			return false, false
		}
		s.first = false
	}
	return len(batch.Events) == 256 || len(instance.Events) == 256, true
}

// deliver sends the client the events it may see, and reports whether the
// stream goes on. A stream never extends a session's idle lifetime. It rebuilds
// the grants before delivery, even if an instance invalidation is still queued.
func (s *eventStream) deliver(ctx context.Context, instance, batch pipeline.EventBatch, heartbeat bool) bool {
	info, ok, err := s.a.org.Session(ctx, s.sessionHash, s.a.now())
	if err != nil || !ok {
		return false
	}
	actor := info.Actor()
	if _, ok, err := s.a.org.Org(ctx, actor, s.orgID); err != nil {
		return false
	} else if !ok {
		_ = s.sendResync() // the stream ends either way
		return false
	}
	changes := []pipeline.Event{}
	if s.resync || batch.Resync || instance.Resync {
		changes = append(changes, pipeline.Event{Kind: "resync"})
		s.resync = false
	} else {
		changes = append(changes, events.Visible(actor, s.orgID, batch.Events)...)
		changes = append(changes, events.InstanceKinds(actor, instance.Events)...)
	}
	if s.first || heartbeat || len(changes) > 0 {
		if s.send(changes) != nil {
			return false
		}
		s.checked = time.Now()
	}
	return true
}

func (s *eventStream) sendResync() error { return s.send([]pipeline.Event{{Kind: "resync"}}) }

// send writes and flushes one frame. Its id carries both cursors.
func (s *eventStream) send(changes []pipeline.Event) error {
	data, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	// A writer without deadlines still streams, so their errors don't matter.
	_ = s.controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer func() { _ = s.controller.SetWriteDeadline(time.Time{}) }()
	if _, err := fmt.Fprintf(s.w, "id: %s.%d.%d\ndata: %s\n\n", s.epoch, s.cursor.instance, s.cursor.organization, data); err != nil {
		return err
	}
	return s.controller.Flush()
}
