// Package events limits invalidations to readable scopes (AD-15).
package events

import (
	"slices"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Visible returns events for containers the current actor can read. Redact
// either side of a move independently so an unseen destination stays private.
func Visible(actor access.Actor, orgID string, changes []pipeline.Event) []pipeline.Event {
	allowed := func(ref pipeline.ItemRef) bool {
		return ref.ID != "" && access.CanRead(actor, access.Target{OrgID: orgID, ID: ref.ID, Kind: ref.Kind})
	}
	var out []pipeline.Event
	resync := false
	for _, e := range changes {
		if !allowed(e.OldContainer) {
			e.OldContainer = pipeline.ItemRef{}
		}
		if !allowed(e.NewContainer) {
			e.NewContainer = pipeline.ItemRef{}
		}
		if e.OldContainer.ID != "" || e.NewContainer.ID != "" {
			out = append(out, e)
		} else if (e.Kind == "project" || e.Kind == "workspace") && slices.Contains(e.Fields, "trash") {
			// Trashing a scope can remove the grant that would have allowed
			// the old container's event. Recheck cached access without its ID.
			resync = true
		}
	}
	if resync {
		out = append(out, pipeline.Event{Kind: "resync"})
	}
	return out
}

// InstanceKinds returns generic invalidations for this actor. Never forward
// the persisted audience fields. Instance policies may affect every session.
func InstanceKinds(actor access.Actor, changes []pipeline.Event) []pipeline.Event {
	var out []pipeline.Event
	var accessRefresh, instanceRefresh bool
	for _, event := range changes {
		switch event.Kind {
		case "access_changed":
			accessRefresh = accessRefresh || event.AudienceUserID == actor.UserID
		case "instance_changed":
			instanceRefresh = instanceRefresh || event.AudienceOrgID == "" || actor.Root ||
				access.Visible(actor, access.Target{OrgID: event.AudienceOrgID, Kind: "org", ID: event.AudienceOrgID})
		}
	}
	if accessRefresh {
		out = append(out, pipeline.Event{Kind: "access_changed"})
	}
	if instanceRefresh {
		out = append(out, pipeline.Event{Kind: "instance_changed"})
	}
	return out
}
