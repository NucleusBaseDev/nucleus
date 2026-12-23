package kb

import (
	"bytes"
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
	"golang.org/x/text/unicode/norm"
)

// Page attributes kept in a version (AD-11). A restore puts back the name
// only: it never moves the page.
const (
	AttrName     = "name"
	AttrFolderID = "folderId"
)

func init() {
	pipeline.RegisterVersioned(KindPage, versioned{})
}

// versioned is the page's versioned state for the history module.
type versioned struct{}

func (versioned) Snapshot(ctx context.Context, tx pipeline.Tx, id string) (pipeline.Snapshot, bool, error) {
	if !shared.IsUUIDv7(id) {
		return pipeline.Snapshot{}, false, nil
	}
	p := port(tx)
	pg, err := livePage(ctx, p, id)
	if pe := pipeline.AsError(err); err != nil && pe.Code == pipeline.CodeNotFound {
		return pipeline.Snapshot{}, false, nil
	} else if err != nil {
		return pipeline.Snapshot{}, false, err
	}
	content, crev, ok, err := p.PageContent(ctx, id)
	if err != nil || !ok {
		return pipeline.Snapshot{}, false, err
	}
	return pipeline.Snapshot{
		Tree:            content,
		Attributes:      map[string]any{AttrName: pg.Name, AttrFolderID: pg.FolderID},
		Revision:        pg.Revision,
		ContentRevision: crev,
		CreatedBy:       pg.CreatedBy,
	}, true, nil
}

func (versioned) RestoreCommands(orgID, id string, cur, target pipeline.Snapshot) []pipeline.SubCommand {
	var out []pipeline.SubCommand
	if len(target.Tree) > 0 && !bytes.Equal(cur.Tree, target.Tree) {
		out = append(out, pipeline.SubCommand{Name: CmdUpdatePageContent, Payload: map[string]any{
			"orgId": orgID, "pageId": id, "baseContentRevision": cur.ContentRevision, "content": target.Tree,
		}})
	}
	if name, ok := target.Attributes[AttrName].(string); ok && name != "" {
		// Old snapshots retain their original value; current writes must obey
		// the limit. A conflicting page rename is skipped by the restore pipeline.
		chars := []rune(norm.NFC.String(name))
		if len(chars) > MaxNameLen {
			name = string(chars[:MaxNameLen])
		}
		if name != cur.Attributes[AttrName] {
			out = append(out, pipeline.SubCommand{Field: AttrName, Name: CmdRenamePage, Payload: map[string]any{
				"orgId": orgID, "pageId": id, "name": name,
			}})
		}
	}
	return out
}
