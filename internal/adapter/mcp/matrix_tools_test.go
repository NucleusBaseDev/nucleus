package mcp_test

import (
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// orderCases are issues.Reorder and its tool: a new issue goes next to the fixture's.
func orderCases() (cmdCase, toolCase) {
	cmd := cmdCase{on: onProject, p: func(f *fixture, _ *actor) map[string]any {
		id, _ := f.newIssue()
		return orgPayload(f, map[string]any{"issueId": id, "after": f.issue})
	}}
	tool := toolCase{on: onProject, command: issues.CmdReorder, args: func(f *fixture, _ *actor) map[string]any {
		_, key := f.newIssue()
		return orgPayload(f, map[string]any{"key": key, "after": f.issueKey})
	}}
	return cmd, tool
}

// trashCases are the trash tools for pages, folders and issues.
func trashCases() map[string]toolCase {
	return map[string]toolCase{
		"kb_trash_page": {on: onKB, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage()})
		}, expect: adminOrOwner(onKB)},
		"kb_trash_folder": {on: onKB, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder()})
		}, expect: adminOrOwner(onKB)},
		"trash_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"trash_restore": {on: onKB, command: history.CmdRestoreWorkspaceItem, offOK: true, args: func(f *fixture, _ *actor) map[string]any {
			p := f.trashedPage()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "trashUnitId": p["trashUnitId"]})
		}, expect: ownDeletion(func(a *actor) bool { return a.roleOn(onWorkspace) >= access.RoleAdmin })},
		"issue_trash": {on: onProject, command: history.CmdTrashItem, args: func(f *fixture, _ *actor) map[string]any {
			_, key := f.newIssue()
			return orgPayload(f, map[string]any{"key": key})
		}, expect: adminOrOwner(onProject)},
	}
}

// toolCases has an entry for every tool.
func toolCases() map[string]toolCase {
	return joinCases(workspaceToolCases(), kbToolCases(), issueToolCases(), catalogToolCases(), discussionToolCases(), trashCases())
}

// workspaceToolCases are on the organization and its workspaces: what is in
// them, and their settings.
func workspaceToolCases() map[string]toolCase {
	return map[string]toolCase{
		"org_list":      {on: onSelf, args: func(*fixture, *actor) map[string]any { return map[string]any{} }},
		"search":        {on: onOrgVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"query": "quokkapage"}) }},
		"activity_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"skill_list":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"skill_get": {on: onKB, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "name": "Deploy"})
		}},
		"settings_read": {on: onWorkspace, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"settings_set": {on: onWorkspace, command: settings.CmdSet, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyKBEnabled, "value": true})
		}},
		"settings_clear": {on: onWorkspace, command: settings.CmdClear, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate})
		}},
		"settings_lock": {on: onWorkspace, command: settings.CmdLock, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"level": "workspace", "scopeId": f.ws, "key": settings.KeyTypeTemplate, "locked": false})
		}},
	}
}

// kbToolCases are on the knowledge base and its files.
func kbToolCases() map[string]toolCase {
	return map[string]toolCase{
		"kb_list_folder":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"folderId": f.home}) }},
		"kb_read_folder":    {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"folderId": f.home}) }},
		"kb_read_page":      {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"pageId": f.page}) }},
		"kb_list_templates": {on: onKB, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"kb_read_section": {on: onKB, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.page, "section": "Notes"})
		}},
		"kb_create_folder": {on: onKB, command: kb.CmdCreateFolder, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"parentId": f.home, "name": f.uniq("F ")})
		}},
		"file_upload": {on: onKB, command: files.CmdCreateFile, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.page, "name": "m.png", "contentBase64": "iVBORw0KGgoAAAANSUhEUg=="})
		}},
		"kb_create_page": {on: onKB, command: kb.CmdCreatePage, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.home, "name": f.uniq("Page ")})
		}},
		"kb_update_page": {on: onKB, command: kb.CmdUpdatePageContent, args: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "markdown": "Edited.\n", "baseContentRevision": f.pageRevision(p)})
		}},
		"kb_update_section": {on: onKB, command: kb.CmdUpdatePageSection, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.page, "section": "Notes", "markdown": "## Notes\n\nText.\n", "baseContentRevision": f.pageRevision(f.page)})
		}},
		"kb_rename_folder": {on: onKB, command: kb.CmdRenameFolder, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "name": f.uniq("Renamed ")})
		}},
		"kb_rename_page": {on: onKB, command: kb.CmdRenamePage, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "name": f.uniq("Renamed ")})
		}},
		"kb_move_folder": {on: onKB, command: kb.CmdMoveFolder, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "parentId": f.folder})
		}},
		"kb_move_page": {on: onKB, command: kb.CmdMovePage, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "folderId": f.folder})
		}},
		"kb_set_folder_purpose": {on: onKB, command: kb.CmdSetFolderPurpose, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"folderId": f.newFolder(), "purpose": "Notes"})
		}},
		"kb_set_template": {on: onKB, command: kb.CmdSetPageTemplate, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage(), "isTemplate": true})
		}},
		"kb_set_choices_done": {on: onKB, command: kb.CmdSetChoicesDone, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newChoicePage(), "done": true})
		}},
		"kb_set_ai_tag": {on: onKB, command: kb.CmdSetAITag, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"pageId": f.newPage()})
		}},
		"kb_link_page": {on: onKB, command: kb.CmdLinkPage, args: func(f *fixture, _ *actor) map[string]any {
			p := f.newPage()
			return orgPayload(f, map[string]any{"pageId": p, "targetPageId": f.page2, "baseContentRevision": f.pageRevision(p)})
		}},
	}
}

// issueToolCases are on issues and their links.
func issueToolCases() map[string]toolCase {
	return map[string]toolCase{
		"issue_today": {on: onOrgVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{}) }},
		"issue_list": {on: onProject, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project})
		}},
		"issue_get": {on: onProject, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"key": f.issueKey}) }},
		"issue_read_section": {on: onProject, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "section": "Acceptance criteria"})
		}},
		"issue_list_linked_pages": {on: onProject, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "direction": "outgoing"})
		}},
		"issue_create": {on: onProject, command: issues.CmdCreateIssue, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "title": f.uniq("I ")})
		}},
		"issue_create_many": {on: onProject, command: issues.CmdCreateIssues, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "issues": []map[string]any{{"title": f.uniq("Bulk ")}}})
		}},
		"issue_set_title": {on: onProject, command: issues.CmdSetTitle, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "title": "Narwhalissue"})
		}},
		"issue_set_status": {on: onProject, command: issues.CmdSetStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "status": "Todo"})
		}},
		"issue_set_type": {on: onProject, command: issues.CmdSetType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "type": "Task"})
		}},
		"issue_set_priority": {on: onProject, command: issues.CmdSetPriority, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "priority": "high"})
		}},
		"issue_set_assignee": {on: onProject, command: issues.CmdSetAssignee, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "assignee": "victim"})
		}},
		"issue_change_labels": {on: onProject, command: issues.CmdChangeLabels, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "add": []string{f.catalogEntry("label")}})
		}},
		"issue_set_due_date": {on: onProject, command: issues.CmdSetDueDate, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "dueDate": "2026-12-31"})
		}},
		"issue_claim": {on: onProject, command: issues.CmdClaimIssue, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": newKey(f), "place": "my-branch"})
		}},
		"issue_release": {on: onProject, command: issues.CmdReleaseIssue, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey})
		}},
		"issue_set_choices_done": {on: onProject, command: issues.CmdSetChoicesDone, args: func(f *fixture, _ *actor) map[string]any {
			_, key := f.newChoiceIssue()
			return orgPayload(f, map[string]any{"key": key, "done": true})
		}},
		"issue_update_description": {on: onProject, command: issues.CmdUpdateDescription, args: func(f *fixture, _ *actor) map[string]any {
			kk := newKey(f)
			return orgPayload(f, map[string]any{"key": kk, "description": "Edited.", "baseContentRevision": f.issueRevision(kk)})
		}},
		"issue_update_section": {on: onProject, command: issues.CmdUpdateDescriptionSection, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "section": "Acceptance criteria", "markdown": "## Acceptance criteria\n\n- [ ] one\n",
				"baseContentRevision": f.issueRevision(f.issueKey)})
		}},
		"issue_check_criterion": {on: onProject, command: issues.CmdCheckCriteria, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "items": []map[string]any{{"text": "one"}}, "checked": false})
		}},
		"issue_link_page": {on: onPair, command: links.CmdLinkIssuePage, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "pageId": f.page2})
		}},
		"issue_unlink_page": {on: onPair, offOK: true, command: links.CmdUnlinkIssuePage, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "pageId": f.page2})
		}},
		"issue_set_parent": {on: onProject, command: issues.CmdSetParent, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": newKey(f), "parent": f.issueKey})
		}},
		"issue_link": {on: onProject, command: links.CmdLinkIssues, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "type": "relates", "to": newKey(f)})
		}},
		"issue_unlink": {on: onProject, command: links.CmdUnlinkIssues, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "type": "blocks", "to": newKey(f)})
		}},
	}
}

// catalogToolCases are on the project's catalog.
func catalogToolCases() map[string]toolCase {
	return map[string]toolCase{
		"project_status_create": {on: onProject, command: issues.CmdCreateStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("S"), "category": "started"})
		}},
		"project_status_rename": {on: onProject, command: issues.CmdRenameStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "name": f.uniq("S")})
		}},
		"project_status_set_waits": {on: onProject, command: issues.CmdSetStatusWaits, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status"), "waitsForPerson": true})
		}},
		"project_status_reorder": {on: onProject, command: issues.CmdReorderStatuses, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusIds": f.catalogOrder("status")})
		}},
		"project_status_delete": {on: onProject, command: issues.CmdDeleteStatus, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "statusId": f.catalogEntry("status")})
		}},
		"project_type_create": {on: onProject, command: issues.CmdCreateType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("T")})
		}},
		"project_type_rename": {on: onProject, command: issues.CmdRenameType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type"), "name": f.uniq("T")})
		}},
		"project_type_reorder": {on: onProject, command: issues.CmdReorderTypes, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeIds": f.catalogOrder("type")})
		}},
		"project_type_delete": {on: onProject, command: issues.CmdDeleteType, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "typeId": f.catalogEntry("type")})
		}},
		"project_label_create": {on: onProject, command: issues.CmdCreateLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "name": f.uniq("L"), "color": "sky"})
		}},
		"project_label_rename": {on: onProject, command: issues.CmdRenameLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label"), "name": f.uniq("L")})
		}},
		"project_label_delete": {on: onProject, command: issues.CmdDeleteLabel, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"projectId": f.project, "labelId": f.catalogEntry("label")})
		}},
	}
}

// discussionToolCases are on the timeline, comments and custom attributes.
func discussionToolCases() map[string]toolCase {
	return map[string]toolCase{
		"issue_timeline": {on: onProject, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"key": f.issueKey}) }},
		"issue_comment_add": {on: onProject, command: issues.CmdAddComment, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "markdown": "A note"})
		}},
		"issue_comment_trash": {on: onProject, command: issues.CmdTrashComment, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "commentId": f.comment()})
		}, expect: adminOrOwner(onProject)},
		"issue_comment_restore": {on: onProject, command: issues.CmdRestoreComment, args: func(f *fixture, _ *actor) map[string]any {
			return orgPayload(f, map[string]any{"key": f.issueKey, "commentId": f.trashedComment()})
		}, expect: ownDeletion(func(a *actor) bool { return a.roleOn(onProject) >= access.RoleReadOnly })},
		"issue_set_attribute": {on: onProject, command: issues.CmdSetAttribute, args: func(f *fixture, _ *actor) map[string]any {
			_, name := f.attribute()
			return orgPayload(f, map[string]any{"key": f.issueKey, "attribute": name, "value": "x"})
		}},
		"attribute_list": {on: onWorkspaceVisible, args: func(f *fixture, _ *actor) map[string]any { return orgPayload(f, map[string]any{"workspaceId": f.ws}) }},
		"attribute_define": {on: onWorkspace, command: issues.CmdDefineAttribute, args: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "name": f.uniq("New "), "type": "date"})
		}},
		"attribute_rename": {on: onWorkspace, command: issues.CmdRenameAttribute, args: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "name": f.uniq("Renamed ")})
		}},
		"attribute_set_options": {on: onWorkspace, command: issues.CmdSetAttributeOptions, args: func(f *fixture, _ *actor) map[string]any {
			f.attribute()
			id := uuid.NewV7().String()
			f.root(issues.CmdDefineAttribute, map[string]any{"orgId": f.org, "workspaceId": f.ws, "attributeId": id, "name": f.uniq("Pick "),
				"type": "select", "options": []string{"A"}})
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id, "options": []string{"A", "B"}})
		}},
		"attribute_delete": {on: onWorkspace, command: issues.CmdDeleteAttribute, args: func(f *fixture, _ *actor) map[string]any {
			id, _ := f.attribute()
			return orgPayload(f, map[string]any{"workspaceId": f.ws, "attributeId": id})
		}},
	}
}

// newKey is the key of a fresh issue.
func newKey(f *fixture) string {
	_, key := f.newIssue()
	return key
}
