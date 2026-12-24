package kb

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Page templates (FR-36): a page flagged is_template is offered when a page
// is created in its workspace. A new page made from one copies its tree with
// fresh block ids; it is an ordinary page, and the template never changes.

func init() {
	pipeline.Register(CmdSetPageTemplate, access.RoleEditor, setPageTemplate)
}

// TemplatePort stores which pages are templates.
type TemplatePort interface {
	// SetPageTemplate marks the page as a template or not.
	SetPageTemplate(ctx context.Context, id string, on bool) error
}

// ---- kb.SetPageTemplate -----------------------------------------------------

// SetPageTemplate marks a page as a template, or no longer one. A field
// command: last write wins (AD-12). Users and agents may run it.
type SetPageTemplate struct {
	orgCmd
	PageID     string `json:"pageId"`
	IsTemplate bool   `json:"isTemplate"`
}

func (c *SetPageTemplate) Action() string        { return CmdSetPageTemplate }
func (c *SetPageTemplate) Target() access.Target { return c.target(KindPage, c.PageID) }

func setPageTemplate(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetPageTemplate) (any, error) {
	if err := shared.CheckID("pageId", c.PageID); err != nil {
		return nil, err
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	if pg.IsTemplate == c.IsTemplate {
		return itemResult{KindPage, pg.ID}, nil
	}
	if err := p.SetPageTemplate(ctx, pg.ID, c.IsTemplate); err != nil {
		return nil, err
	}
	c.changed(KindPage, pg.ID)
	return itemResult{KindPage, pg.ID}, nil
}

// ---- kb.CreatePage from a template ------------------------------------------

// createFromTemplate is kb.CreatePage with TemplateID: the template must be
// readable by the actor (else `not_found`, naming nothing), live, flagged
// and in the target folder's workspace. The page takes the template's name
// unless Name is given.
func createFromTemplate(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreatePage) (any, error) {
	name, fold, err := c.templateFields()
	if err != nil {
		return nil, err
	}
	p := port(tx)
	// A repeat returns the page (AD-13), whatever became of the template since.
	if pg, exists, err := p.PageMeta(ctx, c.PageID); err != nil {
		return nil, err
	} else if exists && pg.FolderID == c.FolderID && (name == "" || pg.Name == name) {
		return itemResult{KindPage, c.PageID}, nil
	}
	tpl, err := c.template(ctx, p, a)
	if err != nil {
		return nil, err
	}
	folder, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if folder.WorkspaceID != tpl.WorkspaceID {
		return nil, shared.Invalid("template_workspace", "templates are used only in their own workspace")
	}
	if name == "" {
		name, fold = tpl.Name, FoldName(tpl.Name)
	}
	if err := idFree(ctx, p, c.PageID); err != nil {
		return nil, err
	}
	if err := pageNameFree(ctx, p, folder.ID, fold, c.PageID); err != nil {
		return nil, err
	}
	content, err := copyContent(ctx, p, tpl.ID, c.PageID)
	if err != nil {
		return nil, err
	}
	return c.insert(ctx, p, a, folder, name, fold, content, nil)
}

// templateFields checks what needs no storage, and returns the name given,
// "" for the template's.
func (c *CreatePage) templateFields() (name, fold string, err error) {
	if err := shared.CheckID("templateId", c.TemplateID); err != nil {
		return "", "", err
	}
	if !shared.Absent(c.Content) || c.Markdown != nil {
		return "", "", shared.Invalid("template_content", "give templateId, or content or markdown, not both")
	}
	if strings.TrimSpace(c.Name) == "" {
		return "", "", nil
	}
	return cleanName(c.Name)
}

// template is the page the command copies.
func (c *CreatePage) template(ctx context.Context, p PageLookup, a access.Actor) (PageMeta, error) {
	if !access.CanRead(a, c.target(KindPage, c.TemplateID)) {
		return PageMeta{}, shared.NotFound(KindPage)
	}
	tpl, err := livePage(ctx, p, c.TemplateID)
	if err != nil {
		return PageMeta{}, err
	}
	if !tpl.IsTemplate {
		return PageMeta{}, shared.Invalid("not_template", "the page is not a template")
	}
	return tpl, nil
}

// copyContent is the tree of the page from, as the content of the new page to.
func copyContent(ctx context.Context, p ContentPort, from, to string) (json.RawMessage, error) {
	stored, _, ok, err := p.PageContent(ctx, from)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(KindPage)
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	return shared.EncodeContent(doc.CopyTree(d, from, to), shared.MaxContentBytes)
}

// sourced is implemented by a command that reads another folder or page
// than its target: the Non-AI guard refuses agents that item too.
type sourced interface {
	source() pipeline.ItemRef
}

func (c *CreatePage) source() pipeline.ItemRef {
	if c.TemplateID == "" {
		return pipeline.ItemRef{}
	}
	return pipeline.ItemRef{Kind: KindPage, ID: c.TemplateID}
}

// ---- Reader.Templates -------------------------------------------------------

// Template is one template page of a workspace, with its folder's path below
// Home ("" for a page in Home).
type Template struct {
	PageID     string `json:"pageId"`
	Name       string `json:"name"`
	FolderID   string `json:"folderId"`
	FolderPath string `json:"folderPath"`
}

// Templates lists the workspace's template pages the actor can read, by
// folder path then name, ignoring case. For agents it leaves out templates
// tagged Non-AI or under a Non-AI folder (AD-14). False when the KB is not
// readable.
func (r *Reader) Templates(ctx context.Context, a access.Actor, orgID, workspaceID string) ([]Template, bool, error) {
	t, ok, err := r.Tree(ctx, a, orgID, workspaceID)
	if err != nil || !ok {
		return nil, ok, err
	}
	byID := map[string]Folder{}
	for _, f := range t.Folders {
		byID[f.ID] = f
	}
	// place is a folder's path below Home and whether it, or a folder above
	// it, is tagged Non-AI.
	type place struct {
		path  []string
		nonAI bool
	}
	memo := map[string]place{}
	var walk func(id string, depth int) place
	walk = func(id string, depth int) place {
		if p, ok := memo[id]; ok {
			return p
		}
		f, ok := byID[id]
		if !ok || depth > len(byID) {
			return place{}
		}
		p := place{nonAI: f.Tag == TagNonAI}
		if f.ParentID != nil {
			up := walk(*f.ParentID, depth+1)
			p.nonAI = p.nonAI || up.nonAI
			if !f.IsHome {
				p.path = append(append([]string{}, up.path...), f.Name)
			}
		}
		memo[id] = p
		return p
	}
	agent := a.Kind == access.KindAgent
	out := []Template{}
	for _, pg := range t.Pages {
		if !pg.IsTemplate || !access.CanRead(a, access.Target{Kind: KindPage, ID: pg.ID, OrgID: orgID}) {
			continue
		}
		pl := walk(pg.FolderID, 0)
		if agent && (pl.nonAI || pg.Tag == TagNonAI) {
			continue
		}
		out = append(out, Template{PageID: pg.ID, Name: pg.Name, FolderID: pg.FolderID, FolderPath: strings.Join(pl.path, "/")})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := FoldName(out[i].FolderPath), FoldName(out[j].FolderPath); a != b {
			return a < b
		}
		return FoldName(out[i].Name) < FoldName(out[j].Name)
	})
	return out, true, nil
}
