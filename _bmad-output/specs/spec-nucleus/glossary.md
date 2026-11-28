# Glossary — Nucleus v1

Code, UI, stories and tests use these terms exactly, with no synonyms. Issue never "task"; label never "tag" (tags are only AI and Non-AI); instance never "server" or "host".

## Structure

- **Instance**: one Nucleus installation: one binary, one `instance.db` and one database file per organization. It is the top level of the settings cascade. It never means the machine, which is the **host**.
- **Organization**: the top-level container, holding workspaces. Fully isolated from other organizations. Only root, a hidden member, sees into all of them.
- **Workspace**: belongs to one organization. Holds projects and exactly one KB.
- **Project**: belongs to one workspace and holds issues. Its key prefix (e.g. `PROJ`) is unique in the org and immutable after creation.
- **Issue**: a tracked unit of work in a project, with a type, title, description (editor content), status and attributes. To-dos tracked outside Nucleus become issues inside it.
- **Issue type**: the kind of issue (e.g. Task, Bug, Feature). Defaults ship, and admins add, edit and remove them. "Task" means only this type.
- **Issue key**: the display identifier `PREFIX-N`, assigned by the server and never reused. The issue's UUID is its identity.
- **Status**: a named stage (e.g. Backlog, Todo, In-progress, Review, Done). Each project owns its set, copied at creation from the status template. Each status maps to one status category.
- **Status category**: *todo*, *active* or *done*. Gives custom statuses a shared meaning.
- **KB (knowledge base)**: a workspace's tree of folders and pages. Disabled by default and enabled in workspace settings.
- **Home**: the root folder of a KB.
- **Folder**: a tree node holding folders and pages. It may carry a short `purpose` describing its contents (e.g. "API spec").
- **Page**: a KB document written in the editor. It sits in exactly one folder, has no sub-pages, and may link to pages and issues.
- **Link**: a reference between two items (page↔page, page↔issue, issue↔issue), shown at both ends. The target lists it among its backlinks.
- **Today**: each user's dashboard of their assigned open issues due today or overdue. It defaults to the current workspace, and "All workspaces" widens it to the org.
- **Label**: a marker defined in a project's label set and put on issues.

## People and access

- **User**: an account signing in with username and password, created by root or an admin. There is no self-signup. Users are deactivated, never deleted.
- **Root**: the user created at install. Controls the instance, is a hidden member of every organization, can access everything, and is never listed as a member.
- **Member**: a user holding a role on a resource or something containing it.
- **Scope** (of an admin): the resources the admin administers and everything inside them.
- **Role**: a named permission set granted on one resource. v1 has **Admin** (full access, including settings and members), **Editor** (create, edit, link, move and trash content, with no settings, members or roles; trash only items they created; restore only what they trashed) and **Read-only** (view everything inside it). Order: Admin > Editor > Read-only.
- **Permission**: a right on one resource (org, workspace, project or KB), granted through a role. A grant covers the whole resource and everything inside it, is inherited downward, and only adds access. A grantor can grant only roles equal to or lower than their own, within their scope.
- **Create-organization permission**: an instance-level right to create organizations. Root holds it by default and can grant it.
- **Scoped user**: a user whose permissions cover only specific resources. Never called a guest.
- **Guest**: an unauthenticated visitor to a public page. v2 only.
- **Solo mode**: an org setting ("Just me") that hides sharing and permission UI. It can be switched to team and back while the org has one listed member.

## AI

- **Agent**: an external AI client (Claude, Claude Code, Cursor, Codex and others) acting through MCP on behalf of one user, with exactly that user's permissions.
- **MCP server**: Nucleus's only AI surface. Agents call in; Nucleus never calls out.
- **Access token**: a user-created, named, revocable credential an agent uses to authenticate to MCP.
- **Client label**: the agent's display name in attributions (`User (Client)`), taken from MCP `clientInfo` on each call, or the token name if none is given. Self-reported and unverified.
- **AI tag**: a reserved tag on a page or folder, inherited downward. It marks content meant to be written by agents, and users can still edit that content. Agents set the tag through MCP and Editors and Admins set it in the web UI; only an Admin removes it.
- **Non-AI tag**: a reserved tag on a page or folder, inherited downward. No agent may change content under it. Editors and Admins add it in the web UI, and only an Admin removes it.
- **Skill**: a page in the `Skills` folder directly under Home, exposed to agents as an MCP prompt.

## Safety and history

- **Version**: a retained, attributed snapshot of a page or issue. Created on Save, on every agent write, on restore, before an agent write or restore when the current state has none (`pre_write`), and when unsaved edits are kept on a changed-item reload. Any retained version can be restored.
- **Revision / content revision**: server counters for an item's current state. `revision` advances on every write to the item. `content_revision` advances only on writes to its content. Content writes name the `content_revision` they were based on.
- **Trash**: where deleted items go, restorable. Each workspace has a trash (folders, pages, issues, projects), each org one for workspaces, and the instance one for orgs, which only root sees. A trashed subtree is one unit. Permanent deletion is web-UI only.
- **Workspace activity**: the feed of creates, updates and deletes of pages and issues in a workspace, by users and agents.
- **Audit log**: root's record of security events.

## Settings and appearance

- **Settings cascade**: instance > organization > workspace > project. An unset level inherits from the nearest ancestor that sets the value, then from the default.
- **Lock**: a parent-level fix of a setting that children cannot override.
- **Theme**: appearance settings (colors, font, density, corner radius, cover and background images), light and dark, applied through the cascade.
- **Safe mode**: a per-user switch that shows the built-in theme whatever the cascade sets.
- **Main box / content box**: the desktop frame (global navigation in the main box) and the inset panel holding the current item.
