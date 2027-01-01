package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func (e *backupEnv) folder(o fixtureOrg, parent, name string) string {
	e.t.Helper()
	id := uuid.NewV7().String()
	e.must(kb.CmdCreateFolder, map[string]any{"orgId": o.id, "folderId": id, "parentId": parent, "name": name})
	return id
}

func (e *backupEnv) page(o fixtureOrg, folder, name, markdown string) string {
	e.t.Helper()
	id := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": id, "folderId": folder, "name": name, "markdown": markdown})
	return id
}

// markdown is what kb_read_page returns of a page.
func (e *backupEnv) markdown(o fixtureOrg, page string) string {
	e.t.Helper()
	p, ok, err := kb.NewReader(NewKBStore(e.m)).PageMarkdown(context.Background(), e.root, o.id, page)
	if err != nil || !ok {
		e.t.Fatalf("read page %s: %v %v", page, ok, err)
	}
	return p.Markdown
}

// orgSQL changes an org's database in a way no command does.
func (e *backupEnv) orgSQL(o fixtureOrg, query string, args ...any) {
	e.t.Helper()
	e.fileSQL(pipeline.OrgFile(o.id), query, args...)
}

// instanceSQL does the same to the instance database.
func (e *backupEnv) instanceSQL(query string, args ...any) {
	e.t.Helper()
	e.fileSQL(pipeline.InstanceFile(), query, args...)
}

func (e *backupEnv) fileSQL(file pipeline.FileRef, query string, args ...any) {
	e.t.Helper()
	f, err := e.m.acquire(context.Background(), file, false)
	if err != nil {
		e.t.Fatal(err)
	}
	defer e.m.release(f)
	if _, err := f.writer.Exec(query, args...); err != nil {
		e.t.Fatal(err)
	}
}

// pageFiles are the files in the set's pages/, by their path there.
func pageFiles(t *testing.T, set string) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := filepath.Join(set, "pages")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		b, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBackupHoldsPagesAsMarkdown(t *testing.T) {
	e := newBackupEnv(t)
	o, old := e.createOrg("Acme"), e.createOrg("Old")
	e.page(old, old.home, "In a trashed organization", "x")
	e.must(org.CmdTrashOrg, map[string]any{"orgId": old.id})
	plans := e.folder(o, o.home, "Plans")
	want := map[string]string{}
	rich := "# Goals\n\n- [x] one\n- [ ] two\n\n:::choose-one\n- [x] Red\n- [ ] Blue\n:::\n\n| a | b |\n| --- | --- |\n| 1 | `2` |\n\n> [!TIP]\n> Mind *this*.\n"
	want["Acme/"] = e.markdown(o, e.page(o, e.folder(o, plans, "2027"), "Q1: goals?", rich))
	home := e.page(o, o.home, "Plans", "Home text, see [other](https://example.com).")
	template := e.page(o, plans, "Template", "Fill in")
	e.must(kb.CmdSetPageTemplate, map[string]any{"orgId": o.id, "pageId": template, "isTemplate": true})
	gone := e.page(o, plans, "Trashed page", "x")
	e.must(history.CmdTrashItem, map[string]any{"orgId": o.id, "itemKind": "page", "itemId": gone})
	goneFolder := e.folder(o, plans, "Trashed folder")
	e.page(o, goneFolder, "In it", "x")
	e.must(history.CmdTrashItem, map[string]any{"orgId": o.id, "itemKind": "folder", "itemId": goneFolder})
	ws := uuid.NewV7().String()
	e.must(org.CmdCreateWorkspace, map[string]any{"orgId": o.id, "workspaceId": ws, "name": "Quiet"})
	var quietHome string
	e.orgSQL(o, `UPDATE workspace SET kb_enabled = 1 WHERE workspace_id = ?`, ws)
	quietHome = e.homeOf(o, ws)
	quiet := e.page(o, quietHome, "Kept", "Still here")
	quietText := e.markdown(o, quiet)
	e.orgSQL(o, `UPDATE workspace SET kb_enabled = 0 WHERE workspace_id = ?`, ws)

	set := mustBackup(t, e.dir, t.TempDir())
	got := pageFiles(t, set)
	main := "Acme/" + e.workspaceName(o) + "/"
	want = map[string]string{
		main + "Plans.md":                 e.markdown(o, home),
		main + "Plans/2027/Q1_ goals_.md": want["Acme/"],
		main + "Plans/Template.md":        e.markdown(o, template),
		"Acme/Quiet/Kept.md":              quietText,
	}
	for p, text := range want {
		if got[p] != text {
			t.Errorf("%s = %q, want %q", p, got[p], text)
		}
	}
	if len(got) != len(want)+1 || !strings.Contains(got["README.md"], "Q1: goals?") {
		t.Errorf("files = %d, want %d and the index:\n%s", len(got), len(want), got["README.md"])
	}
	checkModes(t, set)
	// Taken again, the same pages have the same files.
	if again := pageFiles(t, mustBackup(t, e.dir, t.TempDir())); !mapsEqual(got, again) {
		t.Error("a second backup of the same pages differs")
	}
}

func mapsEqual(a, b map[string]string) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (e *backupEnv) homeOf(o fixtureOrg, ws string) string {
	e.t.Helper()
	return e.orgText(o, `SELECT folder_id FROM folder WHERE is_home = 1 AND workspace_id = ?`, ws)
}

func (e *backupEnv) workspaceName(o fixtureOrg) string {
	e.t.Helper()
	return e.orgText(o, `SELECT name FROM workspace WHERE workspace_id = ?`, o.ws)
}

func (e *backupEnv) orgText(o fixtureOrg, query string, args ...any) string {
	e.t.Helper()
	f, err := e.m.acquire(context.Background(), pipeline.OrgFile(o.id), false)
	if err != nil {
		e.t.Fatal(err)
	}
	defer e.m.release(f)
	s, err := scanText(f.writer.QueryRow(query, args...))
	if err != nil {
		e.t.Fatal(err)
	}
	return s
}

// A page's files open from the backup, and nothing else of its text changes.
func TestBackupPagesLinkTheStoredFiles(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := e.page(o, e.folder(o, o.home, "Specs"), "Spec", "")
	image, _ := e.upload(o.id, page, "chart.png", "image bytes")
	pdf, _ := e.upload(o.id, page, "plan.pdf", "pdf bytes")
	missing := uuid.NewV7().String()
	e.must(kb.CmdUpdatePageContent, map[string]any{"orgId": o.id, "pageId": page, "baseContentRevision": 1, "markdown": "![chart](nucleus://file/" + image.ID + ")\n\n" +
		"[the plan](nucleus://file/" + pdf.ID + ") and [gone](nucleus://file/" + missing + ")\n\n:::attachment{id=" + pdf.ID + "}\n:::\n"})
	set := mustBackup(t, e.dir, t.TempDir())
	rel := "Acme/" + e.workspaceName(o) + "/Specs/Spec.md"
	got := pageFiles(t, set)[rel]

	links := regexp.MustCompile(`\((\.\./[^)]*)\)`)
	var read []string
	for _, m := range links.FindAllStringSubmatch(got, -1) {
		b, err := os.ReadFile(filepath.Join(set, "pages", filepath.Dir(filepath.FromSlash(rel)), filepath.FromSlash(m[1])))
		if err != nil {
			t.Fatal(err)
		}
		read = append(read, string(b))
	}
	if !slices.Equal(read, []string{"image bytes", "pdf bytes", "pdf bytes"}) {
		t.Fatalf("links open %q in:\n%s", read, got)
	}
	// Undoing the links gives the page as the API returns it.
	back := strings.Replace(got, "(read-only): plan.pdf", "(read-only)", 1)
	ids := []string{image.ID, pdf.ID, pdf.ID}
	back = links.ReplaceAllStringFunc(back, func(string) string {
		id := ids[0]
		ids = ids[1:]
		return "(nucleus://file/" + id + ")"
	})
	if want := e.markdown(o, page); back != want || !strings.Contains(got, "[gone](nucleus://file/"+missing+")") {
		t.Fatalf("page = %s\nwant %s", back, want)
	}
}

func TestBackupCountsPagesItCannotRender(t *testing.T) {
	e := newBackupEnv(t)
	o, old := e.createOrg("Acme"), e.createOrg("Ancient")
	e.page(o, o.home, "Good", "fine")
	bad := e.page(o, o.home, "Bad", "x")
	e.orgSQL(o, `UPDATE page SET content = '{"schemaVersion":1,"content":[{"type":"hologram"}]}' WHERE page_id = ?`, bad)
	// A database from before v1 is taken as it is.
	e.page(old, old.home, "Old page", "x")
	e.orgSQL(old, `PRAGMA user_version = 13`)
	set, err := Backup(t.Context(), e.dir, t.TempDir(), "v-test", time.Now())
	if err != nil || set.PagesMissing != 2 {
		t.Fatalf("backup = %+v, %v", set, err)
	}
	if man, err := ReadManifest(set.Path); err != nil || man.PagesMissing != 2 {
		t.Fatalf("manifest says %d, %v", man.PagesMissing, err)
	}
	got := pageFiles(t, set.Path)
	if len(got) != 2 || !strings.Contains(got["README.md"], "- Bad (`"+bad+"`)") || !strings.Contains(got["README.md"], old.id) {
		t.Fatalf("files = %v", got)
	}
}

func TestBackupPageNamesStayInTheSet(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := e.page(o, o.home, "Spec", "text")
	folder := e.folder(o, o.home, "Folder")
	e.page(o, folder, "Inner", "text")
	for _, name := range []string{"..", "../../../../escaped", "/escaped", `..\..\escaped`, "C:escaped", "README.md", "orgs"} {
		t.Run(name, func(t *testing.T) {
			e.instanceSQL(`UPDATE org_registry SET name = ? WHERE org_id = ?`, name, o.id)
			e.orgSQL(o, `UPDATE workspace SET name = ?`, name)
			e.orgSQL(o, `UPDATE folder SET name = ? WHERE folder_id = ?`, name, folder)
			e.orgSQL(o, `UPDATE page SET name = ? WHERE page_id = ?`, name, page)
			out := t.TempDir()
			set := mustBackup(t, e.dir, out)
			if got := pageFiles(t, set); len(got) != 3 {
				t.Fatalf("files = %q", got)
			}
			if got := entriesOf(t, out); len(got) != 1 {
				t.Fatalf("beside the set: %q", got)
			}
			if got := entriesOf(t, set); !slices.Equal(got, []string{"instance.db", ManifestName, "orgs", "pages"}) {
				t.Fatalf("the set holds %q", got)
			}
			if err := restoreFresh(t, set); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, rel := range []string{"../x", "pages/../../x", "pages/../instance.db", "/x", "pages", "x.md"} {
		if err := writeSetFile(t.TempDir(), rel, nil); err == nil {
			t.Errorf("wrote %q", rel)
		}
	}
}

func TestVerifyChecksPages(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	e.page(o, o.home, "Spec", "text")
	page := filepath.Join("pages", "Acme", e.workspaceName(o), "Spec.md")
	for name, c := range map[string]struct {
		edit func(set string) error
		want string // in the error, "" when the set is good
	}{
		"whole":   {func(string) error { return nil }, ""},
		"missing": {func(set string) error { return os.Remove(filepath.Join(set, page)) }, "missing from the set"},
		"changed": {func(set string) error { return os.WriteFile(filepath.Join(set, page), []byte("txet\n"), 0o600) }, "does not match the manifest"},
		"extra":   {func(set string) error { return os.WriteFile(filepath.Join(set, "notes.txt"), nil, 0o600) }, "not in the manifest"},
		// An app that reads the pages keeps a file of its own beside them.
		"extra in pages": {func(set string) error { return os.WriteFile(filepath.Join(set, page+".bak"), nil, 0o600) }, ""},
		"looked at in Finder": {func(set string) error {
			return os.WriteFile(filepath.Join(set, ".DS_Store"), nil, 0o600)
		}, ""},
		"copied to a drive without Mac attributes": {func(set string) error {
			return os.WriteFile(filepath.Join(set, "orgs", "._"+o.id+".db"), nil, 0o600)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			set := mustBackup(t, e.dir, t.TempDir())
			if err := c.edit(set); err != nil {
				t.Fatal(err)
			}
			dst := t.TempDir()
			err := Restore(t.Context(), set, dst)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("restore: %v, want %q", err, c.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := entriesOf(t, dst); !slices.Equal(got, []string{"instance.db", "orgs"}) {
				t.Fatalf("restored %q", got)
			}
		})
	}
}

// A disk can list an accented name in another Unicode form than it was
// written in.
func TestVerifyFindsPagesInAnotherUnicodeForm(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	e.page(o, o.home, "Caf\u00e9", "text")
	set := mustBackup(t, e.dir, t.TempDir())
	dir := filepath.Join(set, "pages", "Acme", e.workspaceName(o))
	// By way of another name: some file systems take the two forms as one.
	for _, step := range [][2]string{{"Caf\u00e9.md", "x"}, {"x", "Cafe\u0301.md"}} {
		if err := os.Rename(filepath.Join(dir, step[0]), filepath.Join(dir, step[1])); err != nil {
			t.Fatal(err)
		}
	}
	found, err := findFiles(set, map[string]ManifestFile{"instance.db": {}, "orgs/" + o.id + ".db": {}})
	rel := "pages/Acme/" + e.workspaceName(o) + "/Caf"
	if err != nil || found[rel+"\u00e9.md"] != rel+"e\u0301.md" {
		t.Fatalf("found %q, %v", found, err)
	}
	if err := restoreFresh(t, set); err != nil {
		t.Fatal(err)
	}
}

func TestBackupNamesARenamedOrganization(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	e.page(o, o.home, "Spec", "text")
	e.must(org.CmdRenameOrg, map[string]any{"orgId": o.id, "name": "Apex"})
	got := pageFiles(t, mustBackup(t, e.dir, t.TempDir()))
	if _, ok := got["Apex/"+e.workspaceName(o)+"/Spec.md"]; !ok || len(got) != 2 {
		t.Fatalf("files = %q", got)
	}
}

// What a backup's error says goes to the server's log.
func TestBackupErrorsDoNotNamePages(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	e.page(o, e.folder(o, o.home, "Secret folder"), "Spec", "text")
	full := errors.New("no space left")
	sync := syncBackupDir
	t.Cleanup(func() { syncBackupDir = sync })
	syncBackupDir = func(dir string) error {
		if filepath.Base(dir) == "Secret folder" {
			return &fs.PathError{Op: "sync", Path: dir, Err: full}
		}
		return sync(dir)
	}
	_, err := Backup(t.Context(), e.dir, t.TempDir(), "v-test", time.Now())
	if !errors.Is(err, full) || strings.Contains(err.Error(), "Secret") || strings.Contains(err.Error(), "Acme") {
		t.Fatalf("backup: %v", err)
	}
}

// A set from before pages/ restores as it always did.
func TestRestoreOfASetWithoutPages(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	e.page(o, o.home, "Spec", "text")
	for _, version := range []int{0, 1} {
		set := mustBackup(t, e.dir, t.TempDir())
		if err := os.RemoveAll(filepath.Join(set, "pages")); err != nil {
			t.Fatal(err)
		}
		man, err := ReadManifest(set)
		if err != nil {
			t.Fatal(err)
		}
		man.ManifestVersion = version
		man.Files = slices.DeleteFunc(man.Files, func(f ManifestFile) bool { return strings.HasPrefix(f.Path, "pages/") })
		b, _ := json.Marshal(man)
		if err := os.WriteFile(filepath.Join(set, ManifestName), b, 0o600); err != nil {
			t.Fatal(err)
		}
		dst := t.TempDir()
		if err := Restore(t.Context(), set, dst); err != nil {
			t.Fatalf("version %d: %v", version, err)
		}
		checkSameData(t, e.dir, dst)
	}
}

// BenchmarkBackupPages times a backup of 10,000 pages with and without their
// Markdown copy, and measures both sets. Run it with
// go test -run '^$' -bench BackupPages -benchtime 3x ./internal/store/sqlite.
func BenchmarkBackupPages(b *testing.B) {
	o := seedSearchOrg(b, 10_000, 50_000, 3)
	content := benchmarkPage()
	f, err := o.e.m.acquire(b.Context(), pipeline.OrgFile(o.orgID), false)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := f.writer.Exec(`UPDATE page SET content = ?`, content); err != nil {
		b.Fatal(err)
	}
	o.e.m.release(f)
	dir := o.e.m.Dir()
	for _, with := range []bool{false, true} {
		b.Run(fmt.Sprintf("pages=%v", with), func(b *testing.B) {
			var size int64
			for b.Loop() {
				set := filepath.Join(b.TempDir(), uuid.NewV7().String())
				if err := os.Mkdir(set, 0o700); err != nil {
					b.Fatal(err)
				}
				registry, versions, err := takeSnapshots(b.Context(), dir, set)
				if err != nil {
					b.Fatal(err)
				}
				if with {
					if n, err := writePages(b.Context(), set, registry, versions); err != nil || n != 0 {
						b.Fatal(n, err)
					}
				}
				if err := finishSet(set, Manifest{ManifestVersion: manifestVersion, Version: "v", CreatedAt: time.Now().Format(time.RFC3339)}, versions, nil); err != nil {
					b.Fatal(err)
				}
				size = treeSize(b, set)
			}
			b.ReportMetric(float64(size)/1e6, "MB")
		})
	}
}

// benchmarkPage is a page of about 3 KB of Markdown.
func benchmarkPage() string {
	type m = map[string]any
	words := vocabulary()
	var blocks []m
	for i := range 20 {
		text := []m{{"type": "text", "text": strings.Join(words[i*20:i*20+20], " ")}}
		blocks = append(blocks, m{"type": "paragraph", "attrs": m{"id": newID()}, "content": text})
	}
	b, _ := json.Marshal(m{"schemaVersion": 1, "content": blocks})
	return string(b)
}

func treeSize(tb testing.TB, dir string) int64 {
	tb.Helper()
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			n += info.Size()
		}
		return err
	})
	if err != nil {
		tb.Fatal(err)
	}
	return n
}
