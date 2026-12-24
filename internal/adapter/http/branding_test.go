package http

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

const themeAssets = "/api/v1/theme-assets"

var webpFile = []byte("RIFF\x16\x00\x00\x00WEBPVP8 \x0a\x00\x00\x00\x10\x00\x00\x9d\x01\x2a\x01\x00\x01\x00")

// branding is an organization with a workspace and a project, root, and a user
// who may only read the workspace, by grant.
type branding struct {
	t                      *testing.T
	s                      *server
	root, user             *client
	orgID, wsID, projectID string
	wsPath, projectPath    string // where each one's images are uploaded
	grant                  map[string]string
}

func (b *branding) check(rec *httptest.ResponseRecorder, status int) {
	b.t.Helper()
	if rec.Code != status {
		b.t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
}

func newBranding(t *testing.T) *branding {
	t.Helper()
	s := newServer(t, rootPassword)
	store := sqlite.NewSettingsStore(s.m)
	cascade := settings.NewCascadeReader(store)
	s.h = New(Config{Static: testStatic, Dispatcher: s.d, Org: org.NewReader(sqlite.NewOrgStore(s.m)),
		Cascade: cascade, ThemeAssets: settings.NewThemeAssets(store, cascade)})
	b := &branding{t: t, s: s}
	root := s.client()
	b.check(root.signIn(rootPassword), 200)
	orgID, wsID, _ := root.createOrg("Acme")
	projectID := uuid.NewV7().String()
	b.check(root.cmd(issues.CmdCreateProject, map[string]string{
		"orgId": orgID, "workspaceId": wsID, "projectId": projectID, "name": "North", "keyPrefix": "NTH",
	}), 200)
	const password = "a long theme test password"
	userID := uuid.NewV7().String()
	b.check(root.cmd(org.CmdCreateUser, map[string]string{"userId": userID, "username": "reader", "password": password}), 200)
	user := s.client()
	b.check(user.cmdWith(org.CmdSignIn, map[string]string{"username": "reader", "password": password}, nil), 200)
	grant := map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}
	b.check(root.cmd(org.CmdGrantRole, grant), 200)
	b.root, b.user, b.orgID, b.wsID, b.projectID, b.grant = root, user, orgID, wsID, projectID, grant
	base := themeAssets + "?orgId=" + orgID
	b.wsPath, b.projectPath = base+"&workspaceId="+wsID, base+"&projectId="+projectID
	return b
}

// upload stores an image as root and returns its id.
func (b *branding) upload(path, mediaType string, data []byte) string {
	t := b.t
	t.Helper()
	rec := b.root.raw("POST", path, mediaType, data, map[string]string{csrfHeader: b.root.csrf})
	b.check(rec, 201)
	var result struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.ID == "" {
		t.Fatalf("upload result: %s, %v", rec.Body, err)
	}
	return result.ID
}

func TestRenamedContainers(t *testing.T) {
	b := newBranding(t)
	root, user, orgID, wsID := b.root, b.user, b.orgID, b.wsID
	b.check(root.cmd(org.CmdRenameOrg, map[string]string{"orgId": orgID, "name": "New Acme"}), 200)
	b.check(root.cmd(org.CmdRenameWorkspace, map[string]string{"orgId": orgID, "workspaceId": wsID, "name": "New Workspace"}), 200)
	orgRead := root.do("GET", "/api/v1/orgs/"+orgID, nil, nil)
	b.check(orgRead, 200)
	for _, name := range []string{"New Acme", "New Workspace"} {
		if !strings.Contains(orgRead.Body.String(), name) {
			t.Fatalf("renamed container missing: %s", orgRead.Body)
		}
	}
	b.check(user.cmd(org.CmdRenameWorkspace, map[string]string{"orgId": orgID, "workspaceId": wsID, "name": "Forbidden"}), 403)
	b.check(user.do("GET", "/api/v1/theme", nil, nil), 200)
}

func TestThemeImages(t *testing.T) {
	b := newBranding(t)
	root, user, wsPath, webp := b.root, b.user, b.wsPath, webpFile
	b.check(root.raw("POST", wsPath, "image/webp", webp, nil), 403)
	b.check(user.raw("POST", wsPath, "image/webp", webp, map[string]string{csrfHeader: user.csrf}), 403)
	b.check(root.raw("POST", wsPath, "image/webp", []byte("<svg/>"), map[string]string{csrfHeader: root.csrf}), 400)
	wsAsset := b.upload(wsPath, "image/webp", webp)
	b.check(b.s.client().do("GET", themeAssets+"/"+wsAsset, nil, nil), 401)
	served := user.do("GET", themeAssets+"/"+wsAsset, nil, nil)
	b.check(served, 200)
	if !bytes.Equal(served.Body.Bytes(), webp) || served.Header().Get("Content-Type") != "image/webp" ||
		served.Header().Get("Cache-Control") != "private, no-store" || served.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("wrong asset response: %v %v", served.Header(), served.Body.Bytes())
	}
	encodePNG := func(width int) []byte {
		t.Helper()
		var dst bytes.Buffer
		if err := png.Encode(&dst, image.NewRGBA(image.Rect(0, 0, width, 1))); err != nil {
			t.Fatal(err)
		}
		return dst.Bytes()
	}
	pngData := encodePNG(2)
	rootCSRF := map[string]string{csrfHeader: root.csrf}
	b.check(root.raw("POST", wsPath, "image/webp", pngData, rootCSRF), 400)
	b.check(root.raw("POST", wsPath, "image/png", pngData[:8], rootCSRF), 400)
	b.check(root.raw("POST", wsPath, "image/png", encodePNG(2561), rootCSRF), 400)
	b.check(user.raw("POST", wsPath, "image/png", pngData, map[string]string{csrfHeader: user.csrf}), 403)
	pngAsset := b.upload(wsPath, "image/png", pngData)
	servedPNG := user.do("GET", themeAssets+"/"+pngAsset, nil, nil)
	b.check(servedPNG, 200)
	if !bytes.Equal(servedPNG.Body.Bytes(), pngData) || servedPNG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("wrong PNG asset response: %v", servedPNG.Header())
	}
}

func TestBranding(t *testing.T) {
	b := newBranding(t)
	root, user, orgID, wsID, projectID := b.root, b.user, b.orgID, b.wsID, b.projectID
	wsAsset := b.upload(b.wsPath, "image/webp", webpFile)
	b.check(user.do("GET", themeAssets+"/"+wsAsset, nil, nil), 200)
	set := func(c *client, level, id, key string, value any) *httptest.ResponseRecorder {
		return c.cmd(settings.CmdSet, map[string]any{"orgId": orgID, "level": level, "scopeId": id, "key": key, "value": value})
	}
	b.check(set(root, "workspace", wsID, settings.KeyLogo, wsAsset), 200)
	b.check(set(user, "workspace", wsID, settings.KeyLogo, wsAsset), 403)
	b.check(set(root, "org", orgID, settings.KeyLogo, wsAsset), 400)
	projectAsset := b.upload(b.projectPath, "image/webp", webpFile)
	b.check(set(root, "project", projectID, settings.KeyLogo, projectAsset), 403)
	b.check(set(root, "workspace", wsID, settings.KeyProjectLogos, true), 200)
	b.check(set(root, "project", projectID, settings.KeyLogo, wsAsset), 400)
	b.check(set(root, "project", projectID, settings.KeyLogo, projectAsset), 200)
	b.check(set(root, "workspace", wsID, settings.KeyProjectLogos, false), 200)
	projectSettings := user.do("GET", "/api/v1/settings?orgId="+orgID+"&projectId="+projectID, nil, nil)
	b.check(projectSettings, 200)
	if strings.Contains(projectSettings.Body.String(), projectAsset) {
		t.Fatalf("disabled logo exposed: %s", projectSettings.Body)
	}

	themeWith := func(id string) any { return map[string]any{"light": map[string]string{"cover": id}} }
	b.check(set(root, "project", projectID, settings.KeyTheme, themeWith(wsAsset)), 200)
	b.check(set(root, "org", orgID, settings.KeyTheme, themeWith(wsAsset)), 400)
	b.check(set(root, "project", projectID, settings.KeyTheme, themeWith(uuid.NewV7().String())), 400)
	delete(b.grant, "role")
	b.check(root.cmd(org.CmdRevokeRole, b.grant), 200)
	b.check(user.do("GET", themeAssets+"/"+wsAsset, nil, nil), 404)
}
