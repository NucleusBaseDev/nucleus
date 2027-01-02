---
title: "PRD: Nucleus — self-hosted lightweight workspace"
status: final
created: 2026-11-24
updated: 2026-12-13
---

# PRD: Nucleus
*Product name: Nucleus (resolved Open Question 3; see addendum A3).*

## 0. Document Purpose

This PRD defines v1 of Nucleus for its owner and for the downstream work that builds on it: UX design (DESIGN.md and EXPERIENCE.md), architecture, and epics and stories. It builds on the brainstorming intent document (`_bmad-output/brainstorming/brainstorm-selfhosted-lightweight-workspace-2026-11-22/brainstorm-intent.md`) and replaces it where the two differ. The Glossary (§3) fixes the vocabulary, and every other section uses it exactly. Each feature in §4 groups its functional requirements, which are numbered FR-1 to FR-84 across the whole document. System-wide quality targets are in §5. Anything inferred without confirmation is tagged `[ASSUMPTION]` and indexed in §11. Technical direction, research and naming options are in `addendum.md`.

On 2026-11-26 this PRD was aligned with the spec (`_bmad-output/specs/spec-nucleus/`), which is now the canonical build contract. The alignment covers the owner's answers to the open questions, the architecture spine's PRD deltas and the UX deltas. Where this PRD and the spec disagree, the spec wins.

## 1. Vision

People who keep their lives in Apple Notes or Obsidian have no proper home for their to-dos. Both tools can hold to-do lists, through plugins in Obsidian's case, but to-dos are not first-class there and the result is not clean. Nucleus is a self-hosted workspace where every to-do is a first-class issue: tracked through statuses, scheduled with due dates, and described in full when it needs detail. Each issue sits next to a knowledge base of pages that hold what lasts. A *Squats* page describes the exercise. Each workout is an issue linked to that page, and the page lists every linked issue, so it shows which days squats were done and what was done each time. The page is the reference, and the issues are the history.

A day starts in Nucleus. The user opens Today, sees the issues that matter, and adds new ones as they come up. When an issue produces something worth keeping, the user writes a page and links it to the issue. Having it all in one place is what makes coordinating easy. AI agents work in the same place: through MCP, Claude, Claude Code, Cursor, Codex and others read and write pages and issues just as the user does, and every change they make is versioned, attributed and reversible.

The same workspace is where software gets planned. PRDs, specs, documentation and the issues that drive development live in Nucleus, and agents write them there instead of in local Markdown files. Agents also learn what a folder holds (an API spec, a set of ADRs) and read the whole folder or only the section they need. Nucleus's own development is planned and tracked in Nucleus, from v0 onward.

Nucleus runs as a single binary on a 1 CPU / 1 GB host with no external dependencies. It competes on four things, in this order. First, the craft of its interface: clean, modern and classy, and easy to use. Second, speed. Third, a tiny footprint. Fourth, deep integration with AI. Being all-in-one is not the differentiator, since Notion, ClickUp and Plane all claim it. What sets Nucleus apart is that issues and pages are linked.

### 1.1 Principles

- **Craft first.** UI and UX quality is the primary differentiator and the owner's main worry. Two screens matter most: the main work screen (Today, the board and list, issue detail, and the KB page with its tree) and the admin settings screen. Both are held to the bar set by Linear for issues and by Notion and Obsidian for writing and the tree. Design comes before build (§7.3).
- **Speed is a feature.** Instant issue creation, smooth typing, fast search, keyboard-first, Cmd-K.
- **Every action is reversible.** Versions, trash and restore are what make free capture and free agent editing safe.
- **AI only calls in.** Nucleus never calls AI; its only AI surface is the MCP server.
- **Personal first, team-ready.** The full permission model exists from day one, but the UI reveals it only when it is needed.
- **Zero dependencies in the core.** SMTP, S3-compatible storage and OIDC are optional adapters.
- **Correct and reviewable over fast to build.** Nucleus is largely built by AI agents, so correctness and reviewability of its code matter more than time.
- **One settings cascade** drives themes, branding, templates, solo mode, the KB switch and locks.
- **Tone.** Nucleus is a place where your work lives (working brand line: "Your work has a home"). Copy is calm and personal, and suits one owner as well as a team.

## 2. Target Users

Nucleus is built for its owner first: one person running their own instance for personal to-dos and knowledge, and for planning software with AI agents. Other users join when the owner (as root) creates accounts for them. The typical added user is a developer who uses Nucleus for the same purposes. They may run their own organization on the instance, share an organization with the owner (for example, both as workspace admins), or both. An instance supports about 50 users (soft) and 100 at most.

AI agents are first-class actors. An agent acts through MCP on behalf of one user, with exactly that user's permissions.

### 2.1 Jobs To Be Done

- **Plan and track the day.** See what matters today, add issues the moment they come up, and move them through statuses without friction.
- **Keep what lasts next to what gets done.** Write reference pages (a workout, a how-to, a decision) and link the issues that act on them, so each page shows its own history.
- **Find it fast, anywhere.** Look up a page or an issue in seconds, on desktop web or on a phone.
- **Let AI do the filing.** Ask an external AI to create and update pages and issues, safely and reversibly, with every change attributed.
- **Plan software where it gets built.** Keep PRDs, specs, ADRs and development issues in one workspace that AI agents read from and write to, by folder or by section.
- **Make it one's own.** Have a tool that is fast, clean and themed to taste, on a host one controls.

### 2.2 Non-Users (v1)

- Teams that need real-time co-editing of the same page.
- Anyone who needs offline use.
- People who want a hosted SaaS rather than running Nucleus on their own host.
- Teams above about 100 users.
- Outside self-hosters before v1 ships. Only the owner installs Nucleus during v1 development. A polished install, upgrade and migration experience for others is out of v1 scope, but nothing in v1 may rule it out.

### 2.3 Sharing Boundaries

- Nothing is shared across organizations: each organization is isolated from every other. The one exception is root, a hidden member of every organization (FR-12).
- In v1, a project is shared only with members of its own workspace.
- Sharing a project across workspaces within one organization is a later addition and must remain possible.

### 2.4 Key User Journeys

- **UJ-1. Vipin plans the day before work starts.**
  Vipin, the owner, starts work and opens Nucleus on a laptop, already signed in. Today is the first screen and shows the issues due today. Vipin creates "Today's workout: squats" in about a second and links it to the *Squats* page. They move another issue from Todo to In-progress. The morning check is done in under a minute, and every issue for the day is in one place.

- **UJ-2. Vipin plans a new app with an AI agent.**
  Vipin starts a new app and asks Claude Code, connected to Nucleus over MCP, to draft the PRD and specs in the *Apps* workspace. The agent writes them as pages in that workspace's KB. It chooses the folder structure and page names, unless Vipin specifies them. Once the PRD and specs are in place, Vipin asks the agent to create the development issues in a project, linked to the pages they implement. Vipin opens Nucleus, reviews what the agent wrote, and edits pages and issues directly in the UI. Development starts from issues that point at their specs. Workspace activity lists everything the agent created, updated or deleted, so Vipin can review the whole batch from one place.
  **Edge case:** the agent rewrites a page Vipin has open. Vipin's browser shows that the page has changed and offers a reload, and keeps Vipin's unsaved edits as a version so nothing is lost. If the agent wrote against an outdated revision, its write is rejected and it retries against the latest content. Any agent write can be reverted in one action from the page's history.

- **UJ-3. Arjun gets an account.**
  Arjun, a developer friend, receives an account that root created. On first sign-in Arjun has no permissions and sees an empty state saying they don't have access to anything yet. Vipin grants Arjun workspace-admin access in a shared organization. Arjun signs in again and sees only that organization and its workspace, with its projects and KB. Arjun can create an organization of their own only if they hold the create-organization permission, which root holds by default and can grant. No member of Vipin's organizations can see into Arjun's organization. Root, as a hidden member of every organization, still can (FR-12).

## 3. Glossary

*Every later section uses these terms exactly, with no synonyms.*

**Structure**
- **Instance**: one Nucleus installation (one binary, with one instance database plus one database per organization), holding every user and organization. It is the top level of the settings cascade. It never means the machine Nucleus runs on; that is the **host**.
- **Organization**: the top-level container. It holds workspaces. Nothing is shared across organizations; only root, a hidden member, can see into all of them.
- **Workspace**: belongs to exactly one organization. It holds projects and exactly one KB.
- **Project**: belongs to exactly one workspace and holds issues. Its key prefix (e.g. `PROJ`) forms its issues' keys.
- **Issue**: a tracked unit of work in a project. It has a type, a title, a description (written in the editor), a status and attributes. Things people track outside Nucleus are called to-dos; once inside Nucleus they are issues.
- **Issue type**: the kind of issue, for example Task or Bug. Nucleus ships default types, and admins can add, edit and remove them. "Task" always means this issue type, never issues in general.
- **Issue key**: an issue's human-readable identifier, `PROJ-123`, assigned by the server.
- **Status**: a named stage an issue is in (e.g. Backlog, Todo, In-progress, Review, Done). Each project has its own set, copied at creation from a status template. Every status maps to one status category.
- **Status category**: one of *todo*, *active* or *done*. It gives custom statuses a shared meaning.
- **KB (knowledge base)**: a workspace's tree of folders and pages. It is disabled by default and enabled in workspace settings.
- **Home**: the root folder of a KB.
- **Folder**: a node in the KB tree that holds folders and pages.
- **Page**: a document in the KB, written in the editor. A page sits in exactly one folder, has no sub-pages, and may link to pages and issues.
- **Link**: a reference between two items (page↔page, page↔issue, issue↔issue). Every link appears at both ends, and the target lists it among its backlinks.
- **Today**: each user's personal dashboard of their open issues that are due today or overdue. It defaults to the current workspace, and an "All workspaces" toggle widens it to every project in the current organization that they can access.
- **Label**: a marker an admin defines in a project's label set and puts on issues. Labels are not the AI and Non-AI tags.

**People and access**
- **User**: an account that signs in with a username and password. Accounts are created by root or by an admin (of an organization, workspace or project); there is no self-signup.
- **Root**: the user created at install. Root controls the instance and is a hidden member of every organization. It can access everything, but never appears in member lists.
- **Member**: a user who holds a role on a resource or on something that contains it. Root is a member of every organization but is never listed.
- **Scope** (of an admin): the resources the admin administers, and everything inside them.
- **Role**: a named set of permissions granted to a user on one resource. v1 has three roles, in order Admin > Editor > Read-only. **Admin** gives full access to the resource and everything inside it, including settings and members. **Editor** lets the user create, edit, link, move and trash content (folders, pages, issues, comments) in the resource. It gives no access to settings, members, roles or locks, and no managing of statuses, issue types or labels, creating projects or deleting permanently. An Editor trashes only issues they created, and restores only what they trashed. **Read-only** lets the user view the resource and everything inside it.
- **Permission**: a right a user holds on one resource (an organization, workspace, project or KB), granted through a role. In v1, a grant always covers the whole resource and everything inside it. Permissions are inherited downward and only add access: a lower level cannot remove access inherited from above [ASSUMPTION]. A grantor can grant only roles and permissions equal to or lower than their own.
- **Create-organization permission**: an instance-level permission to create organizations. Root holds it by default and can grant it to others.
- **Scoped user**: a user whose permissions cover only specific resources. Never called a guest.
- **Guest**: an unauthenticated visitor to a public page. v2 only.
- **Solo mode**: an organization setting, chosen as "Just me" in the onboarding wizard, that hides sharing and permission UI. It can be switched to team, and back, while the organization has one listed member.

**AI**
- **Agent**: an external AI client (Claude, Claude Code, Cursor, Codex and others) that acts in Nucleus through MCP on behalf of one user, with exactly that user's permissions.
- **MCP server**: Nucleus's only AI surface. Agents call in to it; Nucleus never calls out to AI.
- **Access token**: a user-generated, revocable credential that an agent uses to authenticate to the MCP server.
- **AI tag**: a reserved tag on a page or folder, inherited by everything beneath it. It marks content meant to be written by agents; users can still edit it. Agents set it through MCP and Editors and Admins set it in the web UI; only an Admin removes it.
- **Non-AI tag**: a reserved tag on a page or folder, inherited by everything beneath it. No agent may change content that carries it. Editors and Admins add it in the web UI, and only an Admin removes it.
- **Skill**: a prompt or template stored as a page in a KB's Skills folder and exposed to agents through MCP.

**Safety and history**
- **Version**: a retained, attributed snapshot of a page or issue. A version is created when a user clicks Save, on every agent write (including changes to issue attributes), and when a user's unsaved edits are kept on a changed-item reload. Any retained version can be restored.
- **Revision**: the server's marker for the current state of a page or issue. It advances on every save, including autosave and agent writes. A content write (page content or issue description) names the revision it was based on. Attribute changes do not conflict: the last write to each field wins.
- **Trash**: where deleted items go, restorable. Each workspace has a trash for its folders, pages, issues and projects. A deleted workspace goes to its organization's trash, and a deleted organization goes to the instance trash, which only root sees. Deleting a folder trashes its whole subtree as one unit. Permanent deletion happens only from the web UI.
- **Workspace activity**: a feed of recent creates, updates and deletes of pages and issues in a workspace, by users and agents.

**Settings and appearance**
- **Settings cascade**: the levels at which settings are set: instance > organization > workspace > project. A level that leaves a setting unset inherits it from the level above.
- **Lock**: a setting that a parent level fixes so that its children cannot override it.
- **Theme**: a set of appearance settings (colors, font, density, corner radius, cover and background images) applied through the settings cascade.

## 4. Features

### 4.1 Install and First Run

**Description:** The owner installs Nucleus on a small host by running one binary. Everything is in that binary: server, UI and storage. The core needs no external services. Nucleus serves HTTPS directly and obtains its own certificates, so DNS points straight at it with no reverse proxy. Without a DNS name, as on first boot or in local testing, it serves plain HTTP on localhost only. On first start the binary prints a one-time setup token, which the owner enters in the web UI to set root's password. Root can create users straight away. The first organization is created from the web UI; none exists by default. A short wizard then asks "Just me" or "A team", which sets solo mode. Realizes UJ-1 and UJ-3.

#### FR-1: Single-binary install
The owner can install and run Nucleus as one binary with its UI embedded and no external dependencies.

**Consequences (testable):**
- A fresh host with only the binary starts Nucleus and serves the web UI; no database server, cache, search engine or CDN is needed.
- SMTP, S3-compatible storage and OIDC are optional adapters; none is needed to install or run Nucleus.

#### FR-2: Direct HTTPS
Nucleus serves HTTPS itself, obtaining and renewing certificates automatically, when the host's DNS name points at it and ports 80 and 443 are reachable.

**Consequences (testable):**
- With DNS configured, the first start obtains a valid certificate without manual steps.
- Certificates renew before expiry without a restart.
- With no DNS name configured, Nucleus serves plain HTTP on localhost only and refuses plain HTTP from any other address.

#### FR-3: Root setup by one-time token
On first start, the owner can set root's password using a one-time setup token printed by the binary, or a root password supplied through an environment variable.

**Consequences (testable):**
- Until root's password is set, every page except root setup is unavailable.
- The setup token works once; after use, or after root's password is set by the environment variable, it is rejected.
- No flow lets the first visitor claim root without the token.

#### FR-4: Users before organizations
Root can create users before any organization exists.

#### FR-5: First organization from the web UI
A user with the create-organization permission can create an organization from the web UI. A new instance has no organization.

#### FR-6: Onboarding wizard
After creating their first organization, the user can choose "Just me" (solo mode) or "A team". The choice can be changed later while the organization has one listed member.

**Out of Scope:**
- A polished install, upgrade and migration experience for outside self-hosters (see §2.2). v1 must not rule it out.

### 4.2 Accounts, Roles and Permissions

**Description:** Users sign in with a username and password. Nobody signs up; root or an admin creates every account. A new account has no access until someone grants it a role on a resource. Until then, the user sees an empty state saying they have no access yet. v1 has three roles, Admin, Editor and Read-only, granted on an organization, workspace, project or KB. A grant covers the whole resource and everything inside it, and grants only add access. A grantor can grant only roles equal to or lower than their own, on resources within their own scope. The same rules apply in the UI, in the API and through MCP. Realizes UJ-3.

#### FR-7: Sign in
A user can sign in with a username and password and stay signed in through a session, and can sign out.

**Consequences (testable):**
- Repeated failed sign-ins for a username or from a client are rate-limited.
- Failed sign-ins from elsewhere don't lock a user out of a browser they have signed in from before; that browser has its own limit.
- Passwords are stored only as strong one-way hashes.
- There is no email-based sign-in and no self-signup screen.

#### FR-8: Create accounts
Root, and any admin of an organization, workspace or project, can create a user account with a username and an initial password.

**Consequences (testable):**
- A new account has no roles.
- A user with no roles who signs in sees an empty state saying they have no access yet, never a blank screen.

#### FR-9: Manage accounts
A user can change their own password. Root and admins can reset the passwords of users who hold a role within their scope, and can deactivate and activate them. A deactivated user cannot sign in, and their access tokens stop working.

**Consequences (testable):**
- Changing one's own password needs the current one; a wrong one counts toward the sign-in rate limit. The user's other sessions end and their other browsers are forgotten for the sign-in limit; the current one and their access tokens keep working.
- Root resets anyone's password. An admin resets a user only when every role that user holds lies where the admin is Admin (or the user has no role and the admin created the account), and never root or a holder of the create-organization permission; any other attempt is refused without revealing the user (owner decision 2026-12-10). A reset ends all the user's sessions; their access tokens keep working.
- Whoever may reset a user's password may deactivate them, after one confirmation, and activate them again; nobody deactivates themselves, so never the last root user. Deactivating ends all their sessions and live connections at once, revokes their access tokens for good and forgets their browsers. Their name, roles and assigned issues stay; they are marked deactivated where they appear and not offered as an assignee or member. Activating lets them sign in again; they make new access tokens (owner decision 2027-01-01).
- None of these is offered to agents. Each writes an audit entry; no password appears in logs, audit details or history.

#### FR-10: Grant roles
An admin of a resource can grant another user the Admin, Editor or Read-only role on that resource, or on any workspace, project or KB inside it, and can revoke it.

**Consequences (testable):**
- Admin on a resource grants full access to it and everything inside it, including its settings and members.
- Editor on a resource lets the user create, edit, link, move and trash its content. Settings, members, roles, locks, statuses, issue types and labels are view-only to them. They cannot create projects or delete permanently. They can restore from trash only items they trashed, and trash only issues they created.
- An Admin at any level containing an item can trash any item. Every other user can trash only items they created (issues, pages, folders, comments).
- Editors can add the Non-AI tag.
- Editor can be granted on specific resources to a user who is Read-only elsewhere. Editors cannot grant roles.
- Read-only on a resource lets the user view it and everything inside it, and change nothing.
- A refused or missing item never reveals the name of anything the user cannot see.
- A KB can be granted on its own, without its workspace's projects [ASSUMPTION].
- A grantor cannot grant a role higher than their own, or on a resource outside their scope; the attempt is refused.
- Revoking a role takes effect on the user's next request, including requests from their agents.

**Out of Scope:**
- Custom roles beyond Admin, Editor and Read-only.
- Grants on a single folder or page.
- Sharing across organizations, which is never allowed (§2.3).

#### FR-11: Create-organization permission
Root holds the create-organization permission by default and can grant it to or revoke it from any user. Only users holding it can create organizations. A holder who creates an organization becomes its Admin (owner decision 2026-12-10). Granting and revoking it are audited and apply from the user's next request.

#### FR-12: Root as hidden member
Root is a hidden member of every organization. It can access every resource on the instance, but it never appears in an organization's member list, assignee picker or sharing UI. Its access is an instance setting, on by default, so that a later version can limit root to administration without a data migration.

**Consequences (testable):**
- Root does not appear in any organization's member list.
- When root accesses an organization where it holds no explicit role, one audit entry is written per root session or token, organization and UTC day, before the first response is sent.
- Changes root makes are attributed to root in versions and workspace activity.

**Notes:**
- Members are told (owner decisions 2026-12-23 and 2026-12-25, Open Question 9). While root access is on, Settings shows every member a permanent note at the organization, workspace and project levels: "The root user of this Nucleus instance can see and change everything in this organization, without appearing in its member list." While it is off, there is no note. Root still never appears in member lists, assignee pickers or sharing UI.

#### FR-13: One permission model everywhere
The web UI, the API and the MCP server enforce the same permissions. An agent can never do more than the user whose access token it uses.

**Consequences (testable):**
- An automated test matrix covers every role on every resource type, for every read and write operation, through the API and through MCP.

**Notes:**
- The Editor role (FR-10) lets users edit content without being able to change settings or members (resolves Open Question 4).

### 4.3 Organizations, Workspaces, Projects and the Settings Cascade

**Description:** Work is organized as organization > workspace > project > issue, and each workspace also holds one KB. Organization admins create workspaces, and workspace admins create projects. A new project copies its statuses and issue types from the template in effect when it is created. After that, the project owns its copies, and later template changes do not touch it.

Settings follow one cascade: instance > organization > workspace > project. A setting left unset at a level inherits from the level above, and a parent can lock a setting so its children cannot override it. One settings screen layout is used at every level. For each setting it shows whether the value is inherited, overridden or locked, and where it comes from. This one mechanism drives themes and branding, status and issue-type templates, custom attributes, the KB on/off switch, solo mode and locks.

Deleting a project, workspace or organization moves it, with everything inside it, to the trash as one restorable unit. Permanent deletion is also possible. Realizes UJ-2 and UJ-3.

#### FR-14: Create workspaces
An organization admin can create a workspace in that organization. Each workspace has exactly one KB, disabled by default, which a workspace admin can enable or disable in workspace settings.

**Consequences (testable):**
- Disabling a KB hides it but keeps its content; enabling it again restores it unchanged [ASSUMPTION].

#### FR-15: Create projects
A workspace admin can create a project in that workspace with a name and a key prefix.

**Consequences (testable):**
- The key prefix is unique within the organization. Issue keys take the form `PREFIX-N`.
- The key prefix cannot change after creation, and issues do not move between projects in v1.

#### FR-16: Status and issue-type templates
A new project copies its statuses and issue types from the templates in effect for it. The defaults are statuses Backlog, Todo, In-progress, Review and Done, and issue types Task, Bug and Feature [ASSUMPTION].

**Consequences (testable):**
- Changing a template affects only projects created afterward.

#### FR-17: Settings inheritance
An admin can set any cascading setting at the level they administer. A level that leaves a setting unset uses the value from the nearest ancestor that sets it, falling back to the instance default.

#### FR-18: Setting locks
An admin can lock a setting at their level so that no level below can override it.

**Consequences (testable):**
- Overriding a locked setting is refused by the server, whether through the UI, the API or MCP.
- Locking a setting makes the locked value effective everywhere below that level.

#### FR-19: One settings layout
Every level's settings screen uses the same layout. Each setting shows its effective value and whether it is inherited, overridden or locked, together with the level it comes from. An overridden setting can be reverted to inherited in one action.

#### FR-20: Delete containers to trash
An admin of a project, workspace or organization can delete it. It moves to the trash with everything inside it as one unit, and an admin can restore it intact.

**Consequences (testable):**
- A deleted project goes to its workspace's trash, a deleted workspace to its organization's trash, and a deleted organization to the instance trash, which only root sees.
- Built (BEN-39, FEN-59): delete is in each container's settings, with a confirmation naming what moves. The trash lists sit on the level above: the workspace's settings list its deleted projects, the organization's its workspaces, and the instance's (root) the organizations. Restore brings a container back intact. A project whose workspace is in the trash is refused, and so is a workspace whose name was taken meanwhile. An organization keeps at least one workspace. Organization admins delete their own organization; only root restores it.

#### FR-21: Permanently delete containers
An admin of a project, workspace or organization can permanently delete it from the trash, from the web UI only, after a confirmation that names what will be lost [ASSUMPTION].

**Consequences (testable):**
- MCP offers no permanent delete for any item.
- Nothing in the trash is deleted automatically [ASSUMPTION].
- Built (BEN-39, FEN-59): permanent delete of a project, workspace or organization needs a signed-in browser session (API tokens and MCP are refused) and the typed name, after a confirmation naming what is lost. Every delete, restore and permanent delete writes an audit entry.

### 4.4 Editor

**Description:** Pages and issue descriptions share one editor. It is block-based underneath but reads as one continuous document: there are no separate edit and view modes, and no block chrome until the user asks for it. Typing has to feel effortless. Keystrokes appear immediately, even on a 10,000-word page, and the caret glides to its new position instead of jumping, whether the user types, uses the arrow keys or clicks. The editor covers what specs and PRDs need: headings, lists, tables, code blocks, callouts and toggles. Images and file attachments can be uploaded. Video is embedded only from links, and image links display as images. Pasted Markdown becomes formatted content. Every page is also plain Markdown: agents read and write it as Markdown, and the content survives the round trip unchanged. Realizes UJ-1 and UJ-2.

#### FR-22: One continuous editor
A user can write and edit a page or an issue description in a single surface with no mode switch.

**Consequences (testable):**
- No toolbar, block border or handle is visible while the user is just reading or typing. Text blocks have no hover handles and move with `Alt+↑/↓`. Drag handles appear on hover or focus only on tables, images, code blocks, attachments and embeds.
- Typing `/` opens an insert menu for every block type in FR-24 [ASSUMPTION].
- Issue descriptions use the same editor with the same blocks.

#### FR-23: Smooth caret
The caret moves to each new position with a short animation instead of jumping: when typing, using the arrow keys, clicking, or moving between lines.

**Consequences (testable):**
- When the OS reduce-motion preference is on, the caret moves without animation.
- The animation never delays text input or makes the caret lag behind the text.

#### FR-24: Spec-ready blocks
A user can add paragraphs, headings, bulleted, numbered and check lists [ASSUMPTION for check lists], quotes, dividers, tables, code blocks with a chosen language and syntax highlighting, callouts, toggles, and links to URLs, pages and issues.

**Consequences (testable):**
- Tables support adding, removing and reordering rows and columns.
- Code blocks keep whitespace exactly.
- Built (BEN-111): a check list is a list of things to do (the default), or asks the reader to choose one or any of its items. A choose-one list never has two ticked items. A person or an agent can mark the choices of a page or an issue as done; the mark says who and when, and whether a choice changed since. Available in the API and MCP (`kb_set_choices_done`, `issue_set_choices_done`; `kb_read_page` and `issue_get` return the mark).

#### FR-25: Images
A user can upload an image into a page, or paste an image URL that displays as an image.

#### FR-26: Video from links
A user can paste a video link, which displays as a playable video. Video files cannot be uploaded.

**Consequences (testable):**
- Uploading a video file is refused with a message explaining that only links are supported.
- Players embed only from YouTube, Vimeo and Loom. Any other link stays a normal link.

#### FR-27: File attachments
A user can attach a file to a page or an issue, shown as a card that downloads the file.

**Consequences (testable):**
- An upload above the instance's upload size limit (an instance setting with a default) is refused before upload, with the limit shown [ASSUMPTION].

#### FR-28: Paste as formatted content
Pasted Markdown, and HTML copied from web pages [ASSUMPTION], become formatted blocks. Source styling such as fonts and colors is dropped.

**Consequences (testable):**
- Markdown text pasted into a page, an issue description or a comment becomes the blocks the Markdown converter makes of it (FR-29), with fresh block ids. If the conversion fails, the text pastes as plain text.
- HTML pasted from a web page keeps headings, lists, tables, code, quotes, links, images and bold, italic and strike-through; styles, classes, fonts, unsafe links and scripts are dropped and nothing in it runs.
- Text pasted into a code block stays literal.

#### FR-29: Markdown round trip
Every page and issue description can be read and written as Markdown in one canonical dialect. Writing that Markdown back yields the same content.

**Consequences (testable):**
- For every block type in FR-24 to FR-27, converting from the editor to Markdown and back changes nothing. This is checked by a corpus of golden round-trip tests.
- Markdown written by an agent displays in the editor as the agent intended.

#### FR-30: Mermaid diagrams *(Could; in v1 by owner decision 2026-12-13)*
A user can add a Mermaid block that renders as a diagram and edits as source.

**Consequences (testable):**
- A Mermaid block is a fenced `mermaid` code block in Markdown; its source is stored and returned exactly as written, through the editor, agents and versions.
- The diagram is drawn in the same isolated sandbox as HTML previews, by a self-hosted copy of Mermaid loaded only when a diagram is shown. Invalid source shows an inline error, with a way back to the source.

**Feature-specific NFRs:**
- On a 10,000-word page, each keystroke appears on screen within one frame (about 16 ms) on a mid-range laptop and stays imperceptible on a mid-range phone [ASSUMPTION: targets to confirm].
- A 10,000-word page opens ready to edit within the page-open target set during testing (NFR-6).

### 4.5 KB

**Description:** Each workspace's KB is a tree that starts at the Home folder. Folders hold folders and pages, and a page always sits in exactly one folder. Folders and pages look clearly different: folders come first, with a chevron and a folder glyph, then pages with a document glyph, each group sorted alphabetically. The tree works fully from the keyboard, and dragging an item shows a drop line where it will land. Pages link to other pages and to issues, and every page lists what links to it. That list includes linked issues, so a *Squats* page shows every workout issue and its date. A folder can say what it holds, such as an API spec, so agents know how to read it. Users make their own templates; Nucleus ships none. A folder named Skills holds prompts that agents can use. Pages and folders can carry the AI tag or the Non-AI tag. Realizes UJ-1 and UJ-2.

#### FR-31: KB tree
A user can browse the KB as a tree rooted at Home, with folders nested to any depth.

**Consequences (testable):**
- Within a folder, subfolders are listed first, then pages, each sorted alphabetically without regard to case. Numbers in names compare by value, of any length: 1, 2, 10, and "1" before "01" (BEN-103). Accents count only between names that are otherwise equal. The order is the same in every list of folders, pages and templates, for people and agents, on every load.
- Folders and pages are told apart by glyph and type weight as well as by position.
- The tree sits in the floating rail. Several folders can be open at once, and the folder holding the open page is marked by an accent open-folder glyph.

#### FR-32: Create, rename and move
An admin of the KB can create a folder or page in any folder, rename it, and move it to another folder by dragging. While dragging, a drop line shows where the item will land.

**Consequences (testable):**
- Two pages in the same folder cannot share a name [ASSUMPTION].
- Moving a folder moves everything inside it.

#### FR-33: Keyboard tree navigation
A user can move through the tree, expand and collapse folders, and open items with the keyboard alone, and can jump to an item by typing the start of its name.

#### FR-34: Links and backlinks
A user can link a page to another page or to an issue. Every page shows a backlinks panel listing the pages and issues that link to it.

**Consequences (testable):**
- Linked issues in the backlinks panel show their key, title, status and due date, and can be sorted by date.
- An issue shows the pages it links to, and the pages that link to it.
- Renaming or moving a page does not break links to it.
- A link can point to a section of a page (by heading), for example from an issue to the spec section it implements.

#### FR-35: Folder purpose for agents
A user or an agent can mark what a folder contains, for example "API spec" or "ADRs". Agents can discover this through MCP and then read either the whole folder or just the section they need (see §4.9). The purpose is a short text attribute on the folder, settable by users and agents. There is no index-page convention (resolves Open Question 8).

#### FR-36: User templates
A user can mark any page as a template. When creating a page, a user can start from any template in the workspace [ASSUMPTION].

**Out of Scope:**
- Built-in templates: v1 ships none.

#### FR-37: Skills folder
Pages in a KB folder named Skills are offered to agents through MCP as skills (reusable prompts and templates). How each AI client uses them varies.

#### FR-38: AI and Non-AI tags
A user can tag a page or folder AI or Non-AI. A folder's tag applies to everything beneath it, and the tag nearest to a page wins.

**Consequences (testable):**
- The tree shows a badge on tagged items, with a lock badge for Non-AI.
- When a user edits an AI-tagged page, a banner says the page is meant to be written by AI. The user can still edit it.
- Every agent write to a Non-AI page is refused by the server (FR-62).
- Agents set the AI tag through MCP, and Editors and Admins set it in the web UI (owner decision, 2026-11-28). Only an Admin removes it, in the web UI. Agents never remove it.
- Editors and Admins add the Non-AI tag in the web UI. Only an Admin removes it [ASSUMPTION]. Agents never add or remove it.

**Out of Scope:**
- Staleness badges, archiving and automatic deletion of old content.

### 4.6 Issues

**Description:** Issues belong to projects and are built for speed. A new issue appears the moment it is created, and the server assigns its key a moment later. Opening an issue replaces the list or board with a full-screen view of that issue. Back (a button or a shortcut) returns to where the user came from, one level at a time when moving through sub-issues; there is no breadcrumb trail. The main area follows Linear: title, description, sub-issues, links, then comments and activity. A Jira-style sidebar holds the attributes: type, status, assignee, priority, labels, due date and parent. Sub-issues nest to any depth. Issues link to pages and to other issues, and links between issues are typed. Each project defines its own statuses, issue types and labels. Lists and boards can be filtered, sorted and grouped by any attribute. Realizes UJ-1 and UJ-2.

#### FR-39: Instant issue creation
A user can create an issue from a project's list or board, from Cmd-K, or with a keyboard shortcut, entering only a title.

**Consequences (testable):**
- The new issue appears in the list or board immediately, without waiting for the server.
- The server assigns the issue key (`PREFIX-N`) and the issue shows it once the server confirms.
- Creating an issue twice with the same client-generated id produces one issue.

#### FR-40: Full-screen issue view
A user can open an issue, which replaces the list or board with that issue's full-screen view. Back, as a button or a shortcut, returns to the previous view.

**Consequences (testable):**
- Opening a sub-issue from an issue and then pressing Back returns to the parent issue, one level per press.
- The issue view has its own URL, which can be opened directly and shared.
- Returning from an issue restores the list or board exactly as it was: scroll position, filters and grouping.
- Built (BEN-45, FEN-68): the list or board's filters, sort and grouping live in the address and are remembered per project, so Back returns to the same view, scrolled to and focused on the issue; J/K step through that view's order. An issue opened from its own URL goes Back to the project's remembered view.
- J and K step to the next and previous issue in the current filtered list without returning to it.

#### FR-41: Issue attributes
An issue has a type, a status, at most one assignee, a priority (Urgent, High, Medium, Low or None), zero or more labels, an optional due date (date only), and an optional parent issue. All of these are edited inline in the sidebar.

**Consequences (testable):**
- Only members of the project can be assignees.
- Labels are chosen from the project's label set; users cannot type new labels on an issue.
- On an open or selected issue, single-key shortcuts set the assignee, labels and priority.
- Built (BEN-40..42, FEN-60..63): assignee, labels and due date are field commands (last write wins), versioned and in activity like priority. Project members are the users holding a role on the organization, the project's workspace or the project; root never is, and a deactivated account can't be newly assigned but keeps its issues, marked, and the assignee filter finds them. A due date is a calendar date (YYYY-MM-DD) shown in UTC so it never shifts with the time zone; it is overdue before the viewer's today unless the issue is done. Labels are added and removed in one write. Keys: A, L and D on the open issue; A, L and P on a focused list row. Available in the API and MCP (`issue_set_assignee`, `issue_change_labels`, `issue_set_due_date`; `issue_list` lists the members and labels). The parent comes with sub-issues (FR-42).
- Built (BEN-108): an issue has at most one claim: who is working on it, where (such as a branch) and since when. A second claim is refused, naming the holder. A person can take over or clear any claim; an agent can take over only one whose holder hasn't written to the issue for 12 hours. A done status ends the claim. Available in the API and MCP (`issue_claim`, `issue_release`; `issue_list` filters by `claimed`).

#### FR-42: Sub-issues
A user can make an issue a sub-issue of another issue in the same project, nested to any depth.

**Consequences (testable):**
- Setting a parent that would create a cycle is refused.
- An issue lists its sub-issues with their status.
- Deleting an issue that has sub-issues asks whether to trash them too. Yes trashes the whole set as one unit. No makes the direct sub-issues standalone issues and trashes only the parent. For a non-Admin, Yes is offered only when they created every issue in the set [ASSUMPTION].
- Built (BEN-43, FEN-64, FEN-65): the parent is an issue field set with `issues.SetParent` (Editor), versioned and in activity; a parent in another project is refused (`parent_project`), and so is a cycle (`cycle`). `issues.CreateIssue` and `issue_create` / `issue_create_many` take a parent (key or id). The issue view lists the live sub-issues (status, key, title) in number order, adds one inline, and picks the parent from the project's issues, leaving out the issue and everything below it. Back from a sub-issue opened from its parent returns to the parent, one level per press. Move to trash (the issue's ⋯ menu, for an Admin or the Editor who created the issue) asks whether the sub-issues go too or stay as top-level issues. MCP: `issue_set_parent`; `issue_get` lists the parent and sub-issues; `issue_trash` takes `subIssues`.
- Built (FEN-108): the project list shows a sub-issue indented under its parent when both are in the same group, and otherwise as a row of its own that names the parent. Parents collapse and expand.

#### FR-43: Typed issue links
A user can link one issue to another with a type: blocks / is blocked by, duplicates / is duplicated by, or relates to [ASSUMPTION: link types]. Each link shows at both ends with the matching inverse type.
- Built (BEN-44, FEN-65): `links.LinkIssues` and `links.UnlinkIssues` need Editor on both issues and write activity on both. A self link is refused (`self`), and a second link of the same type between the same issues as `conflict` `link_taken`. Links to a trashed issue are hidden and return on restore. The issue view's Links section groups them by how they read from the issue; Link issue picks the relation, then the issue by key or title; × removes one. MCP: `issue_link`, `issue_unlink`; `issue_get` lists the links.

#### FR-44: Manage statuses
A project admin can create, rename, reorder and delete statuses, and must map each one to a status category (todo, active or done).

**Consequences (testable):**
- A status that still has issues cannot be deleted until its issues are moved to another status.
- The last status in the done category cannot be deleted.
- Built (BEN-24, FEN-42): the categories are backlog, unstarted, started and done; a project may have several done statuses, any of which closes an issue. Deleting a status that issues still use, trashed ones included, asks for the status they move to, and moves them in the same step; without one it is refused with their count (FEN-299). Issue types work the same way. Reordering applies within a category. Available in project settings, the API and MCP (`project_status_*`).

#### FR-45: Manage issue types and labels
A project admin can create, rename and delete the project's issue types and labels [ASSUMPTION: labels defined per project].

**Consequences (testable):**
- An issue type that still has issues cannot be deleted until its issues are moved to another type.
- Deleting a label removes it from every issue that carries it.
- Built (BEN-38, FEN-58): issue types can also be reordered. A label has a name, unique in the project with case ignored, and one of eight colours (Jade, Amber, Violet, Sky, Rose, Moss, Slate, Red) chosen at creation. Labels on issues came with BEN-41: deleting a label takes it off every issue. Available in project settings, the API and MCP (`project_type_*`, `project_label_*`). Each change writes an activity entry about the project.

#### FR-46: List and board views
A user can view a project's issues as a list or as a board. The board has one column per status by default, and dragging a card between columns changes its status.

- Built (BEN-45, FEN-66): a List/Board switch, remembered per project (List until one is chosen). The board has a column per value of the grouped field, in list order with counts; empty columns stay as drop targets. Dragging a card (mouse, or on touch after holding it until it lifts) or its "⋯" menu (button, Shift+F10, or a held card let go without moving) → Move to… writes the attribute; grouped by label, the source label is replaced by the target and the others kept. A refusal snaps the card back with its reason. Done shows the last 7 days and "Show all done". Phone: status tabs and one column at a time with page dots. Sorted by Manual, dragging a card within its column, or Move up / Move down in its menu, sets its place in the project's one shared order; a card dropped in another column keeps the place where it was dropped, and new issues go on top (FEN-107). Sorted by Manual, a list row has the same Move up / Move down in its "⋯" menu: a sub-issue moves among its siblings, and a top-level row past whole blocks (FEN-223).

#### FR-47: Filter, sort and group
A user can filter issues by status, type, assignee, priority, label and due date, and by text in the title. They can sort by any attribute, and group the list or board by status, type, assignee, priority or label.

**Consequences (testable):**
- Filters combine, and the results update as the user types.
- Built (BEN-45, FEN-67): the HTTP list and MCP `issue_list` take repeatable status, type, assignee (`none` for unassigned), priority, label (`none` for no label) and due (overdue, today, week, none, any) filters, OR within one and AND across; text matches the title case-insensitively. Sort by number, title, status, type, priority, assignee, due, created or updated, either way, ties newest first, or by the manual order (FEN-107); group by status, type, assignee, priority, label or none, with counts over the whole filtered set. Unknown values are refused with the valid ones. 1000 issues filter and sort in about 2 ms (NFR-6 benchmark).
- Moving a board card between groups updates the attribute the board is grouped by.

#### FR-48: Comments and activity
A user can add flat comments to an issue. The issue view shows comments and activity (system events such as status, assignee and attribute changes) in one timeline, oldest first. Entries made by agents are marked with their user and client label.

**Consequences (testable):**
- Built (BEN-46, FEN-69): comments are rich text (the editor's blocks, or Markdown through MCP `issue_comment_add`), up to 256 KiB, posted by an editor with Post or ⌘↵ (Ctrl+Enter). A comment bumps the issue's revision but makes no version. Its author (still an editor) or an issue admin moves it to the trash; nobody edits it. Right after trashing, its place in the issue view offers Undo; MCP `issue_comment_restore` (only what the agent's user trashed) and `issues.RestoreComment` bring it back, and `issues.PurgeComment` (signed-in users only) deletes it for good, both under the same rule. Trashed comments are not listed on the Trash screens, which list projects and workspaces. The timeline (HTTP `GET …/issues/{id}/timeline`, MCP `issue_timeline`) merges comments and the issue's activity events in pages of 50 (MCP `limit` up to 200), oldest first; the issue view reads it newest first (`?order=newest`), shows it oldest first and loads older entries with "Show older activity". Agent entries read "User (Client)" with an AGENT tag. Read-only users see the timeline without the composer.
- Built (BEN-110): an event records the old and new value of each changed field as it read then, returned by the API, `issue_timeline` and `activity_list`. A value that names an item the reader can't open, or that is gone, is marked as withheld. Events from before this have no values. A change of an issue's description also records how many acceptance criteria were ticked before and after.

**Out of Scope:**
- Comment threads, reactions and @mentions.

#### FR-49: Custom attributes *(Could)*
An organization or workspace admin can define custom attributes for issues. They apply to issues in every project beneath that level and appear in the sidebar. Projects cannot define their own.

**Consequences (testable):**
- Built (BEN-46, FEN-70): types text (up to 500 characters), number, select (1–50 options of up to 30 characters), date and user (a project member). An organization admin defines org attributes and a workspace admin workspace attributes in Settings, at most 20 applying to any project ("N of 20"); a name may not repeat among the attributes that apply (case-insensitive). Admins rename an attribute, change a select's options (values no longer offered are cleared) and delete it (its values go with it). Editors set values in the issue sidebar after Parent or with MCP `issue_set_attribute` (values as strings; a number as a plain decimal); a refused value keeps the old one and says why in place. Values are kept in issue versions and restored with them; a change shows in the timeline as "changed the {name}". MCP: `attribute_list`, `attribute_define`, `attribute_rename`, `attribute_set_options`, `attribute_delete`.

**Out of Scope:**
- Due times, reminders and notifications.
- Milestones and cycles.
- Recurring issues.

### 4.7 Today

**Description:** Today is each user's personal dashboard and their default starting screen. It lists open issues due today and open issues that are overdue, across every project in the current organization the user can access. Overdue issues come first. Today works on a phone as well as on desktop. Realizes UJ-1.

#### FR-50: Today list
A user can open Today and see their open issues that are due today or overdue. Today defaults to the current workspace. An "All workspaces" toggle widens it to every project in the current organization that they can access; the groups stay the same.

**Consequences (testable):**
- Only issues assigned to the user appear in the due list. In solo mode, a new issue is assigned to its creator by default, so it appears on Today.
- Overdue issues are listed first and marked overdue. Issues in a done-category status do not appear.
- From Today, a user can change an issue's status, open it, or create a new issue due today.
- **Built (BEN-109, FEN-319), on the screen, in the web API and in `issue_today`:** Today also has the issues that wait for a person (a switch per status, off until a project admin turns it on; shown to the assignee or, without one, to everyone who can edit the project), the claimed issues, and the pages and issues that someone else or an agent changed since the user last looked. An issue shows once, in the first group that fits.

#### FR-51: Today as the start screen
Today is the screen a signed-in user lands on, unless they have opened a deep link.

**Out of Scope:**
- Reminders, notifications, due times, and day-rollover review.

### 4.8 Search and Cmd-K

**Description:** Search covers the current organization: every workspace, page and issue in it that the user can access. A filter narrows it to particular workspaces or projects. Results appear as the user types, within the targets below. The Cmd-K palette is the keyboard front door for jumping to any page, issue, project or workspace, searching, creating items, and running commands. Nucleus is keyboard-first throughout. Realizes UJ-1.

#### FR-52: Search the organization
A user can search the pages and issues of the current organization, matching titles and full content (page text, issue descriptions) [ASSUMPTION: full text]. Results include only what the user can access.

**Consequences (testable):**
- Results never include items from another organization, or items the user cannot access.
- An issue can be found by its key (`PREFIX-N`).
- Results show item type (page or issue), location (workspace, project or folder) and the matching text.

#### FR-53: Search filters
A user can restrict a search to chosen workspaces or projects, and to pages or issues only.

- Built (BEN-51, FEN-78): one full-text index per organization file holds each page's and issue's title and the text of each block (page text, issue descriptions; not comments). Every word must match and the last one matches as the start of a word, so results follow typing. Title matches rank above text matches, and an issue key (`PREFIX-N`, any case) finds its issue first. Trashed items and pages of a workspace whose KB is off are left out. Each result has its kind, title, key, workspace, project or folder and the matching text with the words marked; at most 20 come back, only what the reader can open. HTTP `GET /api/v1/o/{orgId}/search?q=` with repeatable `workspace` and `project` and `kind=page|issue`; MCP `search` with the same filters. The Search screen (`/o/{org}/search`, Search in the rail) shows them as you type. In a big organization (10,000 pages, 50,000 issues) a search takes 57 ms at the median and 97 ms at p95 on a developer machine; a query matching more than 20,000 index rows ranks the best 300 title matches and the newest 2,000 text matches, unless a filter needs them all.

#### FR-54: Cmd-K palette *(Should)*
A user can open the palette with Cmd-K (Ctrl-K on other platforms) and, from the keyboard alone, jump to any item, search, create a page or an issue, and run commands such as switching workspace, toggling the content box, and opening settings.

- Built (FEN-79): ⌘K / Ctrl-K opens a modal combobox on every organization screen, the editor and fields included; the same keys close it. Titles and issue keys match at once from the client title index (an exact key first, then title starts, word starts, every word, anywhere), then full-text results from the search API follow, then a "Search for …" row that opens the Search screen, then the matching commands. A leading `>` lists commands only. Commands: New page (this workspace's Home), New issue (the open project's quick add, else the first project here the user can edit), Switch to each other workspace (those of other organizations once something is typed, FEN-295), Show or hide navigation, Show or hide side panel, Open settings (the most specific level the user can read, else Accessibility), Show shortcuts, and the bound actions of the open screen (Edit, Change status and the other attribute pickers, Next and Previous issue, Add an issue). Safe mode and Undo last action wait for those features. The title index is read when the palette opens (again once stale), refreshed by this tab's writes, and dropped when access is read again and has changed.

**Out of Scope:**
- Plugins or user-defined commands in the palette.

#### FR-55: Keyboard-first
Every frequent action has a keyboard shortcut, and a user can list all shortcuts from the palette or with `?`.

- Built (FEN-79): one command registry (`web/src/ui/commands`) lists every action with a shortcut or a palette entry; screens bind handlers to it while mounted, and key handling, the palette and the shortcut list all read it. The shortcut list is a dialog grouped by screen (Anywhere, Navigation, Issue list, Issue, Page and issue), opened from the palette's Show shortcuts.
- Built (BEN-52, FEN-80): `?` opens the shortcut list (Shift allowed; never while typing). The personal Single-key shortcuts switch (`single_key_shortcuts` in `user_settings`, on by default; read at `GET /api/v1/settings/single-key-shortcuts` and saved with `settings.SetSingleKeyShortcuts`, both refused to tokens and MCP) sits on the Accessibility page. Off, every character key (letters, `[`, `]`, `?`) does nothing; the arrows, ⌘ shortcuts and the palette stay, and the list marks the keys that are off.

**Feature-specific NFRs:**
- Search results appear within 100 ms of a keystroke for a typical organization, and within 500 ms for a big one (NFR-1 defines a big organization).

### 4.9 AI Access through MCP

**Description:** Nucleus's only AI surface is its MCP server. Agents call in; Nucleus never calls AI. A user creates a named access token in the web UI and gives it to an AI client: Claude (custom connectors), Claude Code, Cursor or Codex. The agent then acts as that user, with exactly that user's permissions. Agents can do everything a user does with content: read, create, update, link and trash folders, pages, issues and comments, in both the KB and projects. They cannot touch settings, members, roles or the Non-AI tag, and they cannot remove the AI tag. Agents set the AI tag through MCP, and Editors and Admins set it through the web UI. Agents read pages as Markdown, whole or by section. They can find out what a folder holds and use the Skills folder's prompts. Writes are safe by construction. Every content write records the revision it was based on, and a stale content write is rejected along with the latest content. Edits can target a single section. Every agent write creates an attributed version, labelled, for example, "Vipin (Claude Code)". Agents can move items to the trash, restore what their user trashed, and never delete permanently. Pages under the Non-AI tag cannot be changed by agents. Realizes UJ-2.

#### FR-56: Access tokens
A user can create a named access token in the web UI, see it once at creation, list their tokens with when each was last used, and revoke any of them.

**Consequences (testable):**
- The server stores only a hash of each token.
- A revoked token, or a token of a deactivated user, is rejected on its next request.
- A token carries exactly its user's permissions, and changes to those permissions apply on the next request.

#### FR-57: MCP server
Nucleus serves MCP over streamable HTTP, authenticated by an access token sent as a bearer header. It works with Claude custom connectors, Claude Code, Cursor and Codex.

**Consequences (testable):**
- A request without a valid token is rejected and reveals nothing about the instance's content.
- A token is accepted only in the Authorization header. A token sent in a URL is refused, so tokens never end up in logs or history.

#### FR-58: KB tools
An agent can list a folder's contents, including each folder's declared purpose (FR-35). It can read a page whole or a single section by heading, or read a whole folder of pages in one call. It can search, create folders and pages, update pages, upload images and attachments into pages (FR-25, FR-27), move items, link pages to pages and issues, move items to the trash, and restore those its user trashed.

**Consequences (testable):**
- Pages are read and written as canonical Markdown (FR-29).
- Reading one section returns only that section and the page revision it came from.

#### FR-59: Issue tools
An agent can list, filter and search issues; read an issue with its comments, activity and links; and create issues and sub-issues, one at a time or up to 100 in one atomic call. It can update any attribute, add comments, create typed links to issues and to pages, move issues to the trash, and restore those its user trashed. It can also read a project's statuses, issue types and labels.

**Consequences (testable):**
- Issues created by an agent get server-assigned keys, which are returned to the agent.
- Setting a status, type or label that does not exist in the project is refused with the list of valid values.

#### FR-60: Stale-write protection
Every agent content write (page content, issue description, section edit) names the revision it was based on. A content write based on an outdated revision is rejected, and the response includes the latest content. Attribute writes are never rejected as stale; the last write to each field wins, and constraints still apply.

#### FR-61: Section edits
An agent can replace, insert or delete one section of a page (identified by its heading) without sending the whole page.

#### FR-62: AI tag rules for agents
Agents can see whether a page or folder carries the AI or Non-AI tag.

**Consequences (testable):**
- Every agent write to a page under the Non-AI tag is refused, including create, update, move, trash, restore and setting the AI tag.
- Moving any item into or out of a Non-AI folder is refused.
- Linking an issue or page to a Non-AI page is allowed, since it does not change that page's content [ASSUMPTION].
- The only MCP tag tool sets the AI tag. No MCP tool removes the AI tag or touches the Non-AI tag.

#### FR-63: Attributed, reversible agent writes
Every agent write creates a version of the item it changes, including changes to issue attributes, labelled with the user and the client, for example "Vipin (Claude Code)". The client name comes from the client's self-reported name, read on every call, or the token's name when the client gives none [ASSUMPTION]. A user can revert any agent write in one action (§4.10).

#### FR-64: Trash and restore, never delete
An agent can trash whatever its user may trash in the web UI, under the same rules (FR-10). It can restore only pages, folders, issues and comments that its user trashed, even when the user is an Admin. It cannot delete anything permanently, and it cannot trash or restore projects, workspaces or organizations.

**Consequences (testable):**
- An Editor's agent trashes items the Editor created, and is refused on anyone else's, including a folder or a set of sub-issues that holds one.
- What the user trashed in the web UI counts as theirs to restore; what someone else trashed does not.
- Each trash and restore is an activity entry labelled with the user and the client.
- Built (BEN-29): MCP `trash_list` and `trash_restore`, beside `kb_trash_page`, `kb_trash_folder` and `issue_trash`; comments use `issue_comment_restore`.

#### FR-65: Skills
Agents can list and use the pages of the Skills folder (FR-37) as prompts.

**Out of Scope:**
- ChatGPT, and any client that requires OAuth. An OAuth 2.1 flow is a later addition (see addendum A1).
- Read-only or workspace-scoped tokens.
- An agent inbox for unsorted items.
- Settings, member and role changes, Non-AI tag changes and AI-tag removal, through MCP.
- Any AI inside Nucleus, or Nucleus calling AI.

**Notes:**
- `[NOTE FOR PM]` Client names are self-reported by the AI client and are not verified. Treat them as labels, not proof. The token identifies the user.

### 4.10 History and Safety

**Description:** Every change can be undone. Edits save continuously, so nothing is lost. A user creates a version of a page or issue by clicking Save. When an agent or another user changes something a user has open, the user's browser says so and offers a reload, and keeps the user's unsaved edits as a version. Every agent write creates a version. A user can open the history, view any version, and restore it. In v1, versions are kept for 3 days. Deleted items go to the trash and can be restored; deleting a folder trashes its whole subtree as one unit. Permanent deletion happens only in the web UI. Workspace activity lists every create, update and delete of pages and issues by users and agents, filterable on every attribute, with a way to open any item or revert it. An audit log records security events. Realizes UJ-2.

#### FR-66: Save, versions and changed items
A user's edits are saved continuously, and each save advances the item's revision. A user creates a version by clicking Save or pressing its shortcut. Every agent write creates a version (FR-63).

**Consequences (testable):**
- Closing the tab without clicking Save loses no content, but creates no version.
- When an agent or another user changes a page or issue that a user has open, the user's browser shows a notice that it has changed and offers a reload. The changed content does not appear until the user reloads.
- From that notice until the reload, the user's autosave never overwrites the newer content. Any edits the user made are kept as a version before the reload, so nothing is lost.
- Each version records its author label (user, or user and client), its time and its content.

#### FR-67: History and restore
A user can open a page's or issue's history, view any retained version, and restore it. Restoring creates a new version, so the restore itself can be undone.

#### FR-68: Version retention
Versions older than the retention period are removed. The current content is never removed. The period is an instance setting, 3 days by default in v1 [ASSUMPTION: setting].

**Notes:**
- Retention stays 3 days through v1 (resolves Open Question 5). An agent mistake found on day 4 can no longer be reverted from history; only the trash (for deletions) and backups (FR-83) remain.

#### FR-69: Trash
A workspace admin can view the workspace's trash, restore any item to its original location, and delete items permanently (web UI only). An organization admin does the same with the organization's trash (deleted workspaces), and root with the instance trash (deleted organizations). A trashed folder comes back with its whole subtree.

**Consequences (testable):**
- If an item's original folder no longer exists, it is restored to Home.
- Items in the trash do not expire [ASSUMPTION].
- Items in the trash do not appear in the tree, in search or on Today.

#### FR-70: Workspace activity
A user can open a workspace's activity feed: every create, update and delete of pages and issues, newest first. It can be filtered by actor, client, action, item type, project or folder, and time range.

**Consequences (testable):**
- From any entry, a user can open the item and revert it to a specific version from its history.
- Agent entries show the user and client label, for example "Vipin (Claude Code)".
- The feed shows only items the viewer can access.

#### FR-71: Audit log
Root can view an audit log of security events: sign-ins, failed sign-ins, token creation and revocation, role grants and revocations, root access to organizations (FR-12), and permanent deletions.

### 4.11 Themes and Branding

**Description:** Theming follows the settings cascade. The instance sets the default theme, and an organization, workspace or project can set its own. A level that sets none inherits, and a parent can lock its theme so children cannot change it. Every theme has a light and a dark variant, and each user chooses light, dark or system for themselves. A theme sets colors, font, density, corner radius, a cover image and a background image. Organizations and workspaces carry their own name and logo, and a project can have a logo if its parent allows it. Customization is safe. A user can start from a preset, preview before applying, see a warning when contrast is too low, and revert to the inherited theme in one action. Nucleus ships a curated set of presets. Every user has a safe-mode switch that shows Nucleus's built-in theme whatever has been set at any level. Fonts are self-hosted from a curated set, and nothing loads from an external CDN.

#### FR-72: Themes at every level
An admin can set a theme for their instance, organization, workspace or project, or leave it inherited, and can lock it for levels below (FR-17, FR-18).

#### FR-73: Theme settings
A theme sets colors, font (from a curated, self-hosted set, or the system font), density, corner radius, a cover image and a background image, each with a light and a dark variant where it applies.

**Consequences (testable):**
- No theme loads fonts, images or styles from an external host.
- Images are resized and compressed in the browser before upload.

#### FR-74: Branding
An admin can set a name and logo for an organization or workspace. A project can have a logo if its parent allows project logos.

**Consequences (testable):**
- The header shows the current workspace's or project's logo and accent, so users always know where they are.

#### FR-75: Safe customization
While editing a theme, an admin can start from one of Nucleus's curated presets, preview the change before applying it, and revert in one action, either to the inherited theme or to the instance default.

**Consequences (testable):**
- A color pair below WCAG AA contrast shows a warning before the theme is applied.

#### FR-76: Personal appearance
Each user can choose light, dark or system (following the device) for themselves.

#### FR-77: Safe mode
Each user can turn on safe mode, which shows Nucleus in its built-in theme whatever the instance, organization, workspace or project has set.

**Consequences (testable):**
- Safe mode can be reached from the keyboard and from the user menu even when a theme makes the interface hard to read.

### 4.12 Layout, Navigation and Mobile Web

**Description:** On desktop, a main box fills the window, inset by a small margin. Inside it, a content box holds the current workspace, project, issue or page. Global navigation sits in the main box outside the content box: settings, and switching organization, workspace or project. The KB tree sits in the floating rail. The content box can expand to hide the global area, using an arrow at its top left or a keyboard toggle. On small screens the content box is always expanded with no margin, and navigation becomes a drawer or a slim rail. Everything Nucleus does works on a phone through the mobile web, and Nucleus installs as a PWA. The login page follows the current light or dark appearance.

#### FR-78: Main box and content box
On desktop, a user sees the main box with global navigation and the content box holding the current item. The KB tree sits in the floating rail (FR-31).

#### FR-79: Expand and contract
A user can expand the content box to hide the global area, and contract it again, with the arrow at its top left or with a keyboard shortcut.

#### FR-80: Small screens
On small screens, the content box fills the screen with no margin, and global navigation opens as a drawer or slim rail.

#### FR-81: Full mobile web
Every web-UI feature in §4 (everything except the binary itself, FR-1 and FR-2, and command-line restore, FR-84) works in a mobile browser. A user can install Nucleus on a phone's home screen as a PWA.

**Consequences (testable):**
- Every web-UI FR in §4 has an acceptance check on a phone-sized viewport with touch input.

#### FR-82: Login page
The login page asks for a username and password. It has light and dark appearances. It offers no account creation and no email sign-in, and its copy suits a single owner as well as a team. It carries the brand tone of §1.1 (working line: "Your work has a home"). The visual direction from the brainstorm is in addendum A4.

### 4.13 Backup and Restore

**Description:** Root can request a consistent backup of the whole instance while Nucleus is serving. The default destination is a directory on the host. Root can explicitly select an S3-compatible destination for a backup. Restore returns the whole instance to the state of the chosen backup.

#### FR-83: On-request backups
Nucleus writes a consistent backup of the entire instance (data and uploaded files) in a documented format. Backups run on request. The operator manages retention.

**Consequences (testable):**
- A backup taken while users and agents are writing restores to a consistent state.
- The command or root's Backup settings show completion or failure.
- A backup holds each page that isn't in the trash as a Markdown file, in the folders of Nucleus, that opens without Nucleus. Its images and files link to the files stored in the backup. Restoring uses the database copy.
- Root can save an S3-compatible endpoint and credentials in Instance settings, then select S3 for a backup. Local remains the default.

#### FR-84: Full restore
Root can restore the whole instance from a chosen backup with a command of the binary, which works even when the web UI does not.

**Consequences (testable):**
- After a restore, the instance matches the backup's users, permissions, pages, issues, versions and uploaded files.
- A set stored in S3 can be downloaded and restored using the same procedure as a local set.

**Out of scope:**
- Scheduled backups, automatic retention and restoring individual items or organizations.

## 5. Cross-Cutting Non-Functional Requirements

**Footprint and scale**
- **NFR-1:** Nucleus meets every target in this section on a host with 1 CPU and 1 GB RAM, holding a big organization (about 10,000 pages and 50,000 issues) and serving up to 50 users. 1 GB is the floor, not a ceiling.
- **NFR-2:** An instance supports up to 100 users, with about 10 users and their agents active at the same time [ASSUMPTION].
- **NFR-3:** The core runs with no external services (FR-1).

**Speed**
- **NFR-4:** Search results appear within 100 ms of a keystroke in a typical organization, and within 500 ms in a big one.
- **NFR-5:** On a 10,000-word page, each keystroke appears within one frame (about 16 ms) on a mid-range laptop [ASSUMPTION].
- **NFR-6:** Every user-facing operation (opening Nucleus, switching pages, opening an issue, dragging on the board, creating, saving, filtering and the rest) targets under 100 ms from input to visible result. Any operation measured above 100 ms on the Oracle VM (1 CPU / 1 GB) is listed in a latency exceptions register, with its p50/p95 and conditions, for later optimization. The register does not block release. NFR-4 and NFR-5 keep their own targets (resolves Open Question 1).
- **NFR-7:** Changes made by other users and by agents appear without a reload within about 2 seconds. For an item the user has open, this is the FR-66 notice.

**Security**
- **NFR-8:** Nucleus serves only HTTPS, except plain HTTP on localhost when no DNS name is configured (FR-2). Access tokens are accepted only in the Authorization header, never in a URL. Passwords are stored with a memory-hard one-way hash, and access tokens are stored only as hashes.
- **NFR-9:** Sign-in attempts are rate-limited per username and per client. A browser that has signed in as the user before has its own limit, so an attacker who knows a username can't lock its user out of it; all other browsers share the username's limit. Accepted risk: during an attack, a sign-in from a new browser can still be locked out.
- **NFR-10:** An automated test matrix proves every role on every resource type, through the UI's API and through MCP, including that no data ever crosses organizations (FR-13).
- **NFR-11:** Security events are recorded in the audit log (FR-71).

**Reliability**
- **NFR-12:** A write the server has confirmed survives a crash or power loss.
- **NFR-13:** Every write is idempotent by client-generated id, so a retried request never creates duplicates.

**Compatibility and accessibility**
- **NFR-14:** Nucleus supports the current versions of Chrome, Safari, Firefox and Edge on desktop, plus Safari on iOS and Chrome on Android [ASSUMPTION].
- **NFR-15:** Nucleus is fully usable from the keyboard. The default themes meet WCAG AA contrast, and animation respects the OS reduce-motion preference.

**Experience quality**
- **NFR-16:** The five key screens (Today, board and list, issue detail, KB page with tree, settings) match their approved designs (§7.3), and the owner signs them off in review before release. The main work screen and the settings screen are held to the bar of Linear, Notion and Obsidian (§1.1).

## 6. Non-Goals (Explicit)

- Nucleus is not a hosted SaaS. Its owners run it on their own host.
- Nucleus contains no AI and never calls AI. Agents call in through MCP.
- No real-time co-editing of the same page, and no offline use.
- No sharing across organizations, ever.
- No automatic deletion of content: no staleness badges, archive or expiry of trash.
- No import or export features. Agents bring existing Markdown in through MCP.
- No notifications, reminders or scheduled or recurring issues.
- No anti-clutter mechanics in v1: no cap on Today, no automatic fading of done items, no day-rollover review.

## 7. MVP Scope

### 7.1 In Scope (v1)

Points are rough relative sizes from the intent document, not estimates. Its 127-point cap is not binding, and going over it is allowed (resolves Open Question 2).

| Priority | Area | Points (intent) | Changes in this PRD |
|---|---|---|---|
| Must | Install, root and users (4.1, 4.2) | 8 | |
| Must | Permissions (4.2) | 10 | Simplified: three roles (Admin, Editor, Read-only), whole-resource grants |
| Must | Hierarchy and settings cascade (4.3) | 8 | Added: issue-type templates, container trash and permanent delete |
| Must | Editor and spec blocks (4.4) | 20 | Added: smooth caret, image upload, video links, attachments, formatted paste |
| Must | KB tree and backlinks (4.5) | 8 | Added: issue backlinks, folder purpose, user templates, AI tag banner. Removed: built-in templates |
| Must | Issues: list, board, sidebar (4.6) | 14 | Added: issue types, admin-defined labels, unlimited sub-issues, typed links, full filtering, J/K and single-key shortcuts |
| Must | MCP and access tokens (4.9) | 6 | Added: section reads, folder reads, bulk create, uploads, client attribution. Removed: inbox |
| Must | Versions, trash, AI and Non-AI tags (4.5, 4.9, 4.10) | 5 | Added: workspace activity feed, audit log view, changed-item notice, container trash levels |
| Must | Search (4.8) | 8 | Added: workspace and project filters |
| Must | Backup (4.13) | 3 | Local by default with optional S3-compatible storage |
| Must | Today (4.7) | 3 | |
| Must | Mobile web for every feature (4.12) | — | New: full parity was not priced in the intent |
| Should | Cmd-K (4.8) | 6 | The brainstorm called it essential; consider promoting it to Must when re-pricing |
| Should | Themes, branding and presets (4.11) | 10 | Added: light and dark per theme, personal appearance |
| Should | Comments and activity (4.6) | 4 | |
| Should | Solo mode (4.1) | 2 | |
| Could | Custom attributes (4.6) | 6 | Changed: defined at organization and workspace level only |
| Could | Mermaid block (4.4) | 3 | In v1 by owner decision 2026-12-13 (FEN-85, BEN-55) |

This PRD adds more scope than it removes, most notably workspace activity, media uploads, full mobile parity and the Editor role. That is accepted.

### 7.2 Out of Scope for v1

- **ChatGPT and OAuth for agents.** ChatGPT requires OAuth 2.1 (addendum A1). Not in v1 (resolves Open Question 7).
- **Sharing projects across workspaces** within one organization. Planned for a later version.
- **Custom roles beyond Admin, Editor and Read-only, and folder- or page-level grants.**
- **Moving issues between projects.**
- **Scoped or read-only access tokens.**
- **Public pages for guests**, the OpenAPI viewer, milestones and cycles, PostgreSQL, offline editing and sync. All v2.
- **Built-in templates, project templates, staleness handling, the agent inbox, recurring issues, due times.**
- **Shareable theme files and organization-branded login URLs.**
- **A polished install and upgrade experience for outside self-hosters.** It must remain possible.

### 7.3 Delivery Gates

1. **Design before build.** DESIGN.md and EXPERIENCE.md exist, and mockups of the five key screens are approved before those screens are built: Today, board and list, issue detail, KB page with tree, and settings. The settings mockup is one reusable layout that works at every level of the cascade and shows inherited, overridden and locked values.
2. **First: the editor and the Markdown round trip** (FR-22 to FR-29). These are built as production code in v0's first stories, not as a throwaway spike, and the owner reviews them before v0 continues. They prove smooth typing and pass the golden round-trip corpus. Both "buttery typing" and "reliable agent writes" depend on them.
3. **v0: the dogfood slice.** A single-user (root) vertical slice of both the KB and issues:
   - install, root setup and sign-in, with no role-granting UI
   - folders and pages
   - a basic issue list, issue creation and statuses
   - links between issues and pages
   - basic version history, and rejection of agent content writes against an outdated revision
   - access tokens and MCP tools covering both
   - direct HTTPS as the last step, so v0 runs on the Oracle VM with a domain (development runs on localhost HTTP)

   Every story's tests also run at phone size, so layouts don't break, but the phone-specific frame comes later. From v0 on, Nucleus's own development is planned and tracked in Nucleus (SM-3).

   **After v0, in order:**
   1. Agent reliability: section edits, revert, activity.
   2. Multi-user and the three roles, including the permission matrix.
   3. The remaining Must features: Today, board, search, settings cascade, trash, audit, backup.
   4. The phone frame.
   5. Themes and branding.
   6. Polish and key-screen sign-off.
4. **First milestone: agents read and write pages reliably.** The round-trip corpus passes, stale-write protection and section edits work, and every agent write is versioned and revertible.
5. **v1 release rule.** v1 does not ship unless both the KB and the issues features are complete. Themes and polish come after v0.

## 8. Success Metrics

v1 is a personal tool first, so success is about adoption by its owner and by the owner's agents.

**Primary**
- **SM-1: Every to-do lives in Nucleus.** Within three months of v1, all of the owner's to-dos are issues in Nucleus, and none are kept in Apple Notes, Obsidian or elsewhere. Validates FR-39 to FR-51.
- **SM-2: Agents work through Nucleus.** The owner's AI agents create and read all planning documents (PRDs, specs, docs) and development issues in Nucleus, with no local Markdown planning files. Validates FR-29 and FR-56 to FR-65.

**Secondary**
- **SM-3: Nucleus builds Nucleus.** Nucleus's own development after v0 is planned and tracked in Nucleus. Validates UJ-2.

**Counter-metrics (do not optimize)**
- **SM-C1: Feature count.** A new feature never justifies missing a speed target in §5. Counterbalances SM-1 [ASSUMPTION].
- **SM-C2: Volume of agent writes.** More agent writes is not success in itself. A rising share of agent writes that the owner reverts signals a problem. Counterbalances SM-2 [ASSUMPTION].

## 9. Risks

- **Markdown round-trip fidelity** is the largest risk to reliable agent writes (FR-29). Mitigated by the golden round-trip corpus, built in the first spike.
- **Typing feel**, including the smooth caret, is the hardest part to get right, and the code is written by agents (FR-22, FR-23).
- **Permission bugs** could leak data to other users or to agents on a public host. Mitigated by the permission test matrix (NFR-10).
- **Prompt injection:** an agent holds its user's full permissions, and hostile page content could steer it into edits or deletions. Mitigated by versions, trash-only deletes, the Non-AI tag, and Non-AI and AI-tag removal being UI-only. This mitigation is weakened by the 3-day history (FR-68).
- **Host loss** destroys the data along with every backup when every copy is on the host (FR-83).
- **Review bandwidth:** agent-written code, and UI taste that agents may not reach, both depend on the owner having time to review.
- **Scope growth**, now that the budget is not binding (§7.1). The delivery gates (§7.3) still decide what ships first.
- **Clutter** from customizable statuses, types and labels. Revisit if it shows up in real use.
- **UI craft not reached.** The main work screen and the settings screen are the owner's top worry. Mitigated by design before build and owner sign-off (§7.3, NFR-16).
- **Migration from current tools.** Apple Notes has no good export, so moving out of it is manual. Obsidian notes are plain Markdown, and an agent can bring them in through MCP. This affects how soon SM-1 can be met.
- **Root's hidden membership** does not show in member lists. Mitigated by a permanent note in Settings while root access is on (FR-12).

## 10. Open Questions

1. ~~Latency targets~~ Resolved: under 100 ms by default, plus a latency exceptions register (NFR-6).
2. ~~Re-pricing the 127-point cap~~ Resolved: the budget is not binding (§7.1).
3. ~~The product name~~ Resolved: Nucleus (addendum A3). The domain, GitHub and trademark check is deferred.
4. ~~Editor role~~ Resolved: added (FR-10).
5. ~~Version retention~~ Resolved: 3 days through v1 (FR-68).
6. **Resolved:** V1 supports optional on-request S3-compatible backups configured by root in Instance settings. Local remains the default (FR-83).
7. ~~OAuth 2.1 for ChatGPT~~ Resolved: not in v1 (§7.2).
8. ~~Folder purpose mechanism~~ Resolved: a folder attribute (FR-35).
9. ~~Telling members that root can read their content~~ Resolved: a permanent note in Settings while root access is on (FR-12, owner decisions 2026-12-23 and 2026-12-25).

## 11. Assumptions Index

*None of these blocks UX or architecture. Each is deferred to the owner, to be confirmed when the downstream phase that uses it starts, or sooner if real use contradicts it.*

- §3 (Permission): grants only add access, and a lower level cannot remove inherited access.
- FR-9: users change their own passwords, and root and admins reset passwords for, and deactivate, users who hold a role within their scope.
- FR-10: a KB can be granted without its workspace's projects.
- FR-14: disabling a KB hides its content and keeps it.
- FR-16: the default statuses are Backlog, Todo, In-progress, Review and Done, and the default issue types are Task, Bug and Feature.
- FR-21: permanent deletion asks for a confirmation that names what will be lost.
- FR-21 / FR-69: nothing in the trash expires.
- FR-22: typing `/` opens an insert menu.
- FR-24: check lists are a block type.
- FR-27: the upload size limit is an instance setting with a default.
- FR-28: HTML pasted from web pages becomes formatted content.
- FR-32: two pages in the same folder cannot share a name.
- FR-36: any page can be marked as a template and used for new pages.
- FR-38: only an Admin removes the Non-AI tag.
- FR-43: the issue link types are blocks, duplicates and relates to, each with its inverse.
- FR-45: labels are defined per project.
- FR-52: search covers full content, not only titles.
- FR-62: linking to a Non-AI page is allowed for agents.
- FR-63: the client name is self-reported, falling back to the token name.
- FR-68: the retention period is an instance setting.
- NFR-2: about 10 users and their agents are active at the same time.
- NFR-5 / §4.4: each keystroke appears within about 16 ms on a 10,000-word page on a laptop, and imperceptibly on a mid-range phone.
- NFR-14: the browser support matrix.
- SM-C1 / SM-C2: the counter-metrics.
