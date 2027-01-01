package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The AI and Non-AI tags of folders and pages: a folder passes its tag on
// to what is inside it.

func (p kbSQL) SetTag(ctx context.Context, kind, id string, tag kb.Tag) error {
	switch kind {
	case kb.KindFolder:
		return p.exec(ctx, `UPDATE folder SET tag = ? WHERE org_id = ? AND folder_id = ?`, nullable(string(tag)), p.orgID, id)
	case kb.KindPage:
		return p.exec(ctx, `UPDATE page SET tag = ? WHERE org_id = ? AND page_id = ?`, nullable(string(tag)), p.orgID, id)
	}
	return fmt.Errorf("sqlite: no kb item kind %q", kind)
}

// nearestTag is the nearest tag of a folder or page up its folder chain, and
// the item that carries it: the page or folder itself, or a folder above it.
func nearestTag(ctx context.Context, q Querier, orgID, kind, id string) (kb.Tag, pipeline.ItemRef, error) {
	folder := id
	if kind == kb.KindPage {
		var own string
		err := q.QueryRowContext(ctx,
			`SELECT COALESCE(tag, ''), folder_id FROM page WHERE org_id = ? AND page_id = ? AND trash_unit_id IS NULL`,
			orgID, id).Scan(&own, &folder)
		if errors.Is(err, sql.ErrNoRows) {
			return kb.TagNone, pipeline.ItemRef{}, nil
		}
		if err != nil || own != "" {
			return kb.Tag(own), pipeline.ItemRef{Kind: kb.KindPage, ID: id}, err
		}
	}
	var tag, on string
	err := q.QueryRowContext(ctx, `
		WITH RECURSIVE up(id, parent, tag, depth) AS (
			SELECT folder_id, parent_id, tag, 0 FROM folder
			 WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL
			UNION ALL
			SELECT f.folder_id, f.parent_id, f.tag, up.depth + 1 FROM folder f JOIN up ON f.folder_id = up.parent
			 WHERE f.org_id = ? AND f.trash_unit_id IS NULL AND up.tag IS NULL AND up.depth < ?
		)
		SELECT tag, id FROM up WHERE tag IS NOT NULL ORDER BY depth LIMIT 1`, orgID, folder, orgID, maxDepth).Scan(&tag, &on)
	if errors.Is(err, sql.ErrNoRows) {
		return kb.TagNone, pipeline.ItemRef{}, nil
	}
	return kb.Tag(tag), pipeline.ItemRef{Kind: kb.KindFolder, ID: on}, err
}

func effectiveTag(ctx context.Context, q Querier, orgID, kind, id string) (kb.Tag, error) {
	tag, _, err := nearestTag(ctx, q, orgID, kind, id)
	return tag, err
}

func (p kbSQL) EffectiveTag(ctx context.Context, kind, id string) (kb.Tag, error) {
	return effectiveTag(ctx, p.q, p.orgID, kind, id)
}

func (p kbSQL) HasNonAIBelow(ctx context.Context, folderID string) (bool, error) {
	// UNION (not UNION ALL) ends a corrupt cycle.
	var found bool
	err := p.q.QueryRowContext(ctx, `
		WITH RECURSIVE down(id) AS (
			VALUES (?)
			UNION
			SELECT f.folder_id FROM folder f JOIN down ON f.parent_id = down.id
			 WHERE f.org_id = ? AND f.trash_unit_id IS NULL
		)
		SELECT EXISTS (SELECT 1 FROM folder f JOIN down ON f.folder_id = down.id
		                WHERE f.org_id = ? AND f.folder_id <> ? AND f.tag = 'non_ai' AND f.trash_unit_id IS NULL)
		    OR EXISTS (SELECT 1 FROM page p JOIN down ON p.folder_id = down.id
		                WHERE p.org_id = ? AND p.tag = 'non_ai' AND p.trash_unit_id IS NULL)`,
		folderID, p.orgID, p.orgID, folderID, p.orgID).Scan(&found)
	return found, err
}

// A unit's rows are exactly what a restore brings back.
func (p kbSQL) TrashedNonAI(ctx context.Context, kind, id string) (bool, error) {
	root := `SELECT trash_unit_id, folder_id FROM page WHERE org_id = ?1 AND page_id = ?2 AND trash_unit_id IS NOT NULL`
	if kind == kb.KindFolder {
		root = `SELECT trash_unit_id, parent_id FROM folder WHERE org_id = ?1 AND folder_id = ?2 AND trash_unit_id IS NOT NULL`
	}
	// The unit's rows have no index. Most calls are about an item that isn't in
	// the trash, such as one being created, and end here.
	var unit string
	var above sql.NullString
	err := p.q.QueryRowContext(ctx, root, p.orgID, id).Scan(&unit, &above)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var found bool
	err = p.q.QueryRowContext(ctx, `
		WITH RECURSIVE up(id) AS (
			VALUES (?2)
			UNION
			SELECT f.parent_id FROM folder f JOIN up ON f.folder_id = up.id WHERE f.org_id = ?1
		)
		SELECT EXISTS (SELECT 1 FROM folder f JOIN up ON f.folder_id = up.id WHERE f.org_id = ?1 AND f.tag = 'non_ai')
		    OR EXISTS (SELECT 1 FROM folder f WHERE f.org_id = ?1 AND f.trash_unit_id = ?3 AND f.tag = 'non_ai')
		    OR EXISTS (SELECT 1 FROM page p WHERE p.org_id = ?1 AND p.trash_unit_id = ?3 AND p.tag = 'non_ai')`,
		p.orgID, above, unit).Scan(&found)
	return found, err
}

func (s KBStore) EffectiveTag(ctx context.Context, orgID, kind, id string) (tag kb.Tag, err error) {
	_, err = s.readOrg(ctx, orgID, func(q Querier) error {
		tag, err = effectiveTag(ctx, q, orgID, kind, id)
		return err
	})
	return tag, err
}

// aiNoteSQL reads who set the AI tag of ?2 ?3 (its newest tag command, when
// that set the tag) and when an agent last wrote the page ?4. Both walk
// activity_item from the newest row and stop at the first match.
const aiNoteSQL = `
	SELECT COALESCE((SELECT CASE WHEN command IN (?5, ?6) THEN actor_label ELSE '' END FROM activity
	                  WHERE org_id = ?1 AND item_kind = ?2 AND item_id = ?3 AND command IN (?5, ?6, ?7, ?8)
	                  ORDER BY created_at DESC, activity_id DESC LIMIT 1), ''),
	       COALESCE((SELECT updated_at FROM activity
	                  WHERE org_id = ?1 AND item_kind = 'page' AND item_id = ?4 AND actor_kind = 'agent'
	                    AND command IN (?9, ?10, ?11, ?12)
	                  ORDER BY created_at DESC, activity_id DESC LIMIT 1), '')`

func aiNoteArgs(orgID string, tagged pipeline.ItemRef, pageID string) []any {
	return []any{orgID, tagged.Kind, tagged.ID, pageID,
		kb.CmdSetAITag, kb.CmdSetUserAITag, kb.CmdSetNonAITag, kb.CmdRemoveTag,
		kb.CmdCreatePage, kb.CmdUpdatePageContent, kb.CmdUpdatePageSection, kb.CmdLinkPage}
}

func (s KBStore) AINote(ctx context.Context, orgID, pageID string) (note *kb.AINote, err error) {
	_, err = s.readOrg(ctx, orgID, func(q Querier) error {
		tag, on, err := nearestTag(ctx, q, orgID, kb.KindPage, pageID)
		if err != nil || tag != kb.TagAI {
			return err
		}
		var by, at string
		if err := q.QueryRowContext(ctx, aiNoteSQL, aiNoteArgs(orgID, on, pageID)...).Scan(&by, &at); err != nil {
			return err
		}
		note = &kb.AINote{TaggedBy: by}
		if at == "" {
			return nil
		}
		t, err := parseTime(at)
		note.LastEditAt = &t
		return err
	})
	return note, err
}
