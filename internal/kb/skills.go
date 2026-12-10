package kb

import (
	"context"
	"sort"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// SkillsFolderName is the name of a workspace's Skills folder (FR-37): the
// folder of that name, ignoring case, directly in Home.
const SkillsFolderName = "Skills"

// Skill is one page offered to agents as a skill (FR-65). Path is its
// folder path below Skills ("" for a page directly in it).
type Skill struct {
	Name            string `json:"name"`
	Path            string `json:"path,omitempty"`
	PageID          string `json:"pageId"`
	Revision        int64  `json:"revision"`
	ContentRevision int64  `json:"contentRevision"`
}

// SkillText is one skill with its canonical Markdown.
type SkillText struct {
	Skill
	Markdown string `json:"markdown"`
}

// Skills lists the pages under the workspace's Skills folder, at any depth,
// that the actor can read and that are not under the Non-AI tag, by path
// and name. A workspace without a Skills folder has none; false when its
// KB is not readable.
func (r *Reader) Skills(ctx context.Context, a access.Actor, orgID, workspaceID string) ([]Skill, bool, error) {
	t, ok, err := r.Tree(ctx, a, orgID, workspaceID)
	if err != nil || !ok {
		return nil, ok, err
	}
	out := []Skill{}
	byID := map[string]Folder{}
	var skills string
	for _, f := range t.Folders {
		byID[f.ID] = f
		if f.ParentID != nil && *f.ParentID == t.HomeFolderID && FoldName(f.Name) == FoldName(SkillsFolderName) {
			skills = f.ID
		}
	}
	if skills == "" {
		return out, true, nil
	}
	// path walks a folder up to Skills: its names below Skills and its
	// effective tag (Home's chain above Skills included); false when the
	// folder is not inside Skills.
	type place struct {
		path []string
		// nonAI: this folder or any folder above it is tagged Non-AI (a
		// nearer AI tag does not lift it, as for NonAIGuard).
		nonAI bool
		in    bool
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
		var p place
		if id == skills {
			p = place{in: true, nonAI: f.Tag == TagNonAI}
			for up := f.ParentID; up != nil; {
				u := byID[*up]
				p.nonAI = p.nonAI || u.Tag == TagNonAI
				up = u.ParentID
			}
		} else if f.ParentID != nil {
			parent := walk(*f.ParentID, depth+1)
			if parent.in {
				p = place{in: true, nonAI: parent.nonAI || f.Tag == TagNonAI, path: append(append([]string{}, parent.path...), f.Name)}
			}
		}
		memo[id] = p
		return p
	}
	for _, pg := range t.Pages {
		pl := walk(pg.FolderID, 0)
		if !pl.in || pl.nonAI || pg.Tag == TagNonAI ||
			!access.CanRead(a, access.Target{Kind: KindPage, ID: pg.ID, OrgID: orgID}) {
			continue
		}
		out = append(out, Skill{Name: pg.Name, Path: strings.Join(pl.path, "/"), PageID: pg.ID,
			Revision: pg.Revision, ContentRevision: pg.ContentRevision})
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := FoldName(out[i].Path), FoldName(out[j].Path); a != b {
			return a < b
		}
		return FoldName(out[i].Name) < FoldName(out[j].Name)
	})
	return out, true, nil
}

// full is the skill's name with its path below Skills ("Folder/Page").
func (s Skill) full() string {
	if s.Path == "" {
		return s.Name
	}
	return s.Path + "/" + s.Name
}

// Skill reads one skill by its page id, or by its name: the page's name, or
// its path below Skills ("Folder/Page"), ignoring case. A name that matches
// more than one skill is `validation` listing them; no match is false.
func (r *Reader) Skill(ctx context.Context, a access.Actor, orgID, workspaceID, name, pageID string) (SkillText, bool, error) {
	list, ok, err := r.Skills(ctx, a, orgID, workspaceID)
	if err != nil || !ok {
		return SkillText{}, ok, err
	}
	var found []Skill
	want := FoldName(strings.TrimSpace(name))
	for _, s := range list {
		full := s.full()
		switch {
		case pageID != "" && s.PageID == pageID:
			found = append(found, s)
		case pageID == "" && (FoldName(s.Name) == want || FoldName(full) == want):
			found = append(found, s)
		}
	}
	if len(found) == 0 {
		return SkillText{}, false, nil
	}
	if len(found) > 1 {
		names := make([]string, len(found))
		for i, s := range found {
			names[i] = s.full()
		}
		return SkillText{}, false, pipeline.Errorf(pipeline.CodeValidation, "more than one skill is named %q: give its path or page id", name).
			WithDetails(map[string]any{"reason": "ambiguous", "candidates": names})
	}
	p, ok, err := r.PageMarkdown(ctx, a, orgID, found[0].PageID)
	if err != nil || !ok {
		return SkillText{}, ok, err
	}
	return SkillText{Skill: found[0], Markdown: p.Markdown}, true, nil
}
