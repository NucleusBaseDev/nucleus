package files_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var (
	png  = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 32)...)
	jpeg = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), make([]byte, 32)...)
	gif  = []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00")
	webp = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	avif = []byte("\x00\x00\x00\x1cftypavif\x00\x00\x00\x00avifmif1")
	mp4  = []byte("\x00\x00\x00\x18ftypisom\x00\x00\x02\x00isomiso2")
	webm = []byte("\x1a\x45\xdf\xa3\x9f\x42\x86\x81\x01")
	svg  = []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
)

func TestRasterDetection(t *testing.T) {
	for name, c := range map[string]struct {
		head []byte
		want string
	}{
		"png": {png, "image/png"}, "jpeg": {jpeg, "image/jpeg"}, "gif": {gif, "image/gif"}, "webp": {webp, "image/webp"},
		"avif": {avif, "image/avif"}, "svg": {svg, ""}, "mp4": {mp4, ""}, "text": {[]byte("hello"), ""},
	} {
		if got := files.IsRaster(c.head); got != c.want {
			t.Errorf("%s: IsRaster = %q, want %q", name, got, c.want)
		}
	}
}

func TestVideoDetection(t *testing.T) {
	cases := []struct {
		name, declared string
		head           []byte
		want           bool
	}{
		{"clip.mp4", "", nil, true},
		{"CLIP.MOV", "", nil, true},
		{"clip", "video/mp4", nil, true},
		{"clip", "Video/WebM; codecs=vp9", nil, true},
		{"clip.bin", "application/octet-stream", mp4, true},
		{"clip.bin", "", webm, true},
		{"photo.avif", "image/avif", avif, false},
		{"photo.png", "image/png", png, false},
		{"notes.txt", "text/plain", []byte("hello"), false},
		{"song.m4a", "audio/mp4", []byte("\x00\x00\x00\x18ftypM4A \x00\x00\x02\x00"), false},
	}
	for _, c := range cases {
		if got := files.IsVideo(c.name, c.declared, c.head); got != c.want {
			t.Errorf("IsVideo(%q, %q) = %v, want %v", c.name, c.declared, got, c.want)
		}
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":                      "report.pdf",
		"../../etc/passwd":                "passwd",
		`C:\Users\me\plan.docx`:           "plan.docx",
		"  a\u202eb\x00c.txt  ":           "abc.txt",
		"":                                "file",
		"..":                              "file",
		strings.Repeat("x", 300):          strings.Repeat("x", files.MaxNameLen),
		strings.Repeat("y", 300) + ".png": strings.Repeat("y", files.MaxNameLen-4) + ".png",
	} {
		if got := files.CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// env is an organization with a page and an issue, served by a real store.
type env struct {
	t           *testing.T
	dir         string
	m           *sqlite.Manager
	d           *pipeline.Dispatcher
	u           *files.Uploader
	r           *files.Reader
	org         string
	page, issue string
	root        access.Actor
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	d := pipeline.New(m, pipeline.Hooks{Guards: []pipeline.Guard{kb.NonAIGuard{}}, Versions: history.Versions{}, Activity: history.Activity{}}, nil)
	fs := sqlite.NewFilesStore(m)
	e := &env{t: t, dir: dir, m: m, d: d, u: files.NewUploader(fs, fs, settings.NewCascadeReader(sqlite.NewSettingsStore(m))),
		r: files.NewReader(fs), root: access.RootActor(org.RootUserID)}
	e.org = uuid.NewV7().String()
	var o org.CreateOrgResult
	e.decode(e.run(e.root, org.CmdCreateOrg, map[string]any{"orgId": e.org, "name": "Acme"}), &o)
	e.page = uuid.NewV7().String()
	e.run(e.root, kb.CmdCreatePage, map[string]any{"orgId": e.org, "pageId": e.page, "folderId": o.Workspaces[0].HomeFolderID, "name": "Spec"})
	project := uuid.NewV7().String()
	e.run(e.root, issues.CmdCreateProject, map[string]any{"orgId": e.org, "projectId": project, "workspaceId": o.Workspaces[0].ID, "name": "Board", "keyPrefix": "BRD"})
	e.issue = uuid.NewV7().String()
	e.run(e.root, issues.CmdCreateIssue, map[string]any{"orgId": e.org, "issueId": e.issue, "projectId": project, "title": "T"})
	return e
}

func (e *env) run(a access.Actor, name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	b, _ := json.Marshal(payload)
	res, err := e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: a})
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return res
}

func (e *env) decode(raw json.RawMessage, v any) {
	if err := json.Unmarshal(raw, v); err != nil {
		e.t.Fatal(err)
	}
}

// user is an actor with role on the organization (none for RoleNone).
func (e *env) user(role access.Role) access.Actor {
	a := access.UserActor(uuid.NewV7().String())
	if role == access.RoleNone {
		return a
	}
	return a.WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: role}}, sqlite.NewOrgStore(e.m).Ancestry())
}

func (e *env) upload(a access.Actor, item files.Item, name, declared string, length int64, body []byte) (files.Info, error) {
	return e.u.Upload(context.Background(), e.d, a, e.org, item, name, declared, length, bytes.NewReader(body))
}

func code(err error) pipeline.Code {
	var pe *pipeline.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// blobs lists the org's files/ folder.
func (e *env) blobs() []string {
	entries, _ := os.ReadDir(filepath.Join(e.dir, "orgs", e.org, "files"))
	var out []string
	for _, x := range entries {
		out = append(out, x.Name())
	}
	return out
}

func TestUploadAndServe(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	page := files.Item{Kind: files.KindPage, ID: e.page}
	issue := files.Item{Kind: files.KindIssue, ID: e.issue}
	editor, reader, stranger := e.user(access.RoleEditor), e.user(access.RoleReadOnly), e.user(access.RoleNone)

	info, err := e.upload(editor, page, "chart.png", "image/png", int64(len(png)), png)
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "image/png" || info.Name != "chart.png" || info.Size != int64(len(png)) || info.Ref != "nucleus://file/"+info.ID {
		t.Fatalf("upload = %+v", info)
	}
	// Its own page serves it inline as a raster, to a reader of the page.
	f, blob, raster, err := e.r.Open(ctx, reader, e.org, info.ID, page)
	if err != nil || raster != "image/png" || f.Name != "chart.png" {
		t.Fatalf("Open = %+v, %q, %v", f, raster, err)
	}
	got, _ := io.ReadAll(blob)
	_ = blob.Close()
	if !bytes.Equal(got, png) {
		t.Fatal("served bytes differ")
	}
	// Not through an item that doesn't reference it, nor to a stranger.
	if _, err := e.r.Meta(ctx, e.root, e.org, info.ID, issue); code(err) != pipeline.CodeNotFound {
		t.Fatalf("through an unrelated issue: %v", err)
	}
	if _, err := e.r.Meta(ctx, stranger, e.org, info.ID, page); code(err) != pipeline.CodeNotFound {
		t.Fatalf("stranger: %v", err)
	}
	// Once the issue's description refers to it, the issue serves it too.
	e.run(e.root, issues.CmdUpdateDescription, map[string]any{"orgId": e.org, "issueId": e.issue, "baseContentRevision": 1,
		"markdown": "![chart](nucleus://file/" + info.ID + ")\n"})
	if _, err := e.r.Meta(ctx, reader, e.org, info.ID, issue); err != nil {
		t.Fatalf("through the referencing issue: %v", err)
	}

	// An SVG is kept, served as a download (raster "").
	svgInfo, err := e.upload(editor, issue, "logo.svg", "image/svg+xml", -1, svg)
	if err != nil {
		t.Fatal(err)
	}
	if _, b, raster, err := e.r.Open(ctx, editor, e.org, svgInfo.ID, issue); err != nil || raster != "" {
		t.Fatalf("svg Open: %q, %v", raster, err)
	} else {
		_ = b.Close()
	}

	// Refusals: read-only and strangers before any byte is written; videos.
	before := e.blobs()
	if _, err := e.upload(reader, page, "a.png", "", -1, png); code(err) != pipeline.CodeForbidden {
		t.Fatalf("read-only upload: %v", err)
	}
	if _, err := e.upload(stranger, page, "a.png", "", -1, png); code(err) != pipeline.CodeNotFound {
		t.Fatalf("stranger upload: %v", err)
	}
	for _, c := range []struct{ name, declared string }{{"clip.mp4", ""}, {"clip", "video/quicktime"}, {"clip.bin", ""}} {
		_, err := e.upload(editor, page, c.name, c.declared, -1, mp4)
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeValidation || pe.Details["reason"] != "video" {
			t.Fatalf("video %+v: %v", c, err)
		}
	}
	if after := e.blobs(); len(after) != len(before) {
		t.Fatalf("refused uploads wrote to files/: %v -> %v", before, after)
	}

	// The upload limit: from Content-Length first, then while streaming.
	e.run(e.root, settings.CmdSet, map[string]any{"level": "instance", "key": settings.KeyUploadLimit, "value": 1})
	if limit, err := e.u.Limit(ctx); err != nil || limit != 1<<20 {
		t.Fatalf("limit = %d, %v", limit, err)
	}
	big := append(append([]byte{}, png...), make([]byte, 1<<20)...)
	for _, length := range []int64{int64(len(big)), -1} {
		_, err := e.upload(editor, page, "big.png", "", length, big)
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeTooLarge || pe.Details["limit"] != int64(1<<20) {
			t.Fatalf("too large (length %d): %v", length, err)
		}
	}
	if after := e.blobs(); len(after) != len(before) {
		t.Fatalf("a refused large upload left %v", after)
	}

	// A trashed item takes no uploads and serves nothing.
	e.run(e.root, history.CmdTrashItem, map[string]any{"orgId": e.org, "itemKind": "page", "itemId": e.page})
	if _, err := e.upload(editor, page, "a.png", "", -1, png); code(err) != pipeline.CodeNotFound {
		t.Fatalf("upload into a trashed page: %v", err)
	}
	if _, err := e.r.Meta(ctx, e.root, e.org, info.ID, page); code(err) != pipeline.CodeNotFound {
		t.Fatalf("serve through a trashed page: %v", err)
	}
}

// revoking is an upload's body that runs revoke once its bytes have been
// read: the role goes while the file is being received.
type revoking struct {
	io.Reader
	revoke func()
}

func (r *revoking) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if errors.Is(err, io.EOF) && r.revoke != nil {
		r.revoke()
		r.revoke = nil
	}
	return n, err
}

// A role revoked while the file is being received refuses the upload, and an
// unchanged role still uploads (BEN-83).
func TestUploadRechecksRoles(t *testing.T) {
	for _, kind := range []access.ActorKind{access.KindUser, access.KindAgent} {
		for _, c := range []struct {
			name, left string // the role left after the upload began
			want       pipeline.Code
		}{
			{"unchanged", "editor", ""},
			{"lowered", "read_only", pipeline.CodeForbidden},
			{"revoked", "", pipeline.CodeNotFound},
		} {
			t.Run(fmt.Sprintf("%v %s", kind, c.name), func(t *testing.T) {
				e := newEnv(t)
				ctx := context.Background()
				actors := org.NewReader(sqlite.NewOrgStore(e.m))
				e.d = pipeline.New(e.m, pipeline.Hooks{Actors: actors, Guards: []pipeline.Guard{kb.NonAIGuard{}}}, nil)
				user := uuid.NewV7().String()
				pw, err := org.PrepareNewPassword(ctx, "an upload long password")
				if err != nil {
					t.Fatal(err)
				}
				payload, _ := json.Marshal(map[string]any{"userId": user, "username": "uploader"})
				if _, err := e.d.Dispatch(pw, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: org.CmdCreateUser, Payload: payload, Actor: e.root}); err != nil {
					t.Fatal(err)
				}
				role := map[string]any{"orgId": e.org, "userId": user, "resourceKind": "org", "resourceId": e.org}
				grant := func(name string) {
					p := maps.Clone(role)
					p["role"] = name
					e.run(e.root, org.CmdGrantRole, p)
				}
				grant("editor")
				actor, err := actors.ActorFor(ctx, user, kind, "Test client")
				if err != nil {
					t.Fatal(err)
				}
				body := &revoking{Reader: bytes.NewReader(png), revoke: func() {
					switch c.left {
					case "":
						e.run(e.root, org.CmdRevokeRole, role)
					case "read_only":
						grant(c.left)
					}
				}}
				_, err = e.u.Upload(ctx, e.d, actor, e.org, files.Item{Kind: files.KindPage, ID: e.page}, "a.png", "image/png", -1, body)
				if code(err) != c.want || (err != nil) != (c.want != "") {
					t.Fatalf("upload = %v, want %q", err, c.want)
				}
				rows := 0
				if err := e.m.Read(ctx, pipeline.OrgFile(e.org), func(q sqlite.Querier) error {
					return q.QueryRowContext(ctx, `SELECT count(*) FROM file`).Scan(&rows)
				}); err != nil {
					t.Fatal(err)
				}
				if want := map[bool]int{true: 1, false: 0}[c.want == ""]; rows != want {
					t.Fatalf("file rows = %d, want %d", rows, want)
				}
			})
		}
	}
}
