package mcp_test

import (
	"context"
	"encoding/json"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// commandCases has an entry for every registered command.
func commandCases() map[string]cmdCase {
	return joinCases(ownCommandCases(), orgCommandCases(), kbCommandCases(), issueCommandCases(), catalogCommandCases(),
		discussionCommandCases(), linkCommandCases(), historyCommandCases())
}

// ownCommandCases are the commands no role decides, those on what is the
// actor's own, and the settings.
func ownCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		// Public and server-only commands: no role decides them.
		org.CmdSignIn:              {skip: "public: every actor signs in above"},
		org.CmdSetupRoot:           {skip: "public, once: the setup token is spent"},
		org.CmdRecordSignInLimited: {skip: "server-only (org.Internal)"},
		org.CmdRecordLocalUnlock:   {skip: "server-only (org.Internal)"},
		org.CmdInitRootPassword:    {skip: "server-only (org.Internal)"},
		org.CmdRecordRootAccess:    {skip: "server-only (org.Internal)"},
		kb.CmdSetAITag:             {skip: "agents only: covered by kb_set_ai_tag"},

		// The actor's own.
		org.CmdSignOut: {on: onSelf, skip: "ends the session the matrix uses: covered by TestSignOut"},
		org.CmdChangePassword: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			return map[string]any{"currentPassword": a.password, "password": a.password}
		}},
		org.CmdCreateAccessToken: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			return map[string]any{"tokenId": uuid.NewV7().String(), "name": f.uniq("t")}
		}},
		org.CmdRevokeAccessToken: {on: onSelf, p: func(f *fixture, a *actor) map[string]any {
			id := uuid.NewV7().String()
			_, hash, hint, _ := org.NewTokenSecret()
			user := access.UserActor(a.userID)
			if a.root {
				user = rootActor()
			}
			f.as(user, org.CmdCreateAccessToken, map[string]string{"tokenId": id, "name": f.uniq("r"), "tokenHash": hash, "prefixHint": hint})
			return map[string]any{"tokenId": id}
		}},
		settings.CmdSetAppearance: {on: onSelf, p: func(*fixture, *actor) map[string]any { return map[string]any{"appearance": "dark"} }},
		settings.CmdSeedTimeZone:  {on: onSelf, p: func(*fixture, *actor) map[string]any { return map[string]any{"timeZone": "UTC"} }},
		issues.CmdOpenToday: {on: onWorkspaceVisible, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": f.ws})
		}, expect: func(a *actor) outcome {
			if a.root || a.inside() {
				return allowed
			}
			return notFound
		}},
		settings.CmdSet: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyKBEnabled, "value": true}
		}},
		settings.CmdClear: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate}
		}},
		settings.CmdLock: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate, "locked": false}
		}},
		settings.CmdSetSingleKeyShortcuts: {on: onSelf, p: func(*fixture, *actor) map[string]any {
			return map[string]any{"enabled": true}
		}},
	}
}

// managesVictim: the victim's one role is on the project, so only those who
// administer it manage the account, and others learn nothing.
func managesVictim(a *actor) outcome {
	switch {
	case a.roleOn(onProject) == access.RoleAdmin:
		return allowed
	case a.role == access.RoleAdmin:
		return notFound
	}
	return forbidden
}

// orgCommandCases are on accounts, the instance, organizations and grants.
func orgCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		// Accounts and the instance.
		org.CmdCreateUser: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": uuid.NewV7().String(), "username": f.uniq("new"), "password": matrixPassword}
		}},
		org.CmdResetPassword: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": f.victim, "password": matrixPassword}
		}, expect: managesVictim},
		org.CmdSetUserActive: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			// Already active: nothing changes for the cases that follow.
			return map[string]any{"userId": f.victim, "active": true}
		}, expect: managesVictim},
		org.CmdSetOrgCreator: {on: onAccounts, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"userId": f.victim, "allowed": false}
		}, expect: func(a *actor) outcome {
			if a.root {
				return allowed
			}
			return forbidden
		}},
		org.CmdCreateOrg: {on: onOrgCreation, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": uuid.NewV7().String(), "name": f.uniq("Org ")}
		}},

		// The organization and its grants.
		org.CmdSetOrgMode: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"mode": "team"}) }},
		org.CmdRenameOrg: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"name": f.uniq("Organization ")})
		}},
		org.CmdRenameWorkspace: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "name": f.uniq("Workspace ")})
		}},
		org.CmdCreateWorkspace: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": uuid.NewV7().String(), "name": f.uniq("Space ")})
		}},
		org.CmdGrantRole: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"userId": f.victim, "resourceKind": "project", "resourceId": f.project, "role": "read_only"})
		}},
		org.CmdRevokeRole: {on: onKB, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"userId": f.victim, "resourceKind": "kb", "resourceId": f.kbID})
		}},
		issues.CmdCreateProject: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": uuid.NewV7().String(), "workspaceId": f.ws, "name": f.uniq("P "), "keyPrefix": f.keyPrefix()})
		}},
	}
}

// kbCommandCases are on the knowledge base.
func kbCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		kb.CmdCreateFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": uuid.NewV7().String(), "parentId": f.home, "name": f.uniq("F ")})
		}},
		kb.CmdRenameFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "name": f.uniq("Renamed ")})
		}},
		kb.CmdMoveFolder: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "parentId": f.folder})
		}},
		kb.CmdSetFolderPurpose: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "purpose": "Notes"})
		}},
		// Made only by an upload: through the command route, an actor
		// allowed to add a file is refused for the missing upload.
		files.CmdCreateFile: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"fileId": uuid.NewV7().String(), "itemKind": "page", "itemId": f.page, "name": "x.png"})
		}, expect: func(a *actor) outcome {
			if w := expect(a, onKB, access.RoleEditor); w != allowed {
				return w
			}
			return "validation"
		}},
		kb.CmdCreatePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": uuid.NewV7().String(), "folderId": f.home, "name": f.uniq("Page ")})
		}},
		kb.CmdSetPageTemplate: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "isTemplate": true})
		}},
		kb.CmdSetChoicesDone: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newChoicePage(), "done": true})
		}},
		kb.CmdRenamePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "name": f.uniq("Renamed ")})
		}},
		kb.CmdMovePage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "folderId": f.folder})
		}},
		kb.CmdUpdatePageContent: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "baseContentRevision": f.pageRevision(p), "markdown": "Edited.\n"})
		}},
		kb.CmdUpdatePageSection: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.page, "baseContentRevision": f.pageRevision(f.page), "section": "Notes", "markdown": "## Notes\n\nText.\n"})
		}},
		kb.CmdLinkPage: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "baseContentRevision": f.pageRevision(p), "targetPageId": f.page2})
		}},
		kb.CmdSetUserAITag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},
		kb.CmdSetNonAITag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},
		kb.CmdRemoveTag: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}},
	}
}

// issueCommandCases are on issues.
func issueCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		issues.CmdCreateIssue: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": uuid.NewV7().String(), "projectId": f.project, "title": f.uniq("I ")})
		}},
		issues.CmdCreateIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "issues": []map[string]any{{"title": f.uniq("Bulk ")}}})
		}},
		issues.CmdSetStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "status": "Todo"})
		}},
		issues.CmdSetType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "type": "Task"})
		}},
		issues.CmdSetPriority: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "priority": "high"})
		}},
		issues.CmdSetAssignee: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "assigneeId": f.victim})
		}},
		issues.CmdChangeLabels: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "add": []string{f.catalogEntry("label")}})
		}},
		issues.CmdSetDueDate: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "dueDate": "2026-12-31"})
		}},
		issues.CmdClaimIssue: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": id, "place": "my-branch"})
		}},
		issues.CmdReleaseIssue: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue})
		}},
		issues.CmdSetChoicesDone: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newChoiceIssue()
			return orgPayload(f, map[string]any{"issueId": id, "done": true})
		}},
		issues.CmdSetTitle: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "title": "Narwhalissue"})
		}},
		issues.CmdUpdateDescription: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, key := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": id, "baseContentRevision": f.issueRevision(key), "markdown": "Edited.\n"})
		}},
		issues.CmdUpdateDescriptionSection: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "baseContentRevision": f.issueRevision(f.issueKey), "section": "Acceptance criteria",
				"markdown": "## Acceptance criteria\n\n- [ ] one\n"})
		}},
		issues.CmdCheckCriteria: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "items": []map[string]any{{"text": "one"}}, "checked": false})
		}},
	}
}

// catalogCommandCases are on the project's catalog: Admin on the project.
func catalogCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		issues.CmdCreateStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": uuid.NewV7().String(), "name": f.uniq("S"), "category": "started"})
		}},
		issues.CmdRenameStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "name": f.uniq("S")})
		}},
		issues.CmdSetStatusWaits: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "waitsForPerson": true})
		}},
		issues.CmdReorderStatuses: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusIds": f.catalogOrder("status")})
		}},
		issues.CmdDeleteStatus: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status")})
		}},
		issues.CmdCreateType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": uuid.NewV7().String(), "name": f.uniq("T")})
		}},
		issues.CmdRenameType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type"), "name": f.uniq("T")})
		}},
		issues.CmdReorderTypes: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeIds": f.catalogOrder("type")})
		}},
		issues.CmdDeleteType: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type")})
		}},
		issues.CmdCreateLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": uuid.NewV7().String(), "name": f.uniq("L"), "color": "sky"})
		}},
		issues.CmdRenameLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label"), "name": f.uniq("L")})
		}},
		issues.CmdDeleteLabel: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label")})
		}},
	}
}

// discussionCommandCases are on comments and custom attributes.
func discussionCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		issues.CmdAddComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": uuid.NewV7().String(), "markdown": "A note"})
		}},
		issues.CmdTrashComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.comment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdRestoreComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.trashedComment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdPurgeComment: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "commentId": f.trashedComment()})
		}, expect: adminOrOwner(onProject)},
		issues.CmdSetAttribute: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			_, name := f.attribute()
			return orgPayload(f, map[string]any{"issueId": f.issue, "attribute": name, "value": "x"})
		}},
		issues.CmdDefineAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": uuid.NewV7().String(), "name": f.uniq("New "), "type": "number"})
		}},
		issues.CmdRenameAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "name": f.uniq("Renamed ")})
		}},
		issues.CmdSetAttributeOptions: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			id := uuid.NewV7().String()
			f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": f.uniq("Pick "),
				"type": "select", "options": []string{"A"}})
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "options": []string{"A", "B"}})
		}},
		issues.CmdDeleteAttribute: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id})
		}},
	}
}

// linkCommandCases are on links: Editor on the issue and on the page.
func linkCommandCases() map[string]cmdCase {
	return map[string]cmdCase{
		issues.CmdSetParent: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": id, "parentId": f.issue})
		}},
		links.CmdLinkIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"fromIssueId": f.issue, "toIssueId": id, "type": "blocks", "linkId": uuid.NewV7().String()})
		}},
		links.CmdUnlinkIssues: {on: onProject, p: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.newIssue()
			return orgPayload(f, map[string]any{"issueId": f.issue, "otherIssueId": id, "type": "relates"})
		}},
		links.CmdLinkIssuePage: {on: onPair, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "pageId": f.page2, "linkId": uuid.NewV7().String()})
		}},
		links.CmdUnlinkIssuePage: {on: onPair, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"issueId": f.issue, "pageId": f.page2})
		}},
	}
}

// historyCommandCases are on versions and trash.
func historyCommandCases() map[string]cmdCase {
	// Root trashed this page. Only a workspace admin can act on another
	// user's deletion, even when the caller administers the KB.
	workspaceTrash := cmdCase{on: onKB, offOK: true, p: func(f *fixture, _ *actor) map[string]any {
		return f.trashedPage()
	}, expect: func(a *actor) outcome {
		if a.roleOn(onWorkspace) >= access.RoleAdmin {
			return allowed
		}
		if a.visible(onKB) {
			return forbidden
		}
		return notFound
	}}
	return map[string]cmdCase{
		history.CmdRestoreWorkspaceItem: workspaceTrash,
		history.CmdPurgeWorkspaceItem:   workspaceTrash,
		history.CmdSaveVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.page})
		}},
		history.CmdKeepAsVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": p, "baseContentRevision": f.pageRevision(p),
				"content": map[string]any{"schemaVersion": 1, "content": []any{}}})
		}},
		history.CmdRestoreVersion: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			var saved history.Saved
			_ = json.Unmarshal(f.root(history.CmdSaveVersion, map[string]any{"orgId": f.org, "itemKind": "page", "itemId": p}), &saved)
			pg, _, _ := f.kbr.Page(context.Background(), rootActor(), f.org, p)
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": p, "versionId": saved.Version.ID, "baseRevision": pg.Revision})
		}},
		history.CmdTrashItem: {on: onKB, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "page", "itemId": f.newPage()})
		}, expect: adminOrOwner(onKB)},

		// Container trash: a trashed project answers to its
		// workspace, a trashed workspace to its organization.
		history.CmdRestoreItem: {on: onWorkspace, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "project", "itemId": f.container("project", true)})
		}, expect: trashedAt(onWorkspace)},
		history.CmdPurgeItem: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"itemKind": "workspace", "itemId": f.container("workspace", true)})
		}, expect: trashedAt(onOrg)},
		// A fresh organization: only root holds a role on it.
		org.CmdTrashOrg: {on: onOrg, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(false)}
		}, expect: rootOnly},
		org.CmdRestoreOrg: {on: onInstance, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(true)}
		}},
		org.CmdPurgeOrg: {on: onInstance, p: func(f *fixture, _ *actor) map[string]any {
			return map[string]any{"orgId": f.trashedOrg(true)}
		}},
	}
}
