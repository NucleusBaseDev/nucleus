package http

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// raw sends a request with a raw body and the client's cookies.
func (c *client) raw(method, path, contentType string, body []byte, hdr map[string]string) *httptest.ResponseRecorder {
	c.s.t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.RemoteAddr = c.ip + ":5555"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.s.h.ServeHTTP(rec, req)
	checkAPIType(c.s.t, req, rec)
	return rec
}

// filePage has root signed in, on a server that takes files, with a page. up
// is the path that uploads to the page a file of the name added to it.
type filePage struct {
	*client
	orgID, page, up string
}

func newFilePage(t *testing.T) filePage {
	t.Helper()
	s := newServer(t, rootPassword)
	fs := sqlite.NewFilesStore(s.m)
	s.h = New(Config{
		Static: testStatic, Dispatcher: s.d, Org: org.NewReader(sqlite.NewOrgStore(s.m)),
		KB:       kb.NewReader(sqlite.NewKBStore(s.m)),
		Settings: settings.NewReader(sqlite.NewSettingsStore(s.m)),
		Files:    files.NewReader(fs),
		Uploader: files.NewUploader(fs, fs, settings.NewCascadeReader(sqlite.NewSettingsStore(s.m))),
	})
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
	}
	orgID := uuid.NewV7().String()
	rec := c.cmd(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"})
	if rec.Code != 200 {
		t.Fatalf("create org: %d %s", rec.Code, rec.Body)
	}
	var created struct {
		Result org.CreateOrgResult `json:"result"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	page := uuid.NewV7().String()
	if rec := c.cmd(kb.CmdCreatePage, map[string]any{"orgId": orgID, "pageId": page, "folderId": created.Result.Workspaces[0].HomeFolderID, "name": "Spec"}); rec.Code != 200 {
		t.Fatalf("create page: %d %s", rec.Code, rec.Body)
	}

	return filePage{c, orgID, page, "/api/v1/o/" + orgID + "/files?page=" + page + "&name="}
}

var pngFile = append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 64)...)

// upload uploads a file to the page.
func (c filePage) upload(name, contentType string, body []byte) files.Info {
	t := c.s.t
	t.Helper()
	rec := c.raw("POST", c.up+name, contentType, body, map[string]string{csrfHeader: c.csrf})
	if rec.Code != 200 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		File files.Info `json:"file"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.File
}

func TestUploadRoute(t *testing.T) {
	c := newFilePage(t)
	orgID, up, png := c.orgID, c.up, pngFile

	if rec := c.do("GET", "/api/v1/upload-limit", nil, nil); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"limit":26214400}` {
		t.Fatalf("upload limit: %d %s", rec.Code, rec.Body)
	}

	if rec := c.raw("POST", up+"chart.png", "image/png", png, nil); rec.Code != 403 {
		t.Fatalf("upload without CSRF: %d %s", rec.Code, rec.Body)
	}
	if rec := c.raw("POST", "/api/v1/o/"+orgID+"/files?name=x.png", "image/png", png, map[string]string{csrfHeader: c.csrf}); rec.Code != 400 {
		t.Fatalf("upload naming no item: %d %s", rec.Code, rec.Body)
	}
	file := c.upload("chart.png", "image/png", png)
	if file.ContentType != "image/png" || file.Ref != "nucleus://file/"+file.ID || file.Name != "chart.png" {
		t.Fatalf("upload result = %+v", file)
	}

	if rec := c.raw("POST", up+"clip.mp4", "video/mp4", []byte("x"), map[string]string{csrfHeader: c.csrf}); rec.Code != 400 ||
		errOf(t, rec).Details["reason"] != "video" {
		t.Fatalf("video: %d %s", rec.Code, rec.Body)
	}
}

func TestFileRoutes(t *testing.T) {
	c := newFilePage(t)
	orgID, page := c.orgID, c.page
	file := c.upload("chart.png", "image/png", pngFile)

	meta := c.do("GET", "/api/v1/o/"+orgID+"/files/"+file.ID+"?page="+page, nil, nil)
	if meta.Code != 200 || !strings.Contains(meta.Body.String(), `"name":"chart.png"`) {
		t.Fatalf("meta: %d %s", meta.Code, meta.Body)
	}

	served := c.do("GET", "/files/"+orgID+"/"+file.ID+"?page="+page, nil, nil)
	h := served.Header()
	if served.Code != 200 || !bytes.Equal(served.Body.Bytes(), pngFile) || h.Get("Content-Type") != "image/png" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != fileCSP ||
		!strings.HasPrefix(h.Get("Content-Disposition"), "inline") || h.Get("Cache-Control") != "private, max-age=300" {
		t.Fatalf("serve png: %d %v", served.Code, h)
	}

	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	file = c.upload("logo%20%C3%A9t%C3%A9.svg", "image/svg+xml", svg)
	served = c.do("GET", "/files/"+orgID+"/"+file.ID+"?page="+page, nil, nil)
	h = served.Header()
	if served.Code != 200 || h.Get("Content-Type") != "application/octet-stream" ||
		h.Get("Content-Disposition") != `attachment; filename*=utf-8''logo%20%C3%A9t%C3%A9.svg` {
		t.Fatalf("serve svg: %d %v", served.Code, h)
	}

	// Through an item that doesn't reference it, or signed out: nothing.
	if rec := c.do("GET", "/files/"+orgID+"/"+file.ID+"?page="+uuid.NewV7().String(), nil, nil); rec.Code != 404 {
		t.Fatalf("other page: %d %s", rec.Code, rec.Body)
	}
	anon := c.s.client()
	if rec := anon.do("GET", "/files/"+orgID+"/"+file.ID+"?page="+page, nil, nil); rec.Code != 401 {
		t.Fatalf("anonymous: %d %s", rec.Code, rec.Body)
	}
}
