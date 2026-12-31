package mcp_test

import (
	"strings"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

func readCases() map[string]readCase {
	o := func(rest string) func(f *fixture) string {
		return func(f *fixture) string {
			r := strings.NewReplacer("{orgId}", f.org, "{wsId}", f.ws, "{pageId}", f.page, "{projectId}", f.project,
				"{key}", f.issueKey, "{issueId}", f.issue)
			return r.Replace(rest)
		}
	}
	return map[string]readCase{
		"/api/v1/session":                                        {on: onSelf, path: o("/api/v1/session")},
		"/api/v1/orgs":                                           {on: onSelf, path: o("/api/v1/orgs")},
		"/api/v1/settings/appearance":                            {on: onSelf, path: o("/api/v1/settings/appearance")},
		"/api/v1/theme":                                          {on: onSelf, path: o("/api/v1/theme")},
		"/api/v1/theme-assets/{id}":                              {on: onWorkspaceVisible, path: func(f *fixture) string { return "/api/v1/theme-assets/" + f.themeAsset }},
		"/api/v1/settings/single-key-shortcuts":                  {on: onSelf, path: o("/api/v1/settings/single-key-shortcuts")},
		"/api/v1/settings":                                       {on: onWorkspace, path: o("/api/v1/settings?orgId={orgId}&workspaceId={wsId}")},
		"/api/v1/tokens":                                         {on: onSelf, path: o("/api/v1/tokens")},
		"/api/v1/users":                                          {on: onAccounts, path: o("/api/v1/users"), min: access.RoleAdmin},
		"/api/v1/audit":                                          {on: onInstance, path: o("/api/v1/audit")},
		"/api/v1/orgs/{orgId}":                                   {on: onOrgVisible, path: o("/api/v1/orgs/{orgId}")},
		"/api/v1/orgs/{orgId}/access":                            {on: onOrgVisible, path: o("/api/v1/orgs/{orgId}/access")},
		"/api/v1/orgs/{orgId}/members":                           {on: onKB, offOK: true, path: func(f *fixture) string { return "/api/v1/orgs/" + f.org + "/members?kind=kb&id=" + f.kbID }},
		"/api/v1/o/{orgId}/w/{wsId}/tree":                        {on: onKB, path: o("/api/v1/o/{orgId}/w/{wsId}/tree")},
		"/api/v1/o/{orgId}/w/{wsId}/templates":                   {on: onKB, path: o("/api/v1/o/{orgId}/w/{wsId}/templates")},
		"/api/v1/o/{orgId}/pages/{pageId}":                       {on: onKB, path: o("/api/v1/o/{orgId}/pages/{pageId}")},
		"/api/v1/o/{orgId}/w/{wsId}/projects":                    {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/projects")},
		"/api/v1/o/{orgId}/today":                                {on: onOrgVisible, path: o("/api/v1/o/{orgId}/today")},
		"/api/v1/o/{orgId}/projects/{projectId}/issues":          {on: onProject, path: o("/api/v1/o/{orgId}/projects/{projectId}/issues")},
		"/api/v1/o/{orgId}/projects/{projectId}/issues/overview": {on: onProject, path: o("/api/v1/o/{orgId}/projects/{projectId}/issues/overview")},
		"/api/v1/o/{orgId}/issue/{key}":                          {on: onProject, path: o("/api/v1/o/{orgId}/issue/{key}")},
		"/api/v1/o/{orgId}/pages/{pageId}/backlinks":             {on: onKB, path: o("/api/v1/o/{orgId}/pages/{pageId}/backlinks")},
		"/api/v1/o/{orgId}/issues/{issueId}/links":               {on: onProject, path: o("/api/v1/o/{orgId}/issues/{issueId}/links")},
		"/api/v1/o/{orgId}/issues/{issueId}/timeline":            {on: onProject, path: o("/api/v1/o/{orgId}/issues/{issueId}/timeline")},
		"/api/v1/o/{orgId}/attributes":                           {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/attributes?workspaceId={wsId}")},
		"/api/v1/o/{orgId}/events":                               {on: onOrgVisible, path: o("/api/v1/o/{orgId}/events"), stream: true},
		"/api/v1/o/{orgId}/titles":                               {on: onOrgVisible, path: o("/api/v1/o/{orgId}/titles")},
		// Lists only what the actor can read.
		"/api/v1/o/{orgId}/search":               {on: onOrgVisible, path: o("/api/v1/o/{orgId}/search?q=quokkapage")},
		"/api/v1/o/{orgId}/pages/{id}/versions":  {on: onKB, path: func(f *fixture) string { return "/api/v1/o/" + f.org + "/pages/" + f.page + "/versions" }},
		"/api/v1/o/{orgId}/issues/{id}/versions": {on: onProject, path: func(f *fixture) string { return "/api/v1/o/" + f.org + "/issues/" + f.issue + "/versions" }},
		"/api/v1/o/{orgId}/pages/{id}/versions/{versionId}": {on: onKB, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/pages/" + f.page + "/versions/" + uuid.NewV7().String()
		}},
		"/api/v1/o/{orgId}/issues/{id}/versions/{versionId}": {on: onProject, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/issues/" + f.issue + "/versions/" + uuid.NewV7().String()
		}},
		"/api/v1/o/{orgId}/w/{wsId}/activity": {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/activity")},
		"/api/v1/o/{orgId}/w/{wsId}/trash":    {on: onWorkspaceVisible, path: o("/api/v1/o/{orgId}/w/{wsId}/trash")},
		// Each lists only what the actor administers.
		"/api/v1/o/{orgId}/trash": {on: onOrgVisible, path: o("/api/v1/o/{orgId}/trash")},
		"/api/v1/trash/orgs":      {on: onInstance, path: o("/api/v1/trash/orgs")},
		// Uploaded files, read through the page they belong to.
		"/api/v1/upload-limit": {on: onSelf, path: o("/api/v1/upload-limit")},
		"/api/v1/o/{orgId}/files/{fileId}": {on: onKB, path: func(f *fixture) string {
			return "/api/v1/o/" + f.org + "/files/" + f.file + "?page=" + f.page
		}},
		"/files/{orgId}/{fileId}": {on: onKB, path: func(f *fixture) string { return "/files/" + f.org + "/" + f.file + "?page=" + f.page }},
	}
}
