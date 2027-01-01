// Package backup writes the readable part of a backup set (FR-83, AD-21): a
// Markdown copy of each page, under pages/, for reading without Nucleus. The
// store gives it the set's own databases and writes the files. Restore uses
// the databases only.
package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
)

// Folder is a live folder. ParentID is "" for a workspace's Home.
type Folder struct{ ID, ParentID, Name string }

// Page is a live page.
type Page struct{ ID, FolderID, Name string }

// Named is an organization or a workspace.
type Named struct{ ID, Name string }

// File is an uploaded file: the path of its blob in the set, and its name.
type File struct{ Path, Name string }

// Source reads one organization's database in a set.
type Source interface {
	// Workspaces lists the workspaces that aren't in the trash, also those
	// whose knowledge base is switched off.
	Workspaces(ctx context.Context) ([]Named, error)
	// Tree lists a workspace's folders and pages that aren't in the trash.
	Tree(ctx context.Context, workspaceID string) ([]Folder, []Page, error)
	// Content is a page's stored tree.
	Content(ctx context.Context, pageID string) (json.RawMessage, error)
	// File finds an uploaded file; false when the set doesn't hold it.
	File(ctx context.Context, fileID string) (File, bool, error)
}

// Writer writes one file of the set. rel is its path in the set, separated by
// slashes; the folders it needs may not exist yet.
type Writer func(rel string, content []byte) error

// Pages writes the pages/ folder of one set.
type Pages struct {
	write   Writer
	orgDirs map[string]string
	written int
	missing int
	// Lines of the index.
	renamed, failed []string
}

// NewPages starts the pages/ folder of a set that holds orgs.
func NewPages(orgs []Named, write Writer) *Pages {
	dirs := childDirs(pagesDir, orgs, indexName, otherDir)
	return &Pages{write: write, orgDirs: dirs}
}

// childDirs gives organizations or workspaces their folders in parent.
func childDirs(parent string, items []Named, taken ...string) map[string]string {
	entries := make([]entry, len(items))
	for i, it := range items {
		entries[i] = entry{id: it.ID, name: it.Name, limit: maxTopName}
	}
	dirs := fileNames(entries, taken...)
	for id, name := range dirs {
		dirs[id] = parent + "/" + name
	}
	return dirs
}

// Missing is the number of pages that have no copy.
func (p *Pages) Missing() int { return p.missing }

// WriteOrg writes the pages of one of the organizations. A page that can't be
// rendered is counted and named in the index; an error is one of reading the
// set or writing to it.
func (p *Pages) WriteOrg(ctx context.Context, org Named, src Source) error {
	dir := p.orgDirs[org.ID]
	p.noteName(dir, org.Name, "")
	workspaces, err := src.Workspaces(ctx)
	if err != nil {
		return fmt.Errorf("workspaces: %w", err)
	}
	dirs := childDirs(dir, workspaces)
	for _, ws := range workspaces {
		p.noteName(dirs[ws.ID], ws.Name, "")
		w, err := p.newTreeWriter(ctx, src, ws.ID, dirs[ws.ID])
		if err != nil {
			return err
		}
		if err := w.folder(ctx, "", w.root); err != nil {
			return err
		}
		// Folders that hold each other can't be reached. No command makes
		// them, but their pages must not go missing unsaid.
		if lost := w.total - w.seen; lost > 0 {
			p.missing += lost
			p.failed = append(p.failed, fmt.Sprintf("Pages in folders of `%s` that could not be read: %d", w.root, lost))
		}
	}
	return nil
}

// SkipOrg counts the pages of an organization whose database is too old to
// read them from.
func (p *Pages) SkipOrg(org Named, pages int) {
	if pages == 0 {
		return
	}
	p.missing += pages
	p.failed = append(p.failed, fmt.Sprintf("Pages of the organization %s, whose database is from an older version: %d", org.ID, pages))
}

// treeWriter writes the pages of one workspace.
type treeWriter struct {
	*Pages
	src         Source
	root        string // the workspace's folder
	folders     map[string][]Folder
	pages       map[string][]Page
	deep        map[string]bool // the names in deepDir
	total, seen int
}

// newTreeWriter reads the names of a workspace's folders and pages. What is
// in Home goes to the workspace's own folder, and so does a folder or page
// whose folder is gone.
func (p *Pages) newTreeWriter(ctx context.Context, src Source, workspaceID, root string) (*treeWriter, error) {
	folders, pages, err := src.Tree(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("folders and pages: %w", err)
	}
	w := &treeWriter{Pages: p, src: src, root: root, total: len(pages), deep: map[string]bool{},
		folders: map[string][]Folder{}, pages: map[string][]Page{}}
	below := map[string]bool{} // folders other than Home
	for _, f := range folders {
		below[f.ID] = f.ParentID != ""
	}
	in := func(id string) string {
		if below[id] {
			return id
		}
		return ""
	}
	for _, f := range folders {
		if f.ParentID != "" {
			w.folders[in(f.ParentID)] = append(w.folders[in(f.ParentID)], f)
		}
	}
	for _, pg := range pages {
		w.pages[in(pg.FolderID)] = append(w.pages[in(pg.FolderID)], pg)
	}
	return w, nil
}

// folder writes what is in a folder into dir, then what is below it.
func (w *treeWriter) folder(ctx context.Context, id, dir string) error {
	var entries []entry
	for _, f := range w.folders[id] {
		entries = append(entries, entry{id: f.ID, name: f.Name, limit: maxName})
	}
	for _, pg := range w.pages[id] {
		entries = append(entries, entry{id: pg.ID, name: pg.Name, ext: pageExt, limit: min(maxName, maxPath-len(dir)-1)})
	}
	names := fileNames(entries, deepDir)
	for _, pg := range w.pages[id] {
		w.seen++
		if err := w.page(ctx, pg, dir+"/"+names[pg.ID]); err != nil {
			return err
		}
	}
	for _, f := range w.folders[id] {
		sub := dir + "/" + names[f.ID]
		if len(sub) > maxFolderPath {
			sub = w.deepFolder(f)
			w.noteName(sub, f.Name, dir)
		} else {
			w.noteName(sub, f.Name, "")
		}
		if err := w.folder(ctx, f.ID, sub); err != nil {
			return err
		}
	}
	return nil
}

// deepFolder is the place of a folder whose own path would be too long.
func (w *treeWriter) deepFolder(f Folder) string {
	e := entry{id: f.ID, name: f.Name, limit: maxTopName}
	name := e.withID(12)
	if w.deep[name] {
		name = e.withID(32)
	}
	w.deep[name] = true
	return w.root + "/" + deepDir + "/" + name
}

// page writes one page at rel.
func (w *treeWriter) page(ctx context.Context, pg Page, rel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	content, err := w.src.Content(ctx, pg.ID)
	if err != nil {
		return fmt.Errorf("page %s: %w", pg.ID, err)
	}
	text, ok, err := render(ctx, w.src, content, rel)
	if err != nil {
		return fmt.Errorf("page %s: %w", pg.ID, err)
	}
	if !ok {
		w.missing++
		w.failed = append(w.failed, fmt.Sprintf("%s (`%s`), in `%s`", indexText(pg.Name), pg.ID, rel[:strings.LastIndexByte(rel, '/')]))
		return nil
	}
	if first := w.write(rel, text); first != nil {
		// The file system may refuse a name for a reason of its own. A plain
		// name tells that from a full disk, which refuses both.
		rel = pagesDir + "/" + otherDir + "/" + pg.ID + pageExt
		if text, _, err = render(ctx, w.src, content, rel); err != nil {
			return fmt.Errorf("page %s: %w", pg.ID, err)
		}
		if err := w.write(rel, text); err != nil {
			return fmt.Errorf("page %s: %w", pg.ID, first)
		}
	}
	w.written++
	w.noteName(strings.TrimSuffix(rel, pageExt), pg.Name, "")
	return nil
}

// render is a page's Markdown, as the API returns it but with its files
// linked to the blobs in the set, for a file at rel. ok is false when the
// stored tree can't be rendered.
func render(ctx context.Context, src Source, content json.RawMessage, rel string) (text []byte, ok bool, err error) {
	release, err := doc.AcquireValidation(ctx, len(content))
	if err != nil {
		return nil, false, err
	}
	defer release()
	defer func() {
		// ToMarkdown panics on a tree it has no rendering for.
		if recover() != nil {
			text, ok, err = nil, false, nil
		}
	}()
	d, perr := doc.ParseJSON(content)
	if perr != nil {
		return nil, false, nil //nolint:nilerr // reported as a page without a copy
	}
	up := strings.Repeat("../", strings.Count(rel, "/"))
	var ferr error
	doc.RelinkFiles(d, func(id string) (doc.FileTarget, bool) {
		if ferr != nil {
			return doc.FileTarget{}, false
		}
		var f File
		var found bool
		f, found, ferr = src.File(ctx, id)
		return doc.FileTarget{Path: up + f.Path, Name: f.Name}, found && ferr == nil
	})
	if ferr != nil {
		return nil, false, ferr
	}
	return []byte(doc.ToMarkdown(d)), true, nil
}

// noteName adds a line to the index when the last part of rel isn't the real
// name, or when the item isn't in its own folder, parent.
func (p *Pages) noteName(rel, name, parent string) {
	if parent == "" && rel[strings.LastIndexByte(rel, '/')+1:] == name {
		return
	}
	line := "`" + rel + "`: " + indexText(name)
	if parent != "" {
		line += ", from `" + parent + "`"
	}
	p.renamed = append(p.renamed, line)
}

// indexText is a name within a line of the index.
func indexText(name string) string {
	return doc.EscapeText(strings.Join(strings.Fields(name), " "))
}

const indexIntro = `# Pages

A Markdown copy of each page that wasn't in the trash, for reading without
Nucleus. The folders are your organizations, their workspaces and the folders
in them. Changing these files changes nothing in Nucleus: a restore uses the
databases in this backup.

Images and attachments link to the files stored in this backup. Those have no
name or ending, so an app may not open them by itself.
`

// Finish writes the index of the folder. A set without pages gets none.
func (p *Pages) Finish() error {
	if p.written == 0 && p.missing == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString(indexIntro)
	list := func(title, intro string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n## " + title + "\n\n" + intro + "\n\n")
		for _, l := range lines {
			b.WriteString("- " + l + "\n")
		}
	}
	list("Pages without a copy", "These could not be turned into Markdown. The databases in this backup have them.", p.failed)
	list("Changed names", "These have another name in Nucleus, because a file can't have it, it is too long, or two are the same.", p.renamed)
	return p.write(pagesDir+"/"+indexName, []byte(b.String()))
}
