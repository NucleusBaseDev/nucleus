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

func TestThemeImagesAndBranding(t *testing.T) {
	s := newServer(t, rootPassword)
	store := sqlite.NewSettingsStore(s.m)
	cascade := settings.NewCascadeReader(store)
	s.h = New(Config{Static: testStatic, Dispatcher: s.d, Org: org.NewReader(sqlite.NewOrgStore(s.m)),
		Cascade: cascade, ThemeAssets: settings.NewThemeAssets(store, cascade)})
	check := func(rec *httptest.ResponseRecorder, status int) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
		}
	}
	root := s.client()
	check(root.signIn(rootPassword), 200)
	orgID, wsID, _ := root.createOrg("Acme")
	projectID := uuid.NewV7().String()
	check(root.cmd(issues.CmdCreateProject, map[string]string{
		"orgId": orgID, "workspaceId": wsID, "projectId": projectID, "name": "North", "keyPrefix": "NTH",
	}), 200)
	check(root.cmd(org.CmdRenameOrg, map[string]string{"orgId": orgID, "name": "New Acme"}), 200)
	check(root.cmd(org.CmdRenameWorkspace, map[string]string{"orgId": orgID, "workspaceId": wsID, "name": "New Workspace"}), 200)
	orgRead := root.do("GET", "/api/v1/orgs/"+orgID, nil, nil)
	check(orgRead, 200)
	for _, name := range []string{"New Acme", "New Workspace"} {
		if !strings.Contains(orgRead.Body.String(), name) {
			t.Fatalf("renamed container missing: %s", orgRead.Body)
		}
	}

	const password = "a long theme test password"
	userID := uuid.NewV7().String()
	check(root.cmd(org.CmdCreateUser, map[string]string{"userId": userID, "username": "reader", "password": password}), 200)
	user := s.client()
	check(user.cmdWith(org.CmdSignIn, map[string]string{"username": "reader", "password": password}, nil), 200)
	grant := map[string]string{"orgId": orgID, "userId": userID, "resourceKind": "workspace", "resourceId": wsID, "role": "read_only"}
	check(root.cmd(org.CmdGrantRole, grant), 200)
	check(user.cmd(org.CmdRenameWorkspace, map[string]string{"orgId": orgID, "workspaceId": wsID, "name": "Forbidden"}), 403)
	check(user.do("GET", "/api/v1/theme", nil, nil), 200)

	const assets = "/api/v1/theme-assets"
	base := assets + "?orgId=" + orgID
	wsPath, projectPath := base+"&workspaceId="+wsID, base+"&projectId="+projectID
	webp := []byte("RIFF\x16\x00\x00\x00WEBPVP8 \x0a\x00\x00\x00\x10\x00\x00\x9d\x01\x2a\x01\x00\x01\x00")
	check(root.raw("POST", wsPath, "image/webp", webp, nil), 403)
	check(user.raw("POST", wsPath, "image/webp", webp, map[string]string{csrfHeader: user.csrf}), 403)
	check(root.raw("POST", wsPath, "image/webp", []byte("<svg/>"), map[string]string{csrfHeader: root.csrf}), 400)
	upload := func(path, mediaType string, data []byte) string {
		t.Helper()
		rec := root.raw("POST", path, mediaType, data, map[string]string{csrfHeader: root.csrf})
		check(rec, 201)
		var result struct{ ID string }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.ID == "" {
			t.Fatalf("upload result: %s, %v", rec.Body, err)
		}
		return result.ID
	}
	wsAsset := upload(wsPath, "image/webp", webp)
	check(s.client().do("GET", assets+"/"+wsAsset, nil, nil), 401)
	served := user.do("GET", assets+"/"+wsAsset, nil, nil)
	check(served, 200)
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
	check(root.raw("POST", wsPath, "image/webp", pngData, rootCSRF), 400)
	check(root.raw("POST", wsPath, "image/png", pngData[:8], rootCSRF), 400)
	check(root.raw("POST", wsPath, "image/png", encodePNG(2561), rootCSRF), 400)
	check(user.raw("POST", wsPath, "image/png", pngData, map[string]string{csrfHeader: user.csrf}), 403)
	pngAsset := upload(wsPath, "image/png", pngData)
	servedPNG := user.do("GET", assets+"/"+pngAsset, nil, nil)
	check(servedPNG, 200)
	if !bytes.Equal(servedPNG.Body.Bytes(), pngData) || servedPNG.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("wrong PNG asset response: %v", servedPNG.Header())
	}

	set := func(c *client, level, id, key string, value any) *httptest.ResponseRecorder {
		return c.cmd(settings.CmdSet, map[string]any{"orgId": orgID, "level": level, "scopeId": id, "key": key, "value": value})
	}
	check(set(root, "workspace", wsID, settings.KeyLogo, wsAsset), 200)
	check(set(user, "workspace", wsID, settings.KeyLogo, wsAsset), 403)
	check(set(root, "org", orgID, settings.KeyLogo, wsAsset), 400)
	projectAsset := upload(projectPath, "image/webp", webp)
	check(set(root, "project", projectID, settings.KeyLogo, projectAsset), 403)
	check(set(root, "workspace", wsID, settings.KeyProjectLogos, true), 200)
	check(set(root, "project", projectID, settings.KeyLogo, wsAsset), 400)
	check(set(root, "project", projectID, settings.KeyLogo, projectAsset), 200)
	check(set(root, "workspace", wsID, settings.KeyProjectLogos, false), 200)
	projectSettings := user.do("GET", "/api/v1/settings?orgId="+orgID+"&projectId="+projectID, nil, nil)
	check(projectSettings, 200)
	if strings.Contains(projectSettings.Body.String(), projectAsset) {
		t.Fatalf("disabled logo exposed: %s", projectSettings.Body)
	}

	themeWith := func(id string) any { return map[string]any{"light": map[string]string{"cover": id}} }
	check(set(root, "project", projectID, settings.KeyTheme, themeWith(wsAsset)), 200)
	check(set(root, "org", orgID, settings.KeyTheme, themeWith(wsAsset)), 400)
	check(set(root, "project", projectID, settings.KeyTheme, themeWith(uuid.NewV7().String())), 400)
	delete(grant, "role")
	check(root.cmd(org.CmdRevokeRole, grant), 200)
	check(user.do("GET", assets+"/"+wsAsset, nil, nil), 404)
}
