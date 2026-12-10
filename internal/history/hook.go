package history

import (
	"context"
	"encoding/json"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

var now = func() time.Time { return time.Now().UTC() }

func port(tx pipeline.Tx) Port { return tx.Port(PortHistory).(Port) }

// Versions is the pipeline's versions hook (AD-11): PreWrite before the
// handler, Record per affected item (and for a Save's or KeepAsVersion's
// item) after it. Pass it as pipeline.Hooks.Versions.
type Versions struct{}

var _ pipeline.Versions = Versions{}

type stateKey struct{}

// pre is what PreWrite found before the handler ran, per item.
type pre struct {
	// primary is the item whose undo the command records (AD-34).
	primary pipeline.ItemRef
	items   map[pipeline.ItemRef]*itemPre
	// recorded marks items already versioned by this command.
	recorded map[pipeline.ItemRef]bool
	// versions is the version this command recorded per item, for its
	// activity row.
	versions map[pipeline.ItemRef]string
}

// itemPre is one item's state before the write.
type itemPre struct {
	// existing is the version that already holds the pre-write state.
	existing string
	// snap is the pre-write state when no version holds it: a pre_write
	// version is inserted once the write turns out to change the item.
	snap     *pipeline.Snapshot
	inserted string
}

func state(c *pipeline.Call) *pre {
	if p, ok := c.State(stateKey{}).(*pre); ok {
		return p
	}
	p := &pre{items: map[pipeline.ItemRef]*itemPre{}, recorded: map[pipeline.ItemRef]bool{}, versions: map[pipeline.ItemRef]string{}}
	c.SetState(stateKey{}, p)
	return p
}

// itemOf is the versioned item a command's policy applies to before the
// handler runs: its declared version item or content write, else its target
// when that is a versioned kind (an agent's rename).
func itemOf(c *pipeline.Call) (pipeline.ItemRef, pipeline.VersionedKind, bool) {
	it, ok := pipeline.VersionItemOf(c.Command)
	if !ok {
		t := c.Command.Target()
		it = pipeline.ItemRef{Kind: t.Kind, ID: t.ID}
	}
	vk, ok := pipeline.Versioned(it.Kind)
	return it, vk, ok
}

func agent(a access.Actor) bool { return a.Kind == access.KindAgent }

// PreWrite captures, before an agent write or a restore, the state of every
// existing versioned item the command declares (or of its one version
// item), so a state without a version gets one (AD-11).
func (Versions) PreWrite(ctx context.Context, tx pipeline.Tx, c *pipeline.Call) error {
	if t, ok := c.Command.(*TrashItem); ok {
		return t.capture(ctx, tx)
	}
	policy := c.Command.History()
	if !(policy == pipeline.HistoryRestore || (policy == pipeline.HistoryContent && agent(c.Actor))) {
		return nil
	}
	st := state(c)
	primary, _, ok := itemOf(c)
	if ok {
		st.primary = primary
	}
	items := []pipeline.ItemRef{}
	if ok {
		items = append(items, primary)
	}
	if d, isDecl := c.Command.(pipeline.PreWriteDeclarer); isDecl {
		declared, err := d.PreWriteItems(ctx, tx)
		if err != nil {
			return err
		}
		items = append(items, declared...)
	}
	for _, item := range items {
		if _, seen := st.items[item]; seen {
			continue
		}
		vk, ok := pipeline.Versioned(item.Kind)
		if !ok {
			continue
		}
		snap, found, err := vk.Snapshot(ctx, tx, item.ID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		ip := &itemPre{}
		st.items[item] = ip
		latest, ok, err := port(tx).LatestState(ctx, item.Kind, item.ID)
		if err != nil {
			return err
		}
		if ok && latest.Revision == snap.Revision {
			ip.existing = latest.ID
			continue
		}
		ip.snap = &snap
	}
	return nil
}

// Record applies the command's policy to one item after the write.
func (Versions) Record(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef) error {
	vk, ok := pipeline.Versioned(item.Kind)
	if !ok {
		return nil
	}
	st := state(c)
	if st.recorded[item] {
		return nil
	}
	st.recorded[item] = true
	p := port(tx)
	if t, ok := c.Command.(*TrashItem); ok {
		v, err := t.record(ctx, p, c.Actor, item)
		if v.ID != "" {
			st.versions[item] = v.ID
		}
		return err
	}
	switch c.Command.History() {
	case pipeline.HistoryContent:
		// The pre_write version (inside recordAfter) is attributed to the
		// writer before this one, so the writer is updated after it.
		if agent(c.Actor) {
			v, err := recordAfter(ctx, tx, c, vk, item, KindAgent)
			if err != nil {
				return err
			}
			if v.ID != "" {
				st.versions[item] = v.ID
				if err := setInverse(c, item, st, v.Revision); err != nil {
					return err
				}
			}
		}
		return p.SetWriter(ctx, item.Kind, item.ID, c.Actor.UserID, c.Actor.Label())

	case pipeline.HistoryRestore:
		if r, ok := c.Command.(*RestoreVersion); ok && r.unchanged {
			return nil
		}
		v, err := recordAfter(ctx, tx, c, vk, item, KindRestore)
		if err != nil {
			return err
		}
		if r, ok := c.Command.(*RestoreVersion); ok {
			r.recorded = v
		}
		if v.ID != "" {
			st.versions[item] = v.ID
		}
		if err := setInverse(c, item, st, v.Revision); err != nil {
			return err
		}
		return p.SetWriter(ctx, item.Kind, item.ID, c.Actor.UserID, c.Actor.Label())

	case pipeline.HistorySave:
		s, ok := c.Command.(*SaveVersion)
		if !ok {
			return nil
		}
		snap, found, err := vk.Snapshot(ctx, tx, item.ID)
		if err != nil {
			return err
		}
		if !found {
			return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", item.Kind)
		}
		latest, ok, err := p.LatestState(ctx, item.Kind, item.ID)
		if err != nil {
			return err
		}
		if ok && latest.Revision == snap.Revision {
			s.recorded, s.unchanged = latest, true
			return nil
		}
		s.recorded, err = insert(ctx, p, c.Actor, item, KindSave, c.Actor.UserID, c.Actor.Label(), snap)
		return err

	case pipeline.HistoryKeep:
		k, ok := c.Command.(*KeepAsVersion)
		if !ok {
			return nil
		}
		snap, found, err := vk.Snapshot(ctx, tx, item.ID)
		if err != nil {
			return err
		}
		if !found {
			return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", item.Kind)
		}
		// The tab's tree at its base, with the item's current attributes.
		snap.Tree, snap.ContentRevision = k.tree, k.BaseContentRevision
		k.recorded, err = insert(ctx, p, c.Actor, item, KindKeptUnsaved, c.Actor.UserID, c.Actor.Label(), snap)
		if err != nil {
			return err
		}
		if _, label, ok, err := p.Writer(ctx, item.Kind, item.ID); err != nil {
			return err
		} else if ok {
			k.latestBy = label
		}
		return nil
	}
	return nil
}

// recordAfter inserts the pending pre_write version, if any, then a version
// of kind holding the item's state after the write.
func recordAfter(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, vk pipeline.VersionedKind, item pipeline.ItemRef, kind string) (Version, error) {
	p := port(tx)
	if ip := state(c).items[item]; ip != nil && ip.snap != nil && ip.inserted == "" {
		id, label, err := lastWriter(ctx, p, c.Actor, item, ip.snap.CreatedBy)
		if err != nil {
			return Version{}, err
		}
		v, err := insert(ctx, p, access.Actor{}, item, KindPreWrite, id, label, *ip.snap)
		if err != nil {
			return Version{}, err
		}
		ip.inserted = v.ID
	}
	snap, found, err := vk.Snapshot(ctx, tx, item.ID)
	if err != nil || !found {
		return Version{}, err
	}
	return insert(ctx, p, c.Actor, item, kind, c.Actor.UserID, c.Actor.Label(), snap)
}

// lastWriter is who last wrote the item, as recorded; an item no recorded
// write changed is attributed to its creator.
func lastWriter(ctx context.Context, p Port, a access.Actor, item pipeline.ItemRef, createdBy string) (string, string, error) {
	id, label, ok, err := p.Writer(ctx, item.Kind, item.ID)
	if err != nil || ok {
		return id, label, err
	}
	if createdBy == a.UserID && a.Name != "" {
		return createdBy, a.Name, nil
	}
	return createdBy, "Unknown", nil
}

func insert(ctx context.Context, p Port, a access.Actor, item pipeline.ItemRef, kind, authorID, label string, snap pipeline.Snapshot) (Version, error) {
	b, err := encode(snap)
	if err != nil {
		return Version{}, err
	}
	return p.Insert(ctx, Version{
		ID: uuid.NewV7().String(), ItemKind: item.Kind, ItemID: item.ID, Kind: kind,
		AuthorID: authorID, AuthorLabel: label, Client: a.Client,
		Revision: snap.Revision, ContentRevision: snap.ContentRevision, CreatedAt: now(),
	}, b)
}

// setInverse records the command's undo (AD-34): restoring the version
// that holds its primary item's state before it, against the revision the
// write left. Other items a command changed are versioned but not undone.
func setInverse(c *pipeline.Call, item pipeline.ItemRef, st *pre, after int64) error {
	s, ok := c.Command.(pipeline.InverseSetter)
	ip := st.items[item]
	if !ok || st.primary != item || ip == nil {
		return nil
	}
	before := ip.existing
	if ip.inserted != "" {
		before = ip.inserted
	}
	if before == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"orgId": c.Command.File().OrgID, "itemKind": item.Kind, "itemId": item.ID, "versionId": before,
		// The undo applies only while the item is as this write left it.
		"baseRevision": after,
	})
	if err != nil {
		return err
	}
	s.SetInverse(&pipeline.Inverse{Name: CmdRestoreVersion, Payload: payload})
	return nil
}
