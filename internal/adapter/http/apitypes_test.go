package http

import (
	"encoding/json"
	"maps"
	nethttp "net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/search"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
	"github.com/NucleusBaseDev/nucleus/tools/apitypes"
)

// The web app's types are generated from the Go structs (dev api-types). The
// tests here compare them with what the server really sends: every response a
// test client of this package reads is checked, and TestAPITypes reads each
// kind once and sees the empty lists come as [], not null.

// responseTypes is the TypeScript type of each route's answer.
var responseTypes = map[string]string{
	"GET /healthz":                                               "Health",
	"GET /api/v1/session":                                        "Session",
	"GET /api/v1/orgs":                                           "OrgsJSON",
	"GET /api/v1/orgs/{orgId}":                                   "OrgDetail",
	"GET /api/v1/orgs/{orgId}/access":                            "AccessJSON",
	"GET /api/v1/orgs/{orgId}/members":                           "MembersJSON",
	"GET /api/v1/users":                                          "UsersJSON",
	"GET /api/v1/audit":                                          "AuditPage",
	"GET /api/v1/tokens":                                         "TokenListJSON",
	"GET /api/v1/trash/orgs":                                     "TrashedOrgsJSON",
	"GET /api/v1/settings":                                       "LevelSettings",
	"GET /api/v1/settings/appearance":                            "Appearance",
	"GET /api/v1/settings/single-key-shortcuts":                  "SingleKeyShortcuts",
	"GET /api/v1/theme":                                          "EffectiveSetting",
	"POST /api/v1/theme-assets":                                  "ThemeAssetJSON",
	"POST /api/v1/paste/markdown":                                "PastedJSON",
	"GET /api/v1/upload-limit":                                   "UploadLimitJSON",
	"POST /api/v1/o/{orgId}/files":                               "FileJSON",
	"GET /api/v1/o/{orgId}/files/{fileId}":                       "FileJSON",
	"GET /api/v1/o/{orgId}/w/{wsId}/tree":                        "TreeJSON",
	"GET /api/v1/o/{orgId}/pages/{pageId}":                       "PageJSON",
	"GET /api/v1/o/{orgId}/today":                                "TodayPage",
	"GET /api/v1/o/{orgId}/w/{wsId}/projects":                    "ProjectListJSON",
	"GET /api/v1/o/{orgId}/projects/{projectId}/issues":          "IssueListJSON",
	"GET /api/v1/o/{orgId}/projects/{projectId}/issues/overview": "IssueOverviewJSON",
	"GET /api/v1/o/{orgId}/issue/{key}":                          "IssueViewJSON",
	"GET /api/v1/o/{orgId}/issues/{issueId}/timeline":            "TimelineJSON",
	"GET /api/v1/o/{orgId}/attributes":                           "AttributeListJSON",
	"GET /api/v1/o/{orgId}/pages/{pageId}/backlinks":             "BacklinksJSON",
	"GET /api/v1/o/{orgId}/issues/{issueId}/links":               "IssueLinksJSON",
	"GET /api/v1/o/{orgId}/titles":                               "TitlesJSON",
	"GET /api/v1/o/{orgId}/search":                               "SearchResults",
	"GET /api/v1/o/{orgId}/pages/{id}/versions":                  "VersionListJSON",
	"GET /api/v1/o/{orgId}/pages/{id}/versions/{versionId}":      "VersionPreviewJSON",
	"GET /api/v1/o/{orgId}/issues/{id}/versions":                 "VersionListJSON",
	"GET /api/v1/o/{orgId}/issues/{id}/versions/{versionId}":     "VersionPreviewJSON",
	"GET /api/v1/o/{orgId}/w/{wsId}/activity":                    "ActivityListJSON",
	"GET /api/v1/o/{orgId}/trash":                                "TrashJSON",
	"GET /api/v1/o/{orgId}/w/{wsId}/trash":                       "WorkspaceTrashJSON",
	"GET /api/backup":                                            "BackupState",
	"PUT /api/backup/s3":                                         "BackupState",
	"POST /api/backup/runs":                                      "BackupState",
}

// untypedRoutes answer nothing the web app has a type for, with the reason.
var untypedRoutes = map[string]string{
	"/api/v1/o/{orgId}/w/{wsId}/templates": "the web app reads templates from the tree",
	"/api/v1/o/{orgId}/events":             "a stream: TestLiveEvents checks its frames as LiveChange[]",
	"/api/v1/theme-assets/{id}":            "an image",
	"/files/{orgId}/{fileId}":              "a file's bytes",
}

// resultTypes is the TypeScript type of each command's result that the web app
// reads.
var resultTypes = map[string]string{
	org.CmdCreateUser:                 "CreatedUser",
	org.CmdResetPassword:              "PasswordChanged",
	org.CmdChangePassword:             "PasswordChanged",
	org.CmdSetUserActive:              "UserActive",
	org.CmdCreateOrg:                  "CreateOrgResult",
	org.CmdCreateWorkspace:            "Workspace",
	org.CmdCreateAccessToken:          "CreatedToken",
	settings.CmdSetAppearance:         "Appearance",
	settings.CmdSetSingleKeyShortcuts: "SingleKeyShortcuts",
	settings.CmdSet:                   "EffectiveSetting",
	settings.CmdClear:                 "EffectiveSetting",
	settings.CmdLock:                  "EffectiveSetting",
	kb.CmdCreateFolder:                "FolderWrittenJSON",
	kb.CmdRenameFolder:                "FolderWrittenJSON",
	kb.CmdMoveFolder:                  "FolderWrittenJSON",
	kb.CmdSetFolderPurpose:            "FolderWrittenJSON",
	kb.CmdCreatePage:                  "PageWrittenJSON",
	kb.CmdRenamePage:                  "PageWrittenJSON",
	kb.CmdMovePage:                    "PageWrittenJSON",
	kb.CmdSetPageTemplate:             "PageWrittenJSON",
	kb.CmdSetChoicesDone:              "PageChoicesJSON",
	kb.CmdUpdatePageContent:           "PageWrittenJSON",
	issues.CmdCreateProject:           "ProjectWrittenJSON",
	issues.CmdCreateStatus:            "ProjectWrittenJSON",
	issues.CmdRenameStatus:            "ProjectWrittenJSON",
	issues.CmdReorderStatuses:         "ProjectWrittenJSON",
	issues.CmdDeleteStatus:            "ProjectWrittenJSON",
	issues.CmdSetStatusWaits:          "ProjectWrittenJSON",
	issues.CmdOpenToday:               "TodayOpened",
	issues.CmdCreateType:              "ProjectWrittenJSON",
	issues.CmdRenameType:              "ProjectWrittenJSON",
	issues.CmdReorderTypes:            "ProjectWrittenJSON",
	issues.CmdDeleteType:              "ProjectWrittenJSON",
	issues.CmdCreateLabel:             "ProjectWrittenJSON",
	issues.CmdRenameLabel:             "ProjectWrittenJSON",
	issues.CmdDeleteLabel:             "ProjectWrittenJSON",
	issues.CmdCreateIssue:             "IssueWrittenJSON",
	issues.CmdUpdateDescription:       "IssueWrittenJSON",
	issues.CmdSetStatus:               "IssueJSON",
	issues.CmdSetType:                 "IssueJSON",
	issues.CmdSetPriority:             "IssueJSON",
	issues.CmdSetTitle:                "IssueJSON",
	issues.CmdSetAssignee:             "IssueJSON",
	issues.CmdChangeLabels:            "IssueJSON",
	issues.CmdSetDueDate:              "IssueJSON",
	issues.CmdSetParent:               "IssueJSON",
	issues.CmdSetAttribute:            "IssueJSON",
	issues.CmdClaimIssue:              "IssueJSON",
	issues.CmdReleaseIssue:            "IssueJSON",
	issues.CmdSetChoicesDone:          "IssueChoicesJSON",
	issues.CmdReorder:                 "IssueReorderedJSON",
	issues.CmdDefineAttribute:         "AttributeDefJSON",
	issues.CmdAddComment:              "CommentAddedJSON",
	issues.CmdRestoreComment:          "CommentAddedJSON",
	issues.CmdTrashComment:            "CommentTrashedJSON",
	history.CmdSaveVersion:            "SavedJSON",
	history.CmdKeepAsVersion:          "SavedJSON",
	history.CmdRestoreVersion:         "RestoredJSON",
	history.CmdTrashItem:              "ItemTrashed",
	history.CmdRestoreWorkspaceItem:   "TrashedItem",
	history.CmdPurgeWorkspaceItem:     "RestoredItem",
}

// neverEmpty are the NonNil fields that always hold something, with the
// reason: TestAPITypes only sees them filled.
var neverEmpty = map[string]string{
	"bodies.Users.users":             "who may read it is in it",
	"org.OrgDetail.workspaces":       "an organization keeps at least one workspace",
	"org.CreateOrgResult.workspaces": "an organization keeps at least one workspace",
	"settings.Effective.levels":      "every setting has a level",
	"settings.Settings.settings":     "every level has settings",
	"kb.Tree.folders":                "Home is always there",
	"issues.ProjectResult.statuses":  "a project keeps at least one status",
	"issues.ProjectResult.types":     "a project keeps at least one type",
	"issues.IssueList.statuses":      "a project keeps at least one status",
	"issues.IssueList.types":         "a project keeps at least one type",
	"issues.IssueView.statuses":      "a project keeps at least one status",
	"issues.IssueView.types":         "a project keeps at least one type",
	"issues.TodayItem.statuses":      "a project keeps at least one status",
	"issues.Timeline.entries":        "an issue's creation is an entry",
	"history.Preview.attributes":     "a page has a name and an issue a title",
	"history.ActivityEntry.affected": "a command that changes nothing is no entry",
	"history.Trashed.items":          "it holds at least the item itself",
}

type apiTypes struct {
	checker *apitypes.Checker
	routes  *nethttp.ServeMux // finds a request's pattern
}

// loadAPITypes reads the types from the Go source once for the package.
var loadAPITypes = sync.OnceValues(func() (*apiTypes, error) {
	schema, err := apitypes.Load("../../..", apitypes.API)
	if err != nil {
		return nil, err
	}
	a := &apiTypes{checker: schema.NewChecker(), routes: nethttp.NewServeMux()}
	for pattern := range responseTypes {
		a.routes.Handle(pattern, nethttp.NotFoundHandler())
	}
	return a, nil
})

// checkType fails the test where raw isn't the TypeScript type ts.
func checkType(t *testing.T, what, ts string, raw []byte) {
	t.Helper()
	a, err := loadAPITypes()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range a.checker.Check(ts, raw) {
		t.Errorf("%s: the web app's type is wrong: %s (dev api-types, tools/apitypes/config.go)", what, p)
	}
}

// checkFrame checks the data line of an event stream's frame, and returns it.
func checkFrame(t *testing.T, data string) string {
	t.Helper()
	checkType(t, "the event stream", "LiveChange[]", []byte(strings.TrimPrefix(data, "data: ")))
	return data
}

// checkAPIType checks a JSON answer against the web app's type for it.
func checkAPIType(t *testing.T, req *nethttp.Request, rec *httptest.ResponseRecorder) {
	t.Helper()
	what := req.Method + " " + req.URL.Path
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") || req.URL.Path == mcpPath {
		return
	}
	if rec.Code >= 400 {
		checkType(t, what, "ErrorBody", rec.Body.Bytes())
		return
	}
	if name, ok := strings.CutPrefix(req.URL.Path, "/api/v1/cmd/"); ok {
		var out map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if ts := resultTypes[name]; ts != "" {
			checkType(t, what, ts, out["result"])
		}
		if s := out["session"]; s != nil {
			checkType(t, what, "Session", s)
		}
		return
	}
	a, err := loadAPITypes()
	if err != nil {
		t.Fatal(err)
	}
	if _, pattern := a.routes.Handler(req); pattern != "" {
		checkType(t, what, responseTypes[pattern], rec.Body.Bytes())
	}
}

// apiTour visits the API as root of one organization.
type apiTour struct {
	*client
	t                         *testing.T
	orgID, wsID, homeID       string
	folderID, pageID, otherID string // otherID: a second page
	projectID, issueID        string
	editor                    *client // a member; root is none, so no issue can be root's
	editorID                  string
	secondID                  string // a second workspace
}

func newID() string { return uuid.NewV7().String() }

// read gets each path, which must be there.
func (c *apiTour) read(paths ...string) {
	c.t.Helper()
	for _, p := range paths {
		if rec := c.do("GET", p, nil, nil); rec.Code != 200 {
			c.t.Fatalf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
}

// run dispatches a command, in the organization once there is one, and returns
// its result.
func (c *apiTour) run(name string, payload map[string]any) map[string]any {
	c.t.Helper()
	p := map[string]any{}
	if c.orgID != "" {
		p["orgId"] = c.orgID
	}
	maps.Copy(p, payload)
	return resultOf(c.t, c.cmd(name, p))
}

func newAPITour(t *testing.T) *apiTour {
	s := newServer(t, rootPassword)
	fs, set := sqlite.NewFilesStore(s.m), sqlite.NewSettingsStore(s.m)
	cascade := settings.NewCascadeReader(set)
	c := s.client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign-in = %d %s", rec.Code, rec.Body)
	}
	tour := &apiTour{client: c, t: t}
	// newServer leaves out files, the settings cascade, backups and events:
	// serve everything on the same store.
	s.h = New(Config{
		Static: testStatic, Dispatcher: s.d, Org: org.NewReader(sqlite.NewOrgStore(s.m)), Backup: &backupStub{},
		KB: kb.NewReader(sqlite.NewKBStore(s.m)), Issues: issues.NewReader(sqlite.NewIssuesStore(s.m), settings.NewReader(set)),
		Links: links.NewReader(sqlite.NewLinksStore(s.m)), Search: search.NewReader(sqlite.NewSearchStore(s.m)), History: history.NewReader(sqlite.NewHistoryStore(s.m)),
		Settings: settings.NewReader(set), Cascade: cascade, ThemeAssets: settings.NewThemeAssets(set, cascade),
		Files: files.NewReader(fs), Uploader: files.NewUploader(fs, fs, cascade), Events: sqlite.NewEventStore(s.m),
	})
	return tour
}

func TestAPITypes(t *testing.T) {
	c := newAPITour(t)
	c.instance()
	c.emptyOrg()
	c.content()
	c.everyRead()
	c.edits()
	c.trash()

	for _, p := range ReadRoutes() {
		if responseTypes["GET "+p] == "" && untypedRoutes[p] == "" {
			t.Errorf("GET %s has no type: name it in responseTypes, or say in untypedRoutes why it needs none", p)
		}
	}
	a, err := loadAPITypes()
	if err != nil {
		t.Fatal(err)
	}
	for _, types := range []map[string]string{responseTypes, resultTypes} {
		for _, from := range slices.Sorted(maps.Keys(types)) {
			if !a.checker.Saw(types[from]) {
				t.Errorf("%s: no response of type %s was read", from, types[from])
			}
		}
	}
	for _, f := range apitypes.API.NonNil {
		switch why := neverEmpty[f]; {
		case !a.checker.Saw(f):
			t.Errorf("%s: no response with it was read", f)
		case why == "" && !a.checker.SawEmpty(f):
			t.Errorf("%s: never came empty, so nothing proves it isn't null then: read such a response, or say in neverEmpty why there is none", f)
		case why != "" && a.checker.SawEmpty(f):
			t.Errorf("%s: came empty: remove it from neverEmpty", f)
		}
	}
}

// instance reads what belongs to no organization, before there is one.
func (c *apiTour) instance() {
	c.t.Helper()
	c.read("/healthz", "/api/v1/session", "/api/v1/orgs", "/api/v1/tokens", "/api/v1/trash/orgs", "/api/v1/audit", "/api/v1/users",
		"/api/v1/settings", "/api/v1/theme", "/api/v1/upload-limit", "/api/v1/settings/appearance", "/api/v1/settings/single-key-shortcuts", "/api/backup")
	csrf := map[string]string{csrfHeader: c.csrf}
	for _, call := range []struct {
		method, path string
		body         any
		status       int
	}{
		{"PUT", "/api/backup/s3", BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups"}, 200},
		{"POST", "/api/backup/runs", map[string]string{"destination": "local"}, 202},
	} {
		if rec := c.do(call.method, call.path, call.body, csrf); rec.Code != call.status {
			c.t.Fatalf("%s %s = %d %s", call.method, call.path, rec.Code, rec.Body)
		}
	}
	if rec := c.raw("POST", "/api/v1/paste/markdown", "text/markdown", []byte("# Hi"), csrf); rec.Code != 200 {
		c.t.Fatalf("paste = %d %s", rec.Code, rec.Body)
	}
	c.run(settings.CmdSetSingleKeyShortcuts, map[string]any{"enabled": false})
	c.run(settings.CmdSetAppearance, map[string]any{"appearance": "dark"})
	_, other := newUserClient(c.t, c.s, c.client, "other", "a password for testing", "192.0.2.30")
	c.run(org.CmdResetPassword, map[string]any{"userId": other, "password": "another password for testing"})
	c.run(org.CmdSetUserActive, map[string]any{"userId": other, "active": false})
	c.read("/api/v1/users")
	c.editor, c.editorID = newUserClient(c.t, c.s, c.client, "editor", "a password for testing", "192.0.2.31")
	c.run(org.CmdCreateAccessToken, map[string]any{"tokenId": newID(), "name": "Build"})
	c.read("/api/v1/tokens")
}

// emptyOrg makes the organization and reads its lists while they are empty.
func (c *apiTour) emptyOrg() {
	c.t.Helper()
	c.orgID, c.wsID, c.homeID = c.createOrg("Acme")
	c.read("/api/v1/o/"+c.orgID+"/w/"+c.wsID+"/projects", "/api/v1/o/"+c.orgID+"/w/"+c.wsID+"/activity?client=nobody", "/api/v1/audit?cursor=1")
	c.projectID = newID()
	c.run(issues.CmdCreateProject, map[string]any{"projectId": c.projectID, "workspaceId": c.wsID, "name": "Build", "keyPrefix": "BLD"})
	c.readOrg()
}

// readOrg reads the organization's and workspace's lists.
func (c *apiTour) readOrg() {
	c.t.Helper()
	o, w := "/api/v1/o/"+c.orgID, "/api/v1/o/"+c.orgID+"/w/"+c.wsID
	c.read("/api/v1/orgs/"+c.orgID, "/api/v1/orgs/"+c.orgID+"/access", "/api/v1/orgs/"+c.orgID+"/members?kind=org&id="+c.orgID,
		w+"/tree", w+"/templates", w+"/projects", w+"/activity", w+"/trash", o+"/trash", o+"/today", o+"/attributes", o+"/titles", o+"/search?q=spec",
		o+"/projects/"+c.projectID+"/issues", o+"/projects/"+c.projectID+"/issues?group=status", o+"/projects/"+c.projectID+"/issues?q=Sub-issue",
		o+"/projects/"+c.projectID+"/issues/overview", o+"/projects/"+c.projectID+"/issues/overview?group=status&layout=board&issue="+c.issueID,
		"/api/v1/settings?orgId="+c.orgID+"&workspaceId="+c.wsID)
}

// content makes a page and an issue, bare at first, then with one of
// everything they can hold.
func (c *apiTour) content() {
	c.t.Helper()
	c.folderID, c.pageID, c.otherID, c.issueID = newID(), newID(), newID(), newID()
	c.run(kb.CmdCreateFolder, map[string]any{"folderId": c.folderID, "parentId": c.homeID, "name": "Specs"})
	c.run(kb.CmdCreatePage, map[string]any{"pageId": c.pageID, "folderId": c.folderID, "name": "Spec"})
	c.run(issues.CmdCreateIssue, map[string]any{"issueId": c.issueID, "projectId": c.projectID, "title": "Fix login"})
	c.readItems()
	c.run(kb.CmdSetUserAITag, map[string]any{"itemKind": "folder", "itemId": c.folderID})

	c.run(kb.CmdCreatePage, map[string]any{"pageId": c.otherID, "folderId": c.homeID, "name": "Plan", "content": c.linkTo("the spec")})
	sub := newID()
	c.run(issues.CmdCreateIssue, map[string]any{"issueId": sub, "projectId": c.projectID, "title": "Sub-issue", "description": c.linkTo("the spec")})
	c.run(issues.CmdSetParent, map[string]any{"issueId": sub, "parentId": c.issueID})
	c.run(issues.CmdReorder, map[string]any{"issueId": sub, "after": c.issueID})
	c.run(links.CmdLinkIssuePage, map[string]any{"linkId": newID(), "issueId": c.issueID, "pageId": c.pageID})
	c.run(links.CmdLinkIssues, map[string]any{"linkId": newID(), "fromIssueId": c.issueID, "toIssueId": sub, "type": "blocks"})
	label := newID()
	c.run(issues.CmdCreateLabel, map[string]any{"projectId": c.projectID, "labelId": label, "name": "Urgent", "color": "red"})
	c.run(issues.CmdChangeLabels, map[string]any{"issueId": c.issueID, "add": []string{label}})
	c.run(issues.CmdDefineAttribute, map[string]any{"attributeId": newID(), "name": "Estimate", "type": "number"})
	c.run(issues.CmdDefineAttribute, map[string]any{"attributeId": newID(), "name": "Size", "type": "select", "options": []string{"S", "L"}})
	c.run(issues.CmdSetAttribute, map[string]any{"issueId": c.issueID, "attribute": "Estimate", "value": 3})
	c.run(org.CmdGrantRole, map[string]any{"userId": c.editorID, "resourceKind": "org", "resourceId": c.orgID, "role": "editor"})
	c.run(issues.CmdSetAssignee, map[string]any{"issueId": c.issueID, "assigneeId": c.editorID})
	c.run(issues.CmdSetDueDate, map[string]any{"issueId": c.issueID, "dueDate": "2020-01-02"})
	c.run(issues.CmdOpenToday, map[string]any{})
	c.run(issues.CmdClaimIssue, map[string]any{"issueId": sub, "place": "my-branch"})
	c.run(issues.CmdReleaseIssue, map[string]any{"issueId": sub})
	c.run(issues.CmdClaimIssue, map[string]any{"issueId": c.issueID})
	const choices = ":::choose-one\n- [x] Red\n- [ ] Blue\n:::\n"
	c.run(kb.CmdUpdatePageContent, map[string]any{"pageId": c.pageID, "baseContentRevision": 1, "markdown": choices})
	c.run(kb.CmdSetChoicesDone, map[string]any{"pageId": c.pageID, "done": true})
	c.run(issues.CmdUpdateDescription, map[string]any{"issueId": c.issueID, "baseContentRevision": 1, "markdown": choices})
	c.run(issues.CmdSetChoicesDone, map[string]any{"issueId": c.issueID, "done": true})
	comment := map[string]any{"issueId": c.issueID, "commentId": newID(), "content": c.linkTo("see")}
	c.run(issues.CmdAddComment, comment)
	delete(comment, "content")
	c.run(issues.CmdTrashComment, comment)
	c.run(issues.CmdRestoreComment, comment)
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), make([]byte, 64)...)
	rec := c.raw("POST", "/api/v1/o/"+c.orgID+"/files?page="+c.pageID+"&name=chart.png", "image/png", png, map[string]string{csrfHeader: c.csrf})
	if rec.Code != 200 {
		c.t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	webp := []byte("RIFF\x16\x00\x00\x00WEBPVP8 \x0a\x00\x00\x00\x10\x00\x00\x9d\x01\x2a\x01\x00\x01\x00")
	rec = c.raw("POST", "/api/v1/theme-assets?orgId="+c.orgID+"&workspaceId="+c.wsID, "image/webp", webp, map[string]string{csrfHeader: c.csrf})
	if rec.Code != 201 {
		c.t.Fatalf("theme image = %d %s", rec.Code, rec.Body)
	}
}

// linkTo is a document with a link to the page.
func (c *apiTour) linkTo(text string) map[string]any {
	return map[string]any{"schemaVersion": 1, "content": []any{map[string]any{
		"type": "paragraph", "attrs": map[string]any{"id": newID()},
		"content": []any{map[string]any{"type": "pageLink", "attrs": map[string]any{"pageId": c.pageID, "text": text}}},
	}}}
}

// readItems reads the page and the issue with their parts.
func (c *apiTour) readItems() {
	c.t.Helper()
	o := "/api/v1/o/" + c.orgID
	c.read(o+"/pages/"+c.pageID, o+"/pages/"+c.pageID+"/backlinks", o+"/pages/"+c.pageID+"/versions",
		o+"/issue/BLD-1", o+"/issues/"+c.issueID+"/links", o+"/issues/"+c.issueID+"/timeline", o+"/issues/"+c.issueID+"/versions")
}

func (c *apiTour) everyRead() {
	c.t.Helper()
	c.readOrg()
	c.readItems()
	c.read("/api/v1/o/"+c.orgID+"/issue/BLD-2", "/api/v1/o/"+c.orgID+"/search?q=login", "/api/v1/o/"+c.orgID+"/search?q=BLD-1",
		"/api/v1/o/"+c.orgID+"/pages/"+c.otherID+"/backlinks", "/api/v1/audit", "/api/v1/users", "/api/v1/orgs")
	for _, p := range []string{"/api/v1/o/" + c.orgID + "/today", "/api/v1/orgs/" + c.orgID + "/access"} {
		if rec := c.editor.do("GET", p, nil, nil); rec.Code != 200 {
			c.t.Fatalf("GET %s = %d %s", p, rec.Code, rec.Body)
		}
	}
}

// edits changes a setting, and saves, keeps and restores versions.
func (c *apiTour) edits() {
	c.t.Helper()
	c.run(settings.CmdSet, map[string]any{"level": "org", "scopeId": c.orgID, "key": settings.KeyKBEnabled, "value": true})
	c.secondID = newID()
	c.run(org.CmdCreateWorkspace, map[string]any{"workspaceId": c.secondID, "name": "Second"})
	for kind, id := range map[string]string{"page": c.pageID, "issue": c.issueID} {
		item := map[string]any{"itemKind": kind, "itemId": id}
		saved := c.run(history.CmdSaveVersion, item)
		version := saved["version"].(map[string]any)
		c.read("/api/v1/o/" + c.orgID + "/" + kind + "s/" + id + "/versions/" + version["id"].(string))
		c.run(history.CmdRestoreVersion, map[string]any{"itemKind": kind, "itemId": id, "versionId": version["id"], "baseRevision": version["revision"]})
		c.run(history.CmdKeepAsVersion, map[string]any{"itemKind": kind, "itemId": id, "baseContentRevision": version["contentRevision"], "content": c.linkTo("kept")})
	}
	c.readItems()
	c.readOrg()
}

// trash trashes an item, a project and an organization, and reads each trash.
func (c *apiTour) trash() {
	c.t.Helper()
	page := map[string]any{"itemKind": "page", "itemId": c.otherID}
	for _, then := range []string{history.CmdRestoreWorkspaceItem, history.CmdPurgeWorkspaceItem} {
		unit := c.run(history.CmdTrashItem, page)
		c.readOrg()
		c.run(then, map[string]any{"itemKind": "page", "itemId": c.otherID, "workspaceId": c.wsID, "trashUnitId": unit["trashUnitId"]})
		// A restored page is a change that names no field.
		if rec := c.editor.do("GET", "/api/v1/o/"+c.orgID+"/today", nil, nil); rec.Code != 200 {
			c.t.Fatalf("GET today = %d %s", rec.Code, rec.Body)
		}
	}
	c.run(history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": c.issueID, "subIssues": "detach"})
	c.run(history.CmdTrashItem, map[string]any{"itemKind": "project", "itemId": c.projectID})
	c.read("/api/v1/o/"+c.orgID+"/trash", "/api/v1/o/"+c.orgID+"/titles")
	c.run(history.CmdTrashItem, map[string]any{"itemKind": "workspace", "itemId": c.secondID})
	c.run(org.CmdTrashOrg, nil)
	c.read("/api/v1/trash/orgs")
}
