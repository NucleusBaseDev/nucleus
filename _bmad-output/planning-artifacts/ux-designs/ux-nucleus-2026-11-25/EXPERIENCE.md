---
title: NUCLEUS — EXPERIENCE
name: NUCLEUS
status: final
created: 2026-11-25
updated: 2027-01-01
sources:
  - ../../prds/prd-nucleus-2026-11-24/prd.md
  - ../../prds/prd-nucleus-2026-11-24/addendum.md
  - ../../../brainstorming/brainstorm-selfhosted-lightweight-workspace-2026-11-22/brainstorm-intent.md
  - .memlog.md
---

# NUCLEUS — Experience Spine

> How NUCLEUS behaves. Visual identity, tokens and component visuals live in `DESIGN.md`; this file references them as brace-wrapped token paths such as `{colors.accent}`. Personas, FRs and scope live in the PRD and are cited, not restated. The app doesn't have every rule here yet: a rule followed by an issue key, such as (FEN-319), arrives with that issue, so its absence today is not a bug. Visual references: the approved v1 drawings `mockups/v1-screens.html` ([Owner decisions: v1 drawings](#owner-decisions-v1-drawings-2027-01-01)), and for what they don't show the older key screens `mockups/key-login.html`, `mockups/key-first-run.html`, `mockups/key-today.html`, `mockups/key-board.html`, `mockups/key-issue.html`, `mockups/key-kb-editor.html`, `mockups/key-settings.html`, and `mockups/dark-themes-v2.html` (dark presets). Precedence between spines and mocks, and the exploration history, are stated once in the `DESIGN.md` header.

## Foundation

- **Form factor:** responsive web with desktop-first craft, installable as a PWA with full phone parity (FR-81). No native app. Desktop is **airy** (Notion-like); phone is **compact** (Linear-like).
- **UI system:** fully custom component layer. Radix or shadcn/ui primitives may be used underneath for headless behavior (focus management, menus, popovers, dialogs, roving focus); all styling is token-driven so per-level themes can restyle everything (FR-72..77).
- **Visual reference:** `DESIGN.md` — light theme Nucleus Light (L1 Mist on Jade Precise), default dark theme Nucleus Dark (neutral surfaces, mint accent), plus six dark presets.
- **Browser tab** (FEN-290): the tab, history and bookmarks name what is open, the most specific part first, then the organization ("Nucleus" outside one): "FEN-290 Name browser tabs · Acme" for an issue, the page's or project's name, or the screen's name. It follows a rename, by anyone, and never names an item that can't be opened.
- **Language:** English only (`<html lang="en">`); dates and times formatted per browser locale and rendered in `<time datetime>` (Component Patterns → Dates and times).
- **Not in v1 (inherited, PRD §6):** offline use, notifications, real-time co-editing.
- **Stakes:** personal tool plus a small team of trusted peers; may widen later.

## Information Architecture

### Global frame (desktop)

The app frame is inset by `{spacing.frame-margin}`; **floating rail** on the left, **content box** on the right (FR-78). Every screen starts with one **top strip** in the content box: the title or path, and the actions (FEN-310, FEN-322). The content box can expand to hide the rail via the **navigation toggle** at the start of the strip, or `[` (FR-79). On an issue or page the **side panel toggle** at its end hides and restores the right column (`]`).

Rail, top to bottom (`mockups/v1-screens.html`; FEN-176 to FEN-178, FEN-295, FEN-298):

1. **Header:** mark + NUCLEUS wordmark, large and left-aligned on its own row. The lockup is a link named "Today" that opens Today of the current workspace from any screen (FEN-167); it looks the same as before.
2. **Context row:** the workspace tile, the organization name over the workspace name, and an up-and-down chevron; it opens the switcher, which lists the workspaces of the current organization (FEN-295). Organizations switch in the avatar menu.
3. **Nav rows:** Today (count) · Search (`Ctrl K` / `⌘K`) · Activity (with its panel button on hover or focus), each with its icon (FEN-177).
4. **Projects:** this workspace's projects with their open counts, under a "Projects" header that collapses the section and offers "+" for New project to workspace admins (FEN-176).
5. **Knowledge:** this workspace's KB tree (when the KB is enabled, FR-14), under a "Knowledge" header that collapses or expands the whole section. The tree stays in the rail, not the content box (PRD delta P2). Projects and Knowledge scroll together.
6. **Footer** (one row): **Settings**, which opens the settings area, then the **theme button** and the **user avatar**. The avatar opens the avatar menu: name and `@handle` (for example Vipin `@vipin`), organizations, Sign out. Trash and the audit log are in Settings (FEN-298). Root's no-organization rail has the same footer with the root avatar.

### Accounts and roles

Roles are as in the PRD glossary and FR-12. UX-specific: the owner works day to day as **`@vipin`** (Admin of Vipin's space), never as root; every rail avatar and avatar-menu header in the key screens is Vipin's. Only root-only surfaces (wizard, no-organization state, Settings › Users) are drawn signed in as root.

Hierarchy shown at any moment: one organization > one workspace > one project. Other workspaces live in the switcher and other organizations in the avatar menu; the rail lists all projects of the workspace.

### Phone frame

Content fills the screen, no margin (FR-80). **One header row** on every screen (FEN-330): Menu or Back, where you are, and its actions. Today, List, Board, Search, Activity and Settings show their title there; an issue or page keeps its large title below, which moves into the row when it scrolls away (FEN-293). **Bottom tab bar:** Today · Projects · **+** · Knowledge · Search. Nothing floats over the content.

**+** opens a small sheet and asks each time: **New issue** or **New page**. New issue starts in the project you are in, or else the last one you used, and you can change it. New page starts in the folder you are in, or else in the workspace's Home. The sheet offers only what you may create; if that is nothing, there is no +. Closing it returns focus to +. After adding, you see the new item or a message that leads to it. The + is on every screen that shows the tab bar, issues, pages and Settings included. The open keyboard hides the tab bar.

**Menu** opens the rail's content as a sheet from the left: the workspace switcher, Today, Search, Activity, Projects, Knowledge, then Settings, the theme button and the avatar, whose menu holds your organizations and Sign out. Every rail-only surface is reachable on phone through the tab bar or this menu (FR-81). Close returns focus to the button. Navigation moves focus into the destination. The current tab follows the active destination, including issue and knowledge-page detail routes. Opening Search keeps the current workspace in the frame and searches the organization by default. For a project route, the frame waits for the project’s workspace to resolve before offering navigation.

### Surface inventory

| Surface | Reached from | FRs | Journey | Visual ref |
|---|---|---|---|---|
| Login | Signed-out visit | FR-7, FR-82 | UJ-3 | `mockups/key-login.html` §1–3, §5–6 |
| Root setup | First start, before root exists | FR-3 | — (gap G1) | `mockups/key-first-run.html` §2–2b (thumbnails) |
| First-run wizard | After root setup | FR-5, FR-6 | — (gap G1) | `mockups/key-first-run.html` §1–3 |
| No organization yet | Wizard "Skip for now" | FR-4 | — (gap G1) | `mockups/key-first-run.html` §4–4b |
| No-access state | Sign-in with no roles | FR-8 | UJ-3 | DESIGN Feedback → Empty states (not rendered) |
| Today (current workspace; "All workspaces" widens to the org) | Default landing (FR-51); rail; tab bar | FR-50, FR-51 | UJ-1 | `mockups/v1-screens.html` Today |
| Project board | Rail Projects section; tab bar → Projects | FR-46, FR-47 | UJ-1, UJ-2 | `mockups/v1-screens.html` Board |
| Project list | Board/List switch | FR-46, FR-47, FR-42 | UJ-2 | `mockups/v1-screens.html` List |
| Issue view (full screen) | Any issue row/card; deep link | FR-40..43, FR-48, FR-66, FR-67 | UJ-1, UJ-2 | `mockups/v1-screens.html` Issue |
| Check screen (FEN-320) | An issue in a status that waits for a person; Today → Needs you | FR-40 | UJ-4 | `mockups/v1-screens.html` To check **Choices and Copy for agent** work as on every issue: the choices of all parts are marked together by **I’m done choosing**, over the panel, and the two titles in the panel and the phone’s folded titles have a heading’s copy button; there each part of the text has its own tab stop for the buttons. |
| KB page (editor, outline, backlinks) | KB tree; links; ⌘K | FR-22..30, FR-34, FR-36, FR-38 | UJ-1, UJ-2 | `mockups/v1-screens.html` Page, Choices; `mockups/key-kb-editor.html` §1–4 |
| KB tree | Rail → Knowledge; tab bar → Knowledge | FR-31..33, FR-35, FR-37, FR-38 | UJ-2 | `mockups/key-kb-editor.html` §1–2 (rail) |
| Command palette | `⌘K` / `Ctrl+K` anywhere | FR-54, FR-55, FR-39 | UJ-1 | DESIGN spine-only (D12) |
| Search | Rail → Search; tab bar → Search | FR-52, FR-53 | — (gap G2) | `mockups/v1-screens.html` Search |
| Workspace activity | Rail → Activity; phone menu | FR-70 | UJ-2 | `mockups/v1-screens.html` Activity |
| History (versions) | Page / issue "History" | FR-66, FR-67, FR-68 | UJ-2 (edge) | DESIGN spine-only (D12) |
| Changed-item notice | Open page/issue changed elsewhere | FR-66, NFR-7 | UJ-2 (edge) | DESIGN spine-only (D12) |
| Trash | Settings → Workspace → Trash | FR-20, FR-21, FR-69 | — (gap G3) | DESIGN spine-only (D12) |
| Settings (You · Workspace · Instance; FEN-298, FEN-311) | Rail footer → Settings; phone menu | FR-14..19, FR-44, FR-45, FR-72..77, FR-10, FR-56 | UJ-2 (token), UJ-3 (Members) | `mockups/v1-screens.html` Settings; `mockups/key-settings.html` §3–4b (theme editor) |
| Settings › Users (root) | Settings → Instance → Users; no-organization state → **Manage users** | FR-4, FR-8, FR-9, FR-12 | UJ-3 | `mockups/key-settings.html` §6 |
| Account admin for org/workspace/project admins | Not decided (E2) | FR-8, FR-9, FR-11 | UJ-3 | — |
| Avatar menu | Rail footer; phone menu | FR-7 | — | `mockups/v1-screens.html` Elements |
| Audit log | Settings → Instance → Audit log (root), also without an accessible organization | FR-71 | — (gap G3) | DESIGN Audit log |
| Settings › Backups (root) | Settings → Instance → Backups | FR-83 | On-request backup | — |
| Shortcut list | `?` or palette | FR-55 | — | DESIGN spine-only (D12) |

**Closure gaps** (owner chose UJ-1..UJ-3; UJ-4 follows from the v1 drawings): G1 (install and first run), G2 (search as a destination) and G3 (trash, audit log, backup status) have no landing journey. They are specified from FRs alone.

## Voice and Tone

Microcopy. Brand voice lives in `DESIGN.md` → Brand & Style. Calm, personal, short; suits one owner as well as a team (PRD §1.1). Copy marked *[DRAFT]* needs owner approval. Copy never assumes a pointer ("drag", "click", "hover") where a keyboard or touch user reads it.

| Do | Don't |
|---|---|
| "Thu 31 December. 2 due, 1 of them overdue" | "You have 5 tasks! 2 are OVERDUE!" |
| "No issues yet" / "Write the first one in the field above, or let an agent file it." | "No issues found." |
| "Nucleus Dev uses Comfortable." beside a changed value | "Overrides inherited value" |
| "Members stays hidden while you work solo. It appears once someone else joins Vipin's space." | "Feature unavailable" |
| "Safe mode ignores custom themes and images until you turn it off." | "Warning: safe mode enabled" |
| Agent actors as "Vipin (Claude Code)" | "AI", "Bot", "System" |
| Say "issue", "page", "folder", "workspace" exactly (PRD §3); status "In progress" is the PRD's "In-progress". Rail labels **Knowledge** and **Activity** are the UI names for the PRD's KB and Workspace activity | "task" for issues in general, "doc", "ticket", "space" (except the org's own name) |

**Drafted copy**

| Moment | Copy |
|---|---|
| Empty Today (approved 2027-01-01) | Title: **"All clear"**. Line: "Nothing is due and nothing needs you." |
| Today summary | "{Weekday} {date}. {n} due, {m} of them overdue", for example "Thu 31 December. 2 due, 1 of them overdue" (FEN-251). With nothing due "Nothing due", with nothing late "2 due", with only late ones "2 overdue". |
| Claim | "{Agent}, {time}", for example "Claude Code, 40 min"; quiet: "Quiet for 26 h". |
| Next step (FEN-323) | "Start" when work begins · "Move to {Status}" · **"Ready to check"** when the next status waits for a person, also when work would begin there · no button when the issue itself waits: "Accept" is in the action bar. |
| Check screen | "Accept" · "Send back" · "Accept moves it to Done". Send back: "What is missing?" / "Saved as a comment. The issue goes back to Todo." After accepting: "{KEY} accepted. This is the next one"; "{KEY} accepted" when none is left. After sending back: "{KEY} sent back to Todo". The statuses have the project's own names. Missing: "This issue has no Outcome and no acceptance criteria. The full description is below." |
| Choice lists | "{n} of {m} chosen" · "1 chosen, pick one" · "None chosen, pick one" · "I’m done choosing" with "Tells your agent that your choices are final." · then "You finished choosing {when}. Your agent can see it." (not saved yet: "Your agent sees it once it is saved."; someone else: "{name} finished choosing {when}.") · "{who} finished choosing {when}, but a choice has changed since." {when} as in Dates and times. |
| Copy for agent | "Copied for your agent" · refused by the browser: "Your browser didn’t allow copying. Copy this line yourself." |
| AI-tagged page banner | **"Only AI is expected to change this page."** (final). The right note: "Tagged by Vipin · last AI edit 2 min ago"; an agent is named with its client, "Tagged by Vipin (Claude Code)". With one fact only: "Tagged by Vipin", or "Last AI edit 2 min ago". |
| Reconnecting banner | "Reconnecting… Your changes are kept." *[DRAFT; depends on E10]* · on reconnect (announced only): "Connected". |
| Empty project, List and Board | "No issues yet" / "Write the first one in the field above, or let an agent file it." The phone has no field on the screen: "Write the first one with + below, or let an agent file it." Someone who can only read sees just "No issues yet". An empty board column shows only its name and 0. |
| Filtered to empty *[DRAFT]* | "No issues match these filters." Button "Clear filters". |
| No access yet *[DRAFT]* | "You don't have access to anything yet." / "Someone who runs this space can add you to an organization, workspace or project. It will show up here when they do." Plus Sign out. |
| Changed-item notice *[DRAFT]* | "This page changed. {Actor label} saved a newer version." Button "Reload". After reload: "Your edits were kept as version {n}." |
| Undo message | "{KEY} {what happened}", for example "FEN-260 moved to Review", "FEN-260 moved up in Todo, now position 2", "FEN-260 moved under FEN-1", "FEN-260 and 2 sub-issues moved to the trash" · "Undo" · Dismiss (×). After Undo (announced): "{Verb} undone" ("Move undone", "Move to trash undone"). Changed by someone else: "FEN-260 was changed in the meantime. Nothing was undone." Refused by the server: "Couldn’t undo the change to FEN-260. {Reason}". |
| Optimistic create failed *[DRAFT]* | "Couldn't save {title}." Button "Retry". |
| Move failed *[DRAFT]* | "Couldn't move {KEY}. {Reason}." (for example "You don't have access to Build.") |
| Link that leads nowhere | "There’s nothing to open here." / "This {issue/page/project/workspace/item} doesn’t exist, or you don’t have access to it." Buttons "Go to Today" and "Search". One text for both cases, so it gives nothing away (FEN-291). |
| Trashed item | "This {item} is in the trash." / "You can restore it from there." Button "Open trash", for whoever may restore it (a project's or workspace's opens the settings that hold it); anyone else gets the text above. |
| AA warning (theme) | "{Appearance} accent {hex} is {ratio}:1 on {surface}. Text needs 4.5:1 (AA)." Actions "Use {hex} for {Appearance} accent" · "Keep these colors anyway". |
| Theme preview footer | "Preview only" · "Discard" · "Apply to {level}" |
| First-run wizard *[DRAFT except Skip]* | Step 2 secondary action **"Skip for now"** (owner decision); helper "An organization holds your workspaces. You can rename it later, or skip and create one when you need it." Other step copy as rendered in `mockups/key-first-run.html` (E16). |
| Root setup errors *[DRAFT]* | "That setup token isn't valid. Check the server log for the current one." · "This setup token was already used." · "The passwords don't match." |
| Organization name errors *[DRAFT]* | "Give your organization a name." · "An organization with that name already exists." |
| No organization yet *[DRAFT]* [ASSUMPTION] | "No organization yet" / "Organizations hold your workspaces, projects and pages. Create one when you're ready." Button "Create organization". |
| Add user errors *[DRAFT]* | "That username is taken." |
| Deactivated account at sign-in | "This account is deactivated. Ask the person who runs this instance." |
| Version expired *[DRAFT]* | "Versions older than 3 days are removed. This one is no longer available." |
| Video upload refused (FR-26) | "Videos can't be uploaded. Paste a link instead." |
| Upload too large (FR-27) | "This file is over the {limit} upload limit." ({limit} in binary units: "25 MB") |
| Mermaid diagram (FR-30) | "Rendering diagram…" while it draws · "Diagram could not load." with "Retry" · "This diagram has an error." with the parser's message and "Edit source" (edit mode) · "Empty diagram" |
| Upload limit setting | "Upload limit" · "The largest file anyone can upload, in megabytes (1 to 1024). Applies to new uploads; files already stored stay." |
| Single-key shortcuts switch | "Single-key shortcuts" · on Settings → You → Accessibility (FEN-298), with the help "C, S, J, K and ? never fire while you type. Turn them off to use the palette (⌘K) for every action; ⌘ shortcuts stay on." |
| No results | Search: "Nothing found for “{text}”" / "Check the spelling, or search in any project." Palette *[DRAFT]*: "No matches." (it still lists commands below) |
| Empty feed / trash / history *[DRAFT]* | "Nothing has changed here yet." · "Trash is empty." · "No saved versions yet. `⌘S` saves one." |
| Empty KB *[DRAFT]* | "Home is empty", with New page / New folder. In the rail's Knowledge section (FEN-162): "Home is empty" over "Add a page or folder with + above." and a New page button for editors, "Pages and folders added to Home show up here." for readers; shown only once the tree has loaded and Home has no folder or page ("Loading…" before). |
| Login hero | Eyebrow "YOUR WORK HAS A HOME"; headline "PLAN IT / TRACK IT / KNOW IT"; hero subcopy kept or lightly rewritten (projects, issues and knowledge stay connected), worded for a solo owner as well as a team *[DRAFT]*. |
| Login card | Card heading: "Welcome back" [ASSUMPTION]. Subline: "Sign in to continue" (owner-approved). Button: "Sign in to Nucleus" (owner-approved). Heading and subline center-aligned; fields Username + Password. |
| Invalid credentials *[DRAFT]* | "That username and password don't match." |
| Rate limit *[DRAFT wording]* | "Too many attempts. Try again in {N} min." (under 60 s: "Try again in {N} seconds."); at zero: "You can sign in again." |

## Component Patterns

Behavioral rules. Visual specs live in `DESIGN.md` → Components under the same names. Every control's accessible name and state are in **Accessible names** below.

### Rail & navigation

| Component | Behavioral rules |
|---|---|
| Context row (FEN-176) | One row below the logo: the workspace tile, the organization name over the workspace name, an up-and-down chevron. A button named "Workspace: {workspace} in {organization}, switch workspace" that opens the switcher menu. |
| Switcher menu (FEN-176) | Opens below the context row with focus in a **Find a workspace** field that filters as you type (no match: "No workspace matches “{text}”"). Lists the workspaces of the **current organization**, the current one checked, and its field finds only those (FEN-295). The command palette still finds workspaces in other organizations. Below a separator, **New workspace** for organization admins (FEN-55), hidden, not disabled, without the permission. Choosing a workspace opens its Today (`/o/{org}/w/{workspace}/today`), including when its knowledge base is off. ArrowDown moves from the field into the list, arrows move, Enter chooses (Enter in the field chooses the first match), Esc closes and returns focus to the row. **New workspace** (FEN-55) is a dialog with one Name field, checked as you type (empty, over 80 characters, or already a workspace here, case ignored), and help text saying the workspace has its own projects and knowledge base, which starts off unless the organization's settings turn it on; Create opens the new workspace. Workspace shortcuts `⌘⇧1`, `⌘⇧2`… (never `⌘1`, which belongs to the browser) [ASSUMPTION]. |
| Projects section (FEN-176) | Between the nav rows and Knowledge, headed like Knowledge: a chevron that collapses or expands it (remembered like Knowledge's) and, for workspace admins, "+" for **New project**, which previews the auto-assigned palette color and asks name + key prefix (FR-15). One row per project of this workspace with its open count, over the whole project and moved at once by every change (FEN-288); all projects are listed, and Projects and Knowledge scroll together in the rail [ASSUMPTION: ask the owner when a workspace has more than about ten projects]. The current project is marked (`aria-current="page"`). Choosing a project opens the view last used there in this browser, or List the first time. |
| Nav item (Today / Search / Activity) | Always visible, each with its icon (FEN-177); active state follows the current surface (`aria-current="page"`). Today's number, in the rail and the phone tab bar, counts due issues and Needs you only (FEN-319), updating as they change (its name reads "Today, {n} issues"). Search shows the palette's key cap, `Ctrl K` (`⌘K` on Mac). |
| Content box expand | The navigation toggle or `[` hides the rail. This browser remembers it: the rail stays hidden or shown on every screen and after a reload, and its width goes to the content (FEN-296) without losing the scroll position: a board that had less to scroll meanwhile returns to where it was. On a tablet the rail starts hidden and the wide-screen choice is kept separately (FEN-307). Spring animation (Motion); instant under reduce-motion. |
| Rail footer | One row: Settings, theme button, avatar; each with a 44px hit area (DESIGN `components.hit-area`). Focus order follows the visual order. **Settings** opens the settings area at the last place that fits where you are (FEN-298); there is no gear menu. Click / Enter / Space on the avatar opens the avatar menu; the avatar keeps its glow while the menu is open (FEN-178). |
| Theme button (rail footer) | Switches light/dark for the user (same setting as Appearance) (Light/Dark only; System is in Settings → You → Appearance). |
| Activity feed | Newest first by day, more on scroll (and a Show older button). One **Filter** button holds the filters for actor, client, action, item type, project, folder and time (FR-70); active ones show as chips that can be removed, and stay in the address (FEN-306). Changes by one person or agent to one item, one after another, are one row, "changed Build order 12 times", that opens to show each change. The grouping rule is the timeline's (less than 30 minutes apart). Each entry: avatar (spark badge for agents), actor label ("Vipin (Claude Code)"), what changed where the server knows it ("moved FEN-271 from In progress to To check"), the item (opens it; struck through when trashed), the time. An entry that wrote a version offers a quiet Revert icon at the end of its first line (44px hit area, accessible name and hover/focus tooltip **Revert…**): it opens the item with History showing that version as a diff, and the panel's Restore does the revert. An expired version says "Revert unavailable: this version is past the retention period"; without edit rights there is no Revert (FEN-49, FEN-50). |
| Activity panel | The rail's Activity row has a second button, "Open activity beside this screen", shown while the row is hovered or focus is inside it (or while the panel is open), and always reachable with Tab (FEN-177): the same feed as a non-modal panel over the right of the content box, so the screen stays as it is; Esc or Close closes it, "Open full page" goes to the Activity screen. On phones it is a full-height sheet, closed when an entry navigates. |
| Trash | In Settings → Workspace (FEN-298). Restore returns the item to its original location (or Home if gone); permanent delete is web-only with a confirmation that names what will be lost (FR-21, FR-69). Deleted containers are listed and restored in the Settings of the level above (FEN-59). |
| Phone tab bar & + | Below 600 CSS px, Projects stays current on issues and Knowledge on pages. Projects opens the current project, the last one opened in this workspace or the first visible project, in that order. With none, it opens the menu. Tapped while the projects still load, it waits for them (FEN-199). The **+** in the middle asks New issue or New page on every screen (Phone frame; FEN-330). The menu has the projects and the readable Knowledge tree on every workspace screen (FEN-92). |

### Today

| Component | Behavioral rules |
|---|---|
| Quick-add field (Today, board, list) | `C` focuses it [ASSUMPTION from mocks]. Enter creates the issue instantly (FR-39) with a pending key; on Today the issue is due today and assigned to the current user, in the project shown on the **Quick-add project chip**. Stays focused for the next entry; Esc leaves. The title obeys the Name fields limit. The phone has no field on the screen: + → New issue, `C` or New issue in the palette opens it in a dialog named "New issue in {project}", which stays for the next entry until Close, Esc or a tap outside, and returns focus to where it was (FEN-259). |
| Quick-add project chip (Today) | Sits inside the quick-add field and shows the project the next issue lands in; defaults to the **last-opened project of the workspace**. Click, or the keys in Focus management, opens the project picker (listbox). The picker lists the current workspace's projects (all workspaces, grouped, when All workspaces is on); the last-opened project is marked. The chosen project applies to the next `Enter` and the pending key uses its prefix; it stays chosen while the field keeps focus, then resets to the default [ASSUMPTION]. Phone: tap opens the picker as a bottom sheet [ASSUMPTION]. DESIGN `quick-add-project-chip`; `mockups/key-today.html` §6. |
| Today scope switch | Today opens scoped to the **current workspace**. The **"All workspaces"** switch widens it to every workspace in the current organization the user can see; the groups stay the same and the key shows the project. The scope resets on each visit. Phone: in the header's ⋯ menu. |
| Today group (FEN-319, BEN-109) | Up to four groups in a fixed order; an empty one doesn't show. An issue appears in one group only, the first that fits. **1. Due:** the user's issues due today or overdue. **2. Needs you:** issues in a status whose "Waits for a person" switch is on, with the reason ("To check") and since when; an assigned one shows for its assignee, an unassigned one for everyone who can edit the project. **3. Agents at work:** claimed issues, with who and for how long; after 12 hours without a change by its holder a claim is quiet, "Quiet for 26 h" (BEN-108). **4. Changed since you last looked:** issues and pages someone else or an agent changed, several changes to one item as one line. It restarts when Today is opened after more than 30 minutes away; a first visit shows the last 24 hours. The last visit is kept per user and workspace on the server, moves only when the user opens Today, and a reload keeps the group. Groups update while Today is open. Each shows its whole count (with "+" when there were too many changes to read them all) and at first a page of items; **Show more** brings the next page, and the focus goes to its first row. Headers collapse (click, or `←`/`→` on a focused header [ASSUMPTION: keys]) and start expanded on each visit. |
| Today row | The shared issue row (List row). Click / Enter opens the issue (full screen); an issue that waits for a person opens as the Check screen. Going back, in the browser, with `Esc` or with the phone's Back, returns to the same place: scope, folded groups, loaded rows, scrolling, and the focus on the row. Status changeable in place (FR-50). Overdue rows are pinned at the top of Due. Done-category issues leave Today; a footer line records "N done today · {KEY} {title}", the latest one (FEN-253) [ASSUMPTION: kept; not drawn]. |
| Watermark | Today only; decorative (hidden from assistive tech); never intercepts pointer events. |

### Board & list

| Component | Behavioral rules |
|---|---|
| Board card | Click / Enter opens the issue. Drag between columns changes status (or the grouped attribute, FR-47) with a drop line. A card has one extra line only when there is something to say; the first that applies wins (FEN-325): "Quiet for 26 h", which agent has the issue and for how long, how many acceptance criteria are done ("3 of 5 done"; only the boxes under Acceptance criteria count). It turns from working to quiet without a reload, and a screen reader reads it with the card, with who holds a quiet claim. Non-drag route: the card's "⋯" menu (button, `Shift+F10`, long-press on phone) → **Move to…** (status / attribute picker) and **Move up / Move down** within the column. Assignee shown as avatar; the name shows in a tooltip on hover and focus, and on long-press. Sub-issues appear as their own cards with a "↳ parent" hint. Done column shows the last 7 days + "Show all done" [ASSUMPTION: 7 days]. Built (FEN-66): on a touch screen, a card held still for 300 ms lifts; moved, it drags to a column or a status tab; let go without moving, it opens the "⋯" menu. Holding a dragged card near either end of the column tab strip scrolls it to reveal off-screen drop targets (FEN-109). A swipe that starts before the card lifts scrolls the page or moves one column. A refused move snaps back with its reason on the card. Grouped by label, moving replaces the card's source label with the target ("No label" removes it). Built (FEN-107): with the sort on **Manual**, dragging within a column moves the card to the drop line, and **Move up / Move down** move it past the card shown above or below; focus stays on the card and the result is announced ("Moved BLD-3 up in Todo. Now position 2."). The order is one per project, shared by everyone and live in other tabs; new issues go on top. A card dropped in another column lands at the drop line; dropped on a phone tab, a folded column or through Move to…, it keeps its place in the order. Under any other sort, dragging within a column does nothing, and Move up / Move down stay focusable with `aria-disabled` and the reason ("Sort by Manual first"; at an end, "First here" or "Last here"). Grouped by none, cards move only when sorted by Manual. Not yet built: the avatar tooltip (the name is in the card's accessible text), and the column "+" (FEN-261), which adds an issue in that status. Until a view is chosen the project opens as List. |
| Empty column (FEN-305) | A narrow strip with its name and 0. Click, Enter or Space opens it to full width, so an issue can be added there. It opens while a card is dragged and takes a dropped card, also through Move to…. With a filter on, only matching issues count; while more issues can be loaded, the count of the whole list decides. The focus stays on the button that opened it, now **Fold column**, with + next to it. An opened column stays open until you fold it or leave the board; folding it isn't remembered. A column folded by hand stays a strip when it empties and fills again, also during a drag, and still takes a dropped card. Undo of a drop makes the column a strip again. The phone's tabs still list every status, and choosing the tab of an empty one opens its column. The phone opens the board at the first column that is no strip. |
| Column + (FEN-261) | Every open column has **New issue in {Status}**. On the computer it puts the focus in the quick-add field, which shows the column as a pill; on the phone it opens the add sheet, titled "New issue in {Status}". Enter adds the issue to that column and the focus stays for the next one. The column stays chosen while the focus is in the field or something is typed there; `C`, and + in the tab bar, add to the project as before. The board scrolls to the new card; when the view's filters leave it out, a message says so. Grouped by something else, + sets that value: "New issue of type Bug", "for Ada", "with High priority", "with label Docs", and "without an assignee", "a priority" or "a label" for the last column. No + without grouping, for someone who left, on a strip, or for someone who can only read. |
| Fold column (FEN-179) | Activate **Fold column** in a grouped board header to shrink it in place over 160 ms (instant with reduced motion). The strip shows the name and the count and is a button named “Show Review, 1 issue”. Click, Enter or Space reopens it. Focus stays on the toggle and `aria-expanded` follows its state. Dropping a card there changes its grouped attribute and leaves the strip folded. Phone tabs follow the new column positions. |
| List groups (FEN-179) | Activate a group header to toggle its rows. Its count, like a board column's, covers the whole filtered list, also while more of it can be loaded (FEN-288). Done starts collapsed. Moving a row from its status menu opens the destination group so the result stays visible. Groups without issues don't show; one appears and goes away as issues enter and leave it, without moving the row you are on (FEN-305): the row with the focus keeps its place on the screen, else the first row in sight, as far as the page can scroll. At the top of the page without a focused row, what comes there shows. **Collapse all**, in the Group menu, folds every group. When all are folded the action becomes **Expand all**. The browser remembers list and board choices separately by person, project and grouped field. |
| List row | One row everywhere: Today, List, sub-issues, linked issues and search show status, key, title, type, labels, priority, due date and assignee, in this order (FEN-310). A place may leave parts out. Phone: the title has the full width and up to two lines, the rest is below it (FEN-326). A click or tap anywhere on the row but its controls, or Enter, opens the issue; with `⌘` / `Ctrl` in a new tab (FEN-279). The assignee shows as an initial ("Assigned to {name}" for screen readers); overdue rows take the Overdue treatment. On a focused row, `A`, `L` and `P` open that row's assignee, labels and priority picker beside the row; Esc returns focus to the row (FEN-63). When an issue appears under several labels, only the focused copy opens a picker and takes focus back. A confirmed assignee, label, priority or status change clears the refusal message on every copy of that issue. A sub-issue whose parent is in the same group is listed indented under it, at any depth, in the list's sort among its siblings; otherwise (parent in another group, filtered out or not loaded yet) it is a normal row with a "↳ parent" hint (FEN-108; owner, 2026-12-24). Filters, counts and grouping work on every issue: nesting never leaves one out. A parent has an arrow (or `→` / `←` on the focused row) that shows and hides its sub-issues: open at first, then remembered by this browser per person and project, whatever the grouping. A closed parent shows how many it hides, done of all ("0/2"), at every depth in that group. It stays closed under a filter, as a folded group does; the count shows that matching issues are inside. Closing a parent over the focused row moves focus to the parent; a row that changes parent or group keeps focus. Returning from a hidden sub-issue, or moving one there from its status menu, opens the parents above it. `J` / `K`, and the issue view opened from the list, follow the nested order, hidden sub-issues included in the issue view. Screen readers hear the level (`aria-level`) and "sub-issue of {KEY}". Reorder via the row's "⋯" menu (button at the end of the row, `Shift+F10` on the focused row, or a long press on a touch screen, which opens it when let go) → Move up / Move down. Built (FEN-223): with the sort on **Manual**, a sub-issue moves among its siblings under the same parent, and a top-level row moves past the whole block above or below it; either way its own sub-issues stay listed under it. A sub-issue shown without its parent counts as top-level. The result is announced ("Moved HSE-3 down under HSE-1. Now position 2.", or "… in Todo. …" for a top-level row), and focus stays on the row, in the same label group. At an end ("First here", "Last here") or under another sort ("Sort by Manual first") the actions stay focusable and say why they do nothing, as on a board card. Only the rows shown and loaded count, as on the board. Read-only users get no button and no menu. |
| Filter / sort / group | The "Filter" button opens a menu; filters combine and results update as you type (FR-47). Active filters show a count on the button and a "Clear" action. Leaving and returning restores filters, grouping and scroll (FR-40). Built (FEN-67): Filter (Status, Type, Assignee, Priority, Label, Due submenus of check items), a title text box (debounced), Sort and Group menus and the List/Board switch. Filter, Sort, Group and the switch sit in the top strip; the title text box is in the row below it, beside the new-issue field (FEN-322). The view is kept in the address and remembered per project. Group: status (default), type, assignee, priority, label or none. Sort **Manual** is the project's order by hand (Board card); it has no direction, so the menu leaves out Ascending and Descending (FEN-107). Phone (FEN-330): one button in the header switches between Board and List and is named for the view it opens; Filter opens a sheet with focus on its heading, holding the title text box and every filter's choices as check boxes; Sort, Group and Collapse all are in the ⋯ menu. Changes apply at once; Esc or Close returns focus to the button. An active title filter shows as a chip under the header ("Clear title filter: {text}"); clearing it or all filters puts focus on Filter. |
| Done foot / Show all done | "Show all done · N" expands the done column in place; focus stays on the link, which becomes "Show last 7 days". |
| Phone column tabs | Tabs with name and count jump to a status column (`role="tablist"`); swiping moves one column. |

### Issue view

| Component | Behavioral rules |
|---|---|
| Issue view | Replaces the list/board. Opens **read-only** (Component Patterns → Read and edit mode). There is no Back button on the computer: the path at the top leads to the project, and `Esc` returns one level (sub-issue → parent → list), as Back does in the phone's header row: a sub-issue opened from its parent's Sub-issues returns to the parent, one level per press; opened from Today, to Today (FEN-319); opened any other way, to the list. `J` / `K` step through the filtered list or board it came from, in the order shown there; position "5 of 42" shown. The text and the right column scroll on their own on wide screens (FEN-294). Back, in the browser or with `Esc` from a sub-issue, returns to the same place in the text, also on a page; opened any other way, an item starts at its top or at the linked heading. Both work at once in a project of any size, also from a direct link (BEN-107, FEN-287). An issue the view leaves out says "Not in this view", and `J` and `K` go to the view's first issue. Own URL (FR-40). |
| Header (top strip) | One header for issues and pages, on every width (FEN-310), **staying there while the item scrolls**: navigation toggle · path (issue: project / key; page: workspace / folder) · **Copy for agent** · then, at the right: previous, next and position (issue) · save state · `E` Edit · History · ⋯ (Save version, Move to trash) · side panel toggle. **When the large title scrolls away, the name appears after the path** and goes away again at the top; choosing it scrolls to the top (FEN-293). It follows a rename at once, never pushes the buttons away, and screen readers don't hear it twice: the name in the header is for the eye and the pointer, and the keyboard has `Home`. While a version is shown in place of the item, the name doesn't appear. A narrower box shortens the name first, then the path, which keeps its last folder; an issue key is never shortened. Focused and scrolled-to content stops below the row. Built (FEN-310): the path's project is a link; following it returns to the list as `Esc` does, with the focus on the row the issue was opened from. On Today, List, Board, Activity, Trash and the audit log the title in the strip is the screen's heading and takes the focus of a navigation; Search puts it in its field. A shortened title or path shows in full on hover. Nothing in the strip or the row below it moves while the screen loads. |
| Header row (phone) | One 56px line that stays at the top (FEN-330): Back · issue key or page folder, then the name once scrolled · Copy for agent · ⋯. The ⋯ menu holds Edit, Save version, History, previous and next issue [ASSUMPTION], On this page (pages, FEN-301) and, for who may, Move to trash…; a read-only role finds what it may use. The save state is a dot beside the key. While editing, Done stands in the line, and leaving edit mode puts the focus on the ⋯ button. |
| Copy for agent (FEN-324) | On every issue and page, and on each heading: copies one line that a person can read and an agent can look up through MCP. Issue: key, title and link. Page: name and link. Heading: page name, heading and a link to that section, which still works after a rename. A message confirms it. When the browser refuses the clipboard, the text is shown to copy by hand. The palette has the same action. Built: the lines are `FEN-260: Title (nucleus://issue/<id>)`, `Page name (nucleus://page/<id>)` and, for a heading, `Page name, section "Heading" (nucleus://page/<id>#<heading id>)`, or `FEN-260: Title, section "Heading" (nucleus://issue/<id>#<heading id>)` in a description: the key and ids that the MCP tools ask for. An agent finds the organization with `org_list`; where two have the same key, the id says which issue is meant. Who may only read can copy too. There is no button while the server doesn't have the item yet, and none on headings while editing or while a newer version holds back your edits. |
| Next step (FEN-323) | One button beside the status moves the issue to its next status in the project's order, with the words in Drafted copy. A done issue has none. An issue that waits for a person shows one Accept, not two. It shows only to who may change the status; after a click the message offers Undo. All statuses stay in the menu, and `S` opens it. Built: a double click or a key held down is one step; the focus stays on the button while its words change, and goes to the status when the button goes; an issue the server hasn't saved yet has none; hidden with the side panel on the computer, always there on the phone. |
| Check screen (FEN-320) | An issue in a status that waits for a person (To check) opens with **Outcome** and **Acceptance criteria** first, then the other sections (folded on the phone). The order changes only on screen; the description stays as written, and issues in other statuses look as usual. **Accept** and **Send back** stay reachable at the bottom while scrolling, for who may edit the issue. **Accept** moves it to Done and opens the next issue that waits for you. **Send back** asks what is missing (it can't be sent empty), saves it as a comment and moves the issue to Todo. Both can be undone. The header shows "1 of 2 to check". Without an Outcome or criteria it says what is missing and shows the full description. Built, with these rules. **Statuses:** Accept picks the project's first done status; Send back its first unstarted one that doesn't wait for a person, else the first backlog one, else the first open one. **Next:** the one after this in Needs you, else the first left. With none left it goes back to Today when the user came from there, and otherwise stays on the issue. **Position:** "1 of 2 to check" is the place in Needs you, and "1 left to check" shows on an issue that Accept opened; an issue that isn't in the user's Needs you shows its usual position. Previous and next still follow the list. **Sections** are top-level headings named Outcome and Acceptance criteria, at any level and in any case; of two with the same name the first with content is used, and the other stays below. Nothing is folded when a part is missing. **Editing** shows the description as written. **Newer description:** the changed-item notice as on every issue, and the panel changes with Reload; a new status shows at once. **Send back** stays on the issue. The comment is saved first: if that fails the issue isn't moved and the text stays. The text also survives Cancel. Undo moves the issue back and trashes the comment. The second press of a double click does nothing, so it never accepts the next issue. A comment being written when the issue comes to wait keeps its box: Accept and Send back take its place once it is posted or cleared. **Choices and Copy for agent** work as on every issue: the choices of all parts are marked together by **I’m done choosing**, over the panel, and the two titles in the panel and the phone’s folded titles have a heading’s copy button; there each part of the text has its own tab stop for the buttons. |
| Side panel | The right column of an issue (attributes or History) and of a page (outline and backlinks, or History). It scrolls on its own; when it fits, it doesn't scroll at all (FEN-294). Built: the wheel, touch pad, Page Down and the space bar scroll the part the pointer or the focus is in. At the end of the column the text doesn't go on; over a column that fits, the wheel scrolls the text. A column that scrolls is a tab stop, named "Right column". Its toggle ends the header, mirroring the navigation toggle. Whether it is hidden is **remembered by this browser** across pages, issues, `J` / `K` and reloads. Up to 1,024px wide it starts hidden and opens over the content (FEN-307). On the phone, attributes open from the issue's status row and ⋯ menu, the outline from ⋯, and backlinks follow the text. Asking for History while the panel is hidden shows both, and the panel is then remembered as shown. |
| Item meta line | Under the title of an issue or page: "Updated 40 min ago by {actor label}", then the created date and author where there is room; the full date and time, to the minute, in the tooltip (Dates and times) [ASSUMPTION: the created part isn't drawn]. Sub-issue and linked page counts follow when above zero (FEN-268). "Updated" is the server's last change to the item and refreshes when a save is confirmed. A value the server has not confirmed yet is left out. |
| Attribute sidebar | Order: Status with the next step, Priority, Assignee, Type, Claimed by, then Labels, Due date, Parent. Status, priority and assignee always show; other empty fields fold behind one line, "3 empty fields", which opens them ready to fill in, and their keys work while folded (FEN-328). **Claimed by** (BEN-108) shows the agent, how long, and whether it is quiet; who may edit the issue can clear or take over a claim. Moving to a done status clears it. Click or single-key shortcut opens an inline picker (FR-41). Labels only from the project set; assignees only project members (a role on the organization, the workspace or the project; never root or a deactivated account). An assignee whose account is deactivated stays, written "dana (deactivated)" here and in group and column names. On rows and cards the circle with the initial loses its colour; pointing at it shows that name, and screen readers hear it. A card can't be moved to their column (BEN-76). Parent picker refuses cycles (FR-42). The Assignee, Status, Type, Priority, Labels and Due date controls carry `aria-keyshortcuts` `A`, `S`, `T`, `P`, `L` and `D` when single-key shortcuts are on. The priority picker lists No priority, Urgent, High, Medium, Low (FEN-36). The assignee and labels pickers are popovers with a filter field (combobox and listbox): typing filters, ↑/↓ move, Enter chooses, Esc closes and focus returns to the control. The assignee picker lists Unassigned, then the members by name; the labels picker toggles each label and stays open. The due date picker holds a month (a chosen day is set at once; on the phone the phone's own date picker with Set), Today, Tomorrow and Clear (FEN-60..62). A refusal snaps the value back and shows its reason under the attributes ("That person isn’t a member of this project."). A due date shows written relatively near today ("Today", "Tomorrow", "Yesterday", "3 days ago"), else as the date; overdue takes the Overdue treatment. Phone: the status and next-step buttons are above the title; the other controls open from the ⋯ menu's sheet [ASSUMPTION]. Read-only roles see the values without pickers, and no empty fields. |
| Custom attributes | Built (FEN-70, FR-49): the attributes that apply to the project follow Parent in the sidebar labelled by name; empty ones fold with the other empty fields: text and number fields save on Enter or leaving the field, select, person (project members) and date save on choice; empty clears. A refused value goes back to the old one and its reason shows under the field ("Use a number.", "Choose one of its options."). Read-only roles see the values ("None" when unset). Settings → Statuses and types → "Issue attributes" [ASSUMPTION: place], at the organization or workspace level, with "N of 20": add (name, type, options for select), rename in place, edit a select's options (comma separated) and delete after a confirmation ("Every issue loses its value for it."). A workspace lists the organization's attributes it inherits. Non-admins see the list only. |
| Empty description | Who may edit sees "Add a description" in its place: a click, a tap, Enter or Space starts editing with the focus in the text (FEN-264). Read-only roles see no invitation and no gap. |
| Sub-issues & linked pages | In the main column under the description, never in the sidebar, in this order: **Sub-issues**, **Links**, **Linked pages**. A section shows only when it has something; what is empty is one line of add buttons, "+ Sub-issue", "+ Link issue", "+ Link page". Adding the first item opens its section without a jump, with focus in it (FEN-328). Read-only roles see no add buttons. Sub-issues lists the live sub-issues (the shared row) in number order with a done progress bar; "+ Sub-issue" opens an inline field: Enter creates one and keeps the field, Esc closes it. **Links** groups the issue's typed links by how they read from it (Blocks, Is blocked by, Duplicates, Is duplicated by, Relates to); "Link issue" opens a menu of those relations, then the issue picker (key or title); × removes a link; a refusal shows its reason in the section ("Those issues are already linked that way."). "+ Link page" links a page via a picker (FR-42, FR-43). |
| Parent | The last attribute. Its picker (filter field) lists "No parent", then the project's issues by key and title, leaving out the issue and everything below it; a cycle the server still refuses snaps back with "An issue can’t be the parent of itself or of an issue above it." |
| Move to trash | In the issue's ⋯ menu, for Admins, and for an Editor on an issue they created; the menu is absent for others. A dialog asks; with sub-issues it asks what happens to them: "Move them to the trash too" (offered only to an Admin, or to someone who created every one) or "Keep them as top-level issues". On success the project list opens and the message offers Undo (FEN-303); a refusal shows its reason in the dialog. |
| Timeline | Comments and activity in one stream, oldest first (FR-48). Agent entries carry the user + client label and a spark badge. Built (FEN-69): the Activity section under Linked pages opens at the newest 50 entries; "Show older activity" loads the 50 before. An event says what changed (FEN-327): "moved it from In progress to Review", "raised the priority from Medium to High", "renamed it from …". Changes one person or agent makes less than 30 minutes apart are one run and one line ("changed the status, priority and 3 criteria") that opens to show each; its time is the last change's. A comment, or someone else's change, starts a new line. Older entries without values keep "changed the status". Marking a page or issue as done choosing reads "finished choosing", and clearing the mark "reopened the choices" (BEN-111). A field change made anywhere joins the stream. A comment's author (or an issue admin) has "Trash comment"; its place then reads "Comment by {author} moved to the trash." with Undo until the timeline is next read. Read-only roles see the stream without the composer or Trash. The runs replace the phone's fold. |
| Comment composer | Flat comments only. `⌘↵` sends [ASSUMPTION from mock]. Stays at the bottom of the issue at every width, as drawn (phone: FEN-265; the other widths: FEN-294); on an issue to check, Accept and Send back take its place. While the title or description is edited it goes back to its place at the end, so it never covers the text being written. Focus and scroll targets stop above it. The field starts at 40px on the computer and 44px on the phone, grows with the text to about ten lines (less on short screens), then scrolls internally. It returns to one line when empty; the timeline stays in place. Built (FEN-69): the editor with its formatting, accessible name "Write a comment"; Post or ⌘↵ / Ctrl+Enter sends; the box clears at once and the comment shows at the end as "Posting…" until the server confirms; a refusal puts the text back with its reason ("This comment is too long to post."). While an upload or a Markdown paste in the box is still in flight, Post is disabled and ⌘↵ only announces "Wait until the upload or paste finishes, then post.", so nothing is left out of the comment. |

### Dates and times

One rule for the whole app (FEN-304), written in `web/src/ui/dates.ts` and drawn by `DateText`; `web/src/friendlyDates.test.ts` refuses any other way.

| Kind | In the text |
|---|---|
| Moment (when something happened), in the viewer's time zone | "just now" · "5 min ago" under an hour, also over midnight · "3 h ago" within today only · "Yesterday" · the weekday ("Fri") for 2 to 6 days ago · "12 Dec" · "12 Dec 2025" for another year. After a word: "Updated yesterday". |
| State that lasts (FEN-319), in the viewer's time zone | Since when: "since 9:40" today · "since yesterday" · "since Mon" for 2 to 6 days ago · "since 12 Dec". How long: "40 min" · "26 h" under two days · "3 days". |
| Calendar date (a due date, a date attribute), without a time zone, so it never shifts | "Today" · "Tomorrow" · the weekday for 2 to 6 days ahead · "Yesterday" · "2 days ago" up to 6 days · "12 Dec" · "12 Dec 2025" for another year. An overdue date counts its days however long ago it was. A past date never takes a weekday: "Fri" could mean the next one. |
| Record: the audit log and version history | The exact date and time, "12 Dec, 14:05:33", with the year when it is another one. A date compared between versions has its year: "31 Dec 2026". |

- The full date ("Saturday 12 December 2026 at 14:05"; a due date without a time) shows in a tooltip on hover, on keyboard focus and on a long press. A screen reader gets it after the short words.
- A date is not a tab stop in a list. In a row, link or button, it shows with the focus of that control; in an Activity or Trash row, with the focus of the item's link or Restore. The dates under a title and the day on Today are tab stops of their own. Access tokens, Users, the audit log, the issue's timeline and Activity's rows of trashed items have no control that stands for one date: there the keyboard has no tooltip, and the full date is for hover, a long press and screen readers.
- A long press on a date inside a link, button, row or card stays that control's own (the "⋯" menu, the drag). The tooltip stands clear of the control, and a press goes through it to what it covers.
- Texts change by themselves as time passes, at midnight and when the tab is looked at again. Overdue styling follows at midnight.

### Editor & blocks

| Component | Behavioral rules |
|---|---|
| Editor | See Editor section. |
| Floating formatting toolbar | Appears on text selection: Bold, Italic, Link, Code, Highlight, link to Issue. `Alt+F10` moves focus into it (ARIA toolbar; `←`/`→` between buttons; `Esc` returns to the text). Every button also has a shortcut (Interaction Primitives). Disappears when the selection collapses or on Esc. |
| Read and edit mode | Issue and page titles and bodies open **read-only**. The **Edit** button or `E` enters edit mode and moves focus to the body; the button becomes **Done** (phone: ⋯ → Edit). `Esc` (after any open menu, picker or popover has closed) or Done leaves edit mode, **saving the title and the body**, and puts focus on the Edit button (phone: ⋯). A page created just now opens in edit mode with its name selected. Opening another item, or reloading, starts read-only. In read mode: the title is not a text field; the toolbar, slash menu, pickers and block handles are absent; links, chips, toggle blocks, copy, status change, linked pages and History work; **task checkboxes stay tickable** and save like any edit. Checkboxes are locked in a version preview, during a restore and while the changed-item notice pauses saving. `⌘S` still saves a version. |
| Name fields | Page title, issue title, quick-add and the tree's rename field (new folder included) never hold more than 50 characters, counted as the server counts them (NFC code points, surrounding space ignored). Typing past the limit is refused; a paste inserts what fits without splitting a character. The attempt shows and announces "Names can be up to 50 characters." ("Titles …" for issues); the message clears when characters are removed. Leaving a field never discards a valid name. |
| Slash menu | `/` at an empty line or after a space opens the insert menu filtered as you type; ↑/↓ choose, Enter inserts, Esc closes (FR-22 [ASSUMPTION in PRD]). **Link to issue** (`/issue …`): the menu becomes an issue picker in place (scope: the current organization, all projects [ASSUMPTION]); open issues first, done issues last and struck; Enter inserts an inline issue chip (`mockups/key-kb-editor.html` §3–4). Edit mode only, as are the floating toolbar and block handles. |
| Link suggestions | Typing `[[` lists pages and `@` lists issues, at the caret, in pages, descriptions and comments. `@` counts at the start of a line or after a space, an opening bracket or a quote, so an email address does nothing; neither starts in code or from pasted text. The list narrows as you type, spaces included: an issue by key or title, a page by name or folder. A key or page name typed in full comes first, then items opened recently in this browser, then the usual picker order; the open page or issue is not counted as recent. Each page shows its folder path, each issue its status icon and words. ↑/↓ choose; Enter, Tab, a click or a tap inserts the same chip as the slash menu, and undo brings the typed text back. Esc closes the list, keeps the text and leaves edit mode alone. With no match the list hides and every key does its normal job; deleting back to a match shows it again. While titles load it says "Loading…" and Enter still makes a new line. Focus stays in the text; the list and the highlighted item are announced politely. It takes the side of the caret with room, above a phone's keyboard, as do the slash menu and pickers. Only ids of the last ten opened pages and issues per organization are kept in the browser, and signing out clears them. |
| Block handle | Only tables, images, code blocks, attachments and video embeds show a grip, on hover **and whenever the caret or focus is inside the block**; the grip is focusable, drags the block and opens a block menu (Move up / Move down / Delete). **Text blocks show no hover handle or hover block control**; they move with `Alt+↑/↓` (PRD delta P3). |
| Save status | Quiet in the header: a dot and "Saved". Phone: a dot whose words are for screen readers; offline, not saved and errors show their words and are announced. `⌘S`, or Save version in the ⋯ menu, creates a version (FR-66); the status briefly reads "Version {n} saved" [ASSUMPTION]. |
| Width toggle | Not built. Text stops at `{spacing.text-width}` whether the side columns are shown or not, in reading, editing, version previews and comparisons; tables, code, images, diagrams and HTML blocks may use the full width (FEN-329). |
| History panel | Lists retained versions with author label and exact time (Dates and times); select to preview; "Restore" creates a new version (FR-67). |
| Version comparison | A selected version opens on **Diff**; a **Diff / Preview** switch shows the version read-only instead. "Compare with" is a menu styled like every other (Current by default, or another version; older versions load on request). The diff is the **whole page as it normally reads**, Confluence style, not a box of lines: a count at the top (added, removed, formatted, changed, or "No differences."); removed words struck through and added words underlined, in place; every changed block marked in the margin; formatting-only changes dotted, their words ("Made bold") shown on hover and focus and read to screen readers; block settings named beside the block ("Ticked", "Heading level 2 to 3"); toggle blocks shown open. A link that points elsewhere names both addresses; chips show their targets' current names, struck or underlined. Added and removed text also says so to screen readers. A table whose rows and columns both changed is shown old, then new. The title's change is shown in the title, and the live title is hidden once the version is there. Status and folder changes are two chips with their icons, old then new, by **name** ("Unknown status" / "Unknown folder" when one no longer exists), never by id; the chips are not buttons. Color is never the only sign. |
| Code block | Language picker; "Copy" copies source; whitespace preserved exactly (FR-24). |
| Mermaid diagram | A code block with language **Mermaid** (`/` **Mermaid diagram**, or a ```` ```mermaid ```` fence typed or pasted) (FR-30). Read mode shows the diagram. In edit mode a new or empty block opens on **Source**; moving the caret into the block or editing its text shows the source, and **Diagram** redraws it from the current text. The diagram runs in a sandboxed frame with no access to the app; a broken source shows the error as plain text with **Edit source**, which puts the caret back in the source. The source is saved exactly as written, so agents read and write it as Markdown. History previews and diffs show the source only. |
| Table | Add, remove and reorder rows and columns (FR-24); row / column handles on hover and focus with Move up / Move down (left / right) in their menu. |
| Choice list (FEN-321, BEN-111) | A checklist has a kind: **to do** (the default), **choose any** or **choose one**; the `/` menu starts each kind, and turns the list with the caret into another. In a choice list ticked items stay readable and are marked as chosen; choose one has round marks and keeps one choice (`role="radiogroup"`, one Tab stop; the arrow keys move and choose, and Space on the choice clears it). Each list shows how many of its own items are chosen, beside the heading right above it or else above the list, updated at once and announced politely when a tick changed it. A nested list counts for itself. A comparison of two versions shows no counts. Ticking works without Edit. **I’m done choosing** at the top of the page marks the choices as finished: people and agents can do it, and the page shows who and when. A mark goes after the save of the ticks before it: when that save is refused, or someone else changed the page meanwhile, nothing is marked and the page says why. A later change makes the mark out of date, and the page says so and offers **I’m done choosing** again; with the marked choices back, the mark holds again. An agent sees the mark when it reads the page; Nucleus doesn't contact it. Read-only roles see the choices and the mark. |
| Check list, callout, toggle block | Check box toggles on click/Space. A **toggle block** expands/collapses its children on click, Enter or Space on its chevron (`aria-expanded`; spring per Motion, instant under reduce-motion). |
| Image, attachment, video embed | Image: while editing, a click selects, the handle moves and a button on the image opens it full size; while reading, a click, tap, `Enter` or `Space` on the image opens it (Image viewer). Caption editable. Attachment: Download opens the file. Video embed: link only (FR-26); plays in place. **Uploads** (edit mode): `/` **Image** and **File** open the file chooser; pasting or dropping files uploads them where they land. A PNG, JPEG, GIF, WebP or AVIF becomes an image block, anything else an attachment card. "Uploading {name}…" shows in place until stored (several files of one drop each land, in order). A file or converted paste that finishes after its editor closed or left edit mode is not added, and that is announced ("{name} wasn’t added: the editor closed before the upload finished."). A lone https image URL pasted on an empty line becomes an image (loaded with no referrer); an http one stays a link. Videos and files over the limit are refused before anything is sent. |
| Image viewer | Opens an uploaded or web image over the page, in pages, descriptions, comments and version previews, as large as the window allows; an image smaller than the window opens at its real size and is not enlarged. A click or tap on a larger one shows its real size with the clicked point kept in place, and the next click fits it again; the button "Show real size" / "Fit to window" does the same from the keyboard. At real size it moves by drag, wheel or trackpad, and the arrow keys, up to its edges. On touch, two fingers zoom (a small image too, up to four times its real size) and one moves. `Esc`, Close and a click beside the image close it; the page behind never scrolls. The description and a differing caption are shown under it and read out as the dialog's name and description; without either the name is "Image". Images from the web load without a referrer. |
| Inline link chip / Inline issue chip | Click opens the linked page/issue; links survive rename and move (FR-34). Hover previews are not in v1. **Issue chips** show the issue's live status icon; when the issue enters a done-category status the chip turns neutral and its **title is struck through** (key unstruck), updating live without editing the page; moving it out of done removes the strike. |

### Knowledge

| Component | Behavioral rules |
|---|---|
| KB tree | Lives in the floating rail (PRD delta P2). Folders first then pages, alphabetical, with numbers by value: "2 Plan" before "10 Release" (FR-31, BEN-103). Folder screens, the move dialog, the template and link pickers and the folder filter of Activity use the same order. **Several folders can be open at once**; every open folder shows an open-folder icon, closed folders a closed one. The open page is shown like the current nav row, with a soft fill and accent text, and the folder that contains it is marked only by its open-folder icon in the accent color; with no page open, no folder icon is accented. Clipped page names show their full value on hover and keyboard focus; their accessible name always contains the full value. Keyboard: Focus management (one tab stop, roving). Drag shows a drop line (FR-32); non-drag route: "⋯" (`Shift+F10`, long-press) → **Move to…** (folder picker). An open rail menu stays where it opened when other people’s changes move the rows (FEN-198). Spring-animated expand (Motion). The tree lines up with the "Knowledge" header as in the mockups (FEN-163): a root folder's chevron sits on the header's chevron, which sits on the nav items' icon column, so root folder and page glyphs sit **one step in from the header**; each further level indents by the same step, and folder and page glyphs share one column per level. **Templates (FR-36):** a page's "⋯" menu has a **Use as template** checkbox item (`menuitemcheckbox`); toggling it announces "{name} is now a template" or "{name} is no longer a template" and shows or hides the row's **Template** badge, whose text is part of the row's description. A folder's "⋯" → **New page**, and "+" → **New page** for Home, open a dialog "New page in {folder}" only when the workspace has templates (otherwise a blank page is created at once, as before): **Blank page** first (focused), then each template with its folder path, muted; arrows move between them; choosing one creates the page, named after the template (the next free name when taken), and opens it, showing the loader until the server's copy arrives; Escape or Cancel closes it and focus returns to the folder row (or "+"). With no templates it says "No templates in this workspace." A refused copy leaves the failed row with Retry and Discard, the page says it could not be loaded, and the refusal is announced ("That page is no longer a template.", "Templates can only be used in their own workspace."). The palette and the empty-Home buttons keep creating blank pages. **Home's purpose (FR-35):** shown under the Knowledge header as one muted line to everyone who reads the KB; editors get a "⋯" button for Home ("More actions for Home") with **Edit purpose…**, the folder purpose dialog, to set, edit or clear it. A refused change shows under the purpose line ("Couldn’t save the purpose of Home." with the reason, and Retry and Discard while it can be retried) and is announced. Read-only users see the badges and Home's purpose, but no template item, picker or Home menu. |
| Knowledge section (rail) | Its own group below the nav items, under a hairline (FEN-163). The "Knowledge" header collapses or expands the whole tree in the rail (spring; instant under reduce-motion). Whether collapse state persists is open (E18). |
| AI banner | Shown on every page whose effective tag is AI, inherited from a folder included, **in read mode and edit mode** (FR-38); it spans the top of the content box above the header (phone: below it). It folds away as the page scrolls, and a small AI mark stays in the header beside the name; choosing it shows the banner's text and actions. Screen readers hear the tag once (FEN-292): the banner stays in the page as a note, and the mark is a button, "About the AI tag", that appears without being announced. The note says who tagged the page, or the folder its tag comes from, and when an agent last wrote its content (not a rename, move or tag), with the full date on hover and focus (FEN-276). It comes with the page and follows changes as they happen, without being announced; what the activity can't tell is left out. It is informational; never blocks editing. Non-AI pages (not AI-tagged) show a lock badge in the tree; no banner [ASSUMPTION]. |
| Outline (FEN-301) | **On this page** at the top of the right column lists the page's headings, indented by level, with the one being read marked, on pages with three headings or more. Choosing one scrolls to it, below the header, and puts it in the address. Headings in a closed toggle open the toggle first. It follows edits at once; a long outline scrolls to keep the marked heading in view. On the phone and tablet the same list opens from the page's ⋯ menu. Built: the marked heading is the last one that has reached the top of the text, and before any has, the first; the last headings of a page, which can't get there, take turns as the scrolling ends, and a chosen one stays marked until you scroll. Each entry is a link to the section (`?heading=`), so Back returns to where you were and the browser can open or copy it. The focus goes to the heading, or the caret while editing, so a screen reader and the keys go on from there. To a screen reader it is a navigation region "On this page" with nested lists and the current one marked. It always matches the text shown: a change by someone else appears with the text, once the notice's Reload is chosen. ⋯ has it wherever the right column doesn't show it (hidden, showing History, or below the text). |
| Backlinks panel | Follows the outline in the right column (FEN-301). Lists pages and issues linking here; linked issues show key, title, status, due date; sortable by date (FR-34). "Links out" lists outbound links. Each list filters independently by All, Issues or Pages. Arrow keys change the selected radio. Each option counts all matching entries in that list, and the heading counts the visible entries. Keep the filter available when no entries match. Opening another page resets both filters to All. Issues in a done-category status stay listed in both lists, styled as in Inline issue chip. |

### Palette & search

| Component | Behavioral rules |
|---|---|
| Command palette | One mixed list of results and commands by default; typing `>` as the first character filters to commands only. Enter runs/opens the highlighted row; Esc closes. Create page / issue, switch workspace, toggle content box, open settings, safe mode, undo last action, show shortcuts are commands (FR-54). Built (FEN-79): opens on every organization screen, the editor and fields included (⌘K again closes it; it waits while a confirmation or sheet is open). Title and key matches from the title index come first, full-text results follow, then "Search for “…”" (opens Search with the query), then the commands; the screen's own actions (Edit, Change status and the other pickers, Next/Previous issue, Add an issue) are commands while that screen is open. **Undo last action** is there while the message offers Undo, and moves focus to it (FEN-303). A command runs once focus is back where the palette was opened; an item opens with focus on its heading. |
| Search | Results as you type (NFR-4); filters for workspace, project, pages/issues (FR-53); issue keys match directly (FR-52). Scope is the current organization. Built (FEN-78): `/o/{org}/search`, from Search in the rail (before Activity; on phone, in the tab bar and the menu). The field has focus on arrival; results follow typing after a 120 ms pause and the URL keeps the query and filters. Filters: Projects and Workspaces (filter pickers, several at once; the workspace filter isn't drawn, it stays [ASSUMPTION]) and a Type menu (Pages and issues · Pages · Issues), with Clear filters. Rows (FEN-310): an issue is the shared issue row with its real status, its project at the right and the line that matched, if one did; a page has a page icon, "Page", its title, folder and the line that matched, with the words marked. Phone: the filters are behind Filter in the header row. ↓ from the field moves into the results, ↑/↓ between them (↑ from the first returns to the field), Enter opens. The count ("3 results", "No matches.") is announced politely once results settle. Empty field: "Type to search titles and text."; a failure: "Search failed." with Retry. |

### Settings & account

| Component | Behavioral rules |
|---|---|
| Settings area (FEN-298, FEN-311) | One entry, **Settings**, opens one area with a side menu that stays while the content changes and marks the open entry. **You:** Password, Access tokens, Appearance, Accessibility. **Workspace:** General, Theme, Projects, Statuses and types, Members, Trash. **Instance:** Organizations, Users, Backups, Audit log. People see only the groups and entries they may use, and each screen checks access itself. Every setting that existed before is reachable here, and the palette finds each screen by name. Old addresses lead to the new ones. Leaving with unsaved changes asks first; going back returns to where you were. Phone: the menu is the first screen, and each entry opens its own with Back. |
| Settings level path | Opens scoped to the current context (where the user came from, for example project Build). The path Instance › Organization › Workspace › Project chooses the level; the open one is marked (`aria-current`). Instance opens at once. Every other step opens a menu to switch to another one; steps below the open level go deeper (FEN-271). The project menu lists every project the user can open, grouped by workspace with the path's own first. Only levels the user can open are offered; a step they can't open shows its name only. Another organization opens at its own level, or at the nearest level the user can see, with focus on the heading; otherwise focus stays on the step. |
| Setting row (FEN-286) | A tag on each row says where the value comes from. **Set here:** editable; when a level above also has a value, the help names it and **Reset** goes back to it (FR-19). **From {level}:** inherited; editing it makes it the level's own. **Locked by {level}:** read-only but focusable, with the locking level in its accessible description. **Lock for levels below** stays for admins, in the row's ⋯ menu [ASSUMPTION: not drawn]. Changes save as you make them, where they do today. |
| Statuses and types (FEN-299) | One compact row per status: handle, icon, name (edited in place), kind (Backlog, Not started, Started, Done), the **Waits for a person** switch and ⋯. Rows are dragged into order, also by touch and keyboard, and the new position is announced. Every change saves at once. Removing a status that has issues asks where they should go. Inherited lists look inherited. The switch is off until an admin turns it on (BEN-109), and a Done status has none; Today, its number and open issues follow at once, in every tab (built ahead of the rest of this entry); To check is the status it is meant for, not Review, which agents use for their own checks. Issue types and labels use the same rows. |
| Theme editor | Flow: choose a preset → adjust light and dark values → **Preview** → AA warning if needed → **Apply to {level}** or **Discard**. Each control holds a light and a dark value. Nothing on screen changes until Apply. "Preview" opens a popover with a mini Today + board using pending values (Light/Dark switch inside). The AA warning appears before apply with a one-click fix (FR-75). Revert to inherited or to instance default (two reset levels). |
| Avatar menu (FEN-295, FEN-298) | Opens from the avatar in the rail footer, or in the phone menu, just above the footer, no caret (FEN-178). Content, in order: name over `@handle` · **Organizations**, the current one checked · **New organization** for users with the create-organization permission (FR-11), else hidden · **Sign out**. With one organization there is no list. Choosing an organization opens the workspace you last used there; unsaved text is kept or asked about, as with any navigation. Focus moves to the first item when opened by keyboard; arrows move, Esc closes and returns focus to the avatar. |
| Appearance and Accessibility (Settings → You) | **Appearance:** Light / Dark / System, and the Safe mode switch ("Ignores custom themes and images") [ASSUMPTION: place]. **Accessibility:** Single-key shortcuts, on by default, applied at once and rolled back on a failed save; touch-only phones omit the row. The Safe mode chord and palette command work everywhere. |
| Access tokens | Create named token, shown once with copy; list with last used; revoke (FR-56). |
| Members | Hidden in solo mode with an explanatory note. In team mode: list members, grant Admin / Read-only on this level or inside it, revoke (FR-10). |
| Settings › Users | Add user (username + initial password, FR-8); Reset password and Deactivate confirm before acting; Activate acts at once. See Settings & Inheritance. |
| Login form | Username + password; Enter submits ("Sign in to Nucleus"); password reveal toggle. On submit: the button immediately shows “Signing in…” and ignores repeat submissions. On success: State Patterns → Sign-in success, then Post sign-in. Not on the login: email field, "Keep me signed in", "Forgot password", sign-up. Theme switch top-right offers **Light / Dark / System** for the login page. The browser remembers this choice separately from account appearance (FR-82). Errors are inline under the fields. Autocomplete and paste: Accessibility Floor → Authentication. |
| First-run wizard | See First-run section. |

### Feedback

| Component | Behavioral rules |
|---|---|
| Branded loader | App-wide: Core N + NUCLEUS side by side with a thin loading line below. The line is **indeterminate** (a segment slides on a loop); it never claims a percentage. Only the Core N center dot pulses. Fades in and out as content arrives. `role="status"`, announced once as "Loading"; lockup and line hidden from assistive tech. Three uses, each centered: in-app slow load (content box, or the room before the frame mounts), wizard step change (wizard box), post sign-in (room). Every duration: Motion. |
| Message with Undo | See State Patterns → Undo. |
| Changed-item notice | See State Patterns. Until reload, autosave keeps local edits but never writes over the newer content (FR-66). |
| Reconnecting banner / changed-item notice | Slim, non-modal, at the top of the content box; never steal focus; announced politely. |

### Generic controls & atoms

| Component | Behavioral rules |
|---|---|
| Buttons (FEN-315) | Four kinds: main (one per screen area), normal, quiet, delete. Activate on click, Enter and Space. A button that isn't available uses `aria-disabled`, stays focusable and points at the reason with `aria-describedby`. A busy one keeps its width and says what it does ("Saving…"). |
| Fields and pickers (FEN-297, FEN-309) | Select, date, check box, radio group, switch, file button, color and slider are Nucleus's own in every browser: labelled, usable by keyboard, touch and screen reader. A select with more than eight options (members, users, the options of an attribute) opens with a search field: typing filters, the number of matches or "Nothing matches." is announced, arrows and Page Up/Down move, Enter or Tab chooses. On the phone, select and date use the phone's own picker, which every phone's screen reader knows. On the computer a **select** opens with a click, Enter, Space, an arrow or a letter; arrows, Home, End and typing move, Enter or Tab chooses, Esc closes without a change. A **date** opens a month on the chosen day, else today: arrows move by day and week, Home and End within the week, Page Up and Page Down by month (with Shift by year), Enter chooses, Esc closes; the names and the first day of the week follow the browser's language. The **due date** picker sets a day, Today, Tomorrow or Clear at once; on the phone, whose picker reports every turn of its wheels, Set or Enter sets it. A **color** is chosen in the browser's color window, or typed: it is taken when it is whole, and one that isn't a color says so and isn't sent. A **slider** moves a step with the arrows, ten with Page Up/Down, and to its ends with Home and End. While a change is saved the control keeps the focus and does nothing. |
| Menus (generic) | Open on click, Enter, Space or `↓`; arrow keys move, type-ahead jumps, Enter chooses, Esc closes (see Focus management). |
| Tooltip | Shows on hover and on keyboard focus after a short delay, persists while hovered, still shows when focusing its control scrolls it into view (FEN-218), dismisses on `Esc`; never a `title` attribute; never the only place information lives. |
| Atoms (status pill, priority bars, label, avatar, due date, key cap, segmented control, switch) | Display-only unless inside a picker or setting; every atom has a text equivalent (for example priority "High", avatar "Assigned to Vipin"). |

### Accessible names

Decorative glyphs get `aria-hidden`. Icon-only controls carry these names:

| Control | Accessible name and state |
|---|---|
| Avatar (rail footer, phone menu) | "Vipin (@vipin), account menu", `aria-haspopup="menu"`, `aria-expanded` |
| Settings (rail footer) | "Settings" |
| Theme button (rail) | "Theme: Dark" with `aria-pressed`; login and wizard switch: radio group "Theme" with "Light" / "Dark" / "System" and `aria-checked` |
| + in the phone tab bar | "New", `aria-haspopup="dialog"` |
| Menu · Back (phone header) | "Menu" · "Back" |
| Board/List button (phone header) | "Show as list" / "Show as board" |
| Copy for agent | "Copy for agent"; on a heading "Copy this heading for an agent", with the heading as its description; the field with a refused line: "Line for your agent" |
| AI mark in the header | "Kept by AI" |
| Status switch in Settings | "Waits for a person: {Status}" |
| Criteria meter | "{n} of {m} done" |
| Empty board column | "{Status}, empty. Open", `aria-expanded`; opened, "Fold column, {Status}" |
| Navigation toggle · side panel toggle | "Hide navigation" / "Show navigation" · "Hide side panel" / "Show side panel", `aria-expanded` |
| Message × | "Dismiss" |
| Password reveal | `<button aria-pressed>` "Show password" |
| Toolbar buttons | "Bold", "Italic", "Link", "Code", "Highlight", "Link to issue", each with `aria-pressed` where it toggles |
| Board column "+" | "New issue in {Status}", or the value of another grouping (Component Patterns → Column +); the quick-add field is then "New issue title, in {Status}" |
| Issue header up–down | "Previous issue" / "Next issue" |
| Today group and list chevrons | "{Group} — collapse" / "— expand", `aria-expanded` |
| Sub-issues arrow (issue list) | "Sub-issues of {KEY}", `aria-expanded` |
| Knowledge header chevron | "Knowledge — collapse", `aria-expanded` |
| Bottom sheet close | "Close" |
| Card / tree "⋯" | "More actions for {KEY or name}" |
| Status icon | its status in words, for example "In progress" |
| Inline issue chip | "{KEY} {title}, {status}" for every status |
| Pending key `PREFIX-…` | "saving" |
| Quick-add project chip | `<button aria-haspopup="listbox" aria-expanded>` named "Project: {name} ({KEY}), change project"; picker `role="listbox"` labelled "Project", options with `aria-selected`; the quick-add input gets `aria-describedby` pointing at the chip so its name reads "New issue title, due today, in {name}" |
| Quick-add · composer · palette search | "New issue title, due today" · "Write a comment" · "Search or run a command"; placeholders are never the only label |
| KB tree current folder / open page | `aria-current="location"` / `aria-current="page"` |
| Phone tab bar active item | `aria-current="page"` |
| Selected segment / column tab | `aria-checked` (radio group) / `aria-selected` (tab) |
| Switch | `role="switch"`, `aria-checked` |
| Attribute Status control | `aria-keyshortcuts="S"` |

## State Patterns

**Whole-instance restore (FEN-91).** When the server reports a new data epoch, each open tab stops sending edits, discards the previous cache and queued changes, and reloads the current URL. This also applies to a tab returning after an outage. The restored session determines which screen opens. Ordinary reconnects to the same data continue retrying pending edits.

| State | Where | Treatment |
|---|---|---|
| Sign-in success | Login | While credentials are being checked, the button displays “Signing in…” and is unavailable for repeat submission. After the server accepts the credentials, **Press** (button dips 1.5%) → the button keeps its color and a deeper mint fills in over it left→right (label stays dark ink; the fill never leaves the button) → the **whole screen fades into the branded loading screen** (opacity): Core N + NUCLEUS + loading line on the bare app room. The button never expands or morphs. Input is ignored from press until the loader is shown. Durations, easing and reduce-motion: Motion. Reference `mockups/key-login.html` §5–6. |
| Post sign-in | Login → app | **Branded loader** centered on the room for the post-sign-in hold (Motion); then Today fades in and **focus moves to Today's h1**. |
| Wizard step change | First-run | Stepper advances, then the wizard box shows the **branded loader** for the wizard step hold (Motion) while the box keeps its size, then the next step. Back uses the same beat [ASSUMPTION]. Focus moves to the new step's heading. |
| Root setup errors | First-run, root setup | Wrong or already-used setup token, password confirmation mismatch: inline message under the field (login error slot), field keeps its value except passwords, focus moves to the field, announced politely. Before root exists every route redirects to root setup. |
| Wizard org errors | First-run, organization | Empty or duplicate organization name: inline under the field, Continue stays focusable with `aria-disabled` until valid. |
| No organization yet [ASSUMPTION] | After "Skip for now" in the wizard | Root lands in the app (FR-4); the "Just me / A team" step is skipped too. Content box shows the no-org empty state with primary "Create organization" (opens the org-creation flow, then "Just me / A team" [ASSUMPTION]) and a secondary **"Manage users"** that opens **Settings › Users**, so root can add users before any organization exists (FR-4). Rendered light + dark: `mockups/key-first-run.html` §4–4b. |
| Cold load / slow fetch | Any surface | **Branded loader**, not skeletons. Shown only after the loader delay (Motion; E6). Page switches are optimistic when cached. |
| Optimistic create | Today, board, list | New issue appears immediately; key shows `PREFIX-…` (accessible text "saving") in `{colors.faint}` on the pending stripe, "Saving" shimmer; key fills in when the server confirms (FR-39) and "Created {KEY} {title}" is announced politely. Retries are idempotent (NFR-13). Failure: the row stays with "Couldn't save {title}. Retry", announced assertively, Retry focusable [ASSUMPTION, E7]. |
| Move / attribute change failed | Board, list, Today, issue | An optimistic move or in-place change the server rejects (permission, conflict, network) **snaps back** to its previous place and value; a slim inline message (or a message on phone) gives the reason; no Undo; announced assertively; focus stays on the item. |
| Overdue | Today, board, list, backlinks | Row/card tinted `{colors.overdue-tint}`, due date in `{colors.danger}` at heavier weight and written relatively ("Yesterday", "2 days ago", never a weekday: Dates and times); pinned to the top of Due on Today; the group header says "N overdue" in text. Done items never take overdue styling. |
| Empty Today | Today | "All clear" shows only when nothing is due and nothing needs you; Agents at work and Changed may still follow (FEN-319). Watermark remains; quick-add stays available. When the current workspace is empty but others have due work, whether Today hints at "All workspaces" is open (E19). |
| Empty column / group | Board / list | Board: a narrow strip that opens (Component Patterns → Empty column). List: the group doesn't show. A project without issues: "No issues yet" and how to add the first one (FEN-305). |
| Filtered to empty | Board / list | Filters match nothing: one empty state across the view with "No issues match these filters." and "Clear filters"; empty columns are strips. |
| No results | Search, ⌘K | Drafted copy → No results; the palette still lists commands below. |
| Empty feed / trash / history | Activity, Trash, History | One calm line (Drafted copy → Empty feed / trash / history). |
| Expired version | History | A version past the 3-day retention (FR-68) is no longer listed; a deep link to it shows the "Version expired" copy with a link to History. |
| Empty KB / KB disabled | Knowledge | Disabled: Knowledge hidden from rail/tab bar [ASSUMPTION]; enabling lives in workspace Settings (FR-14). Empty: Drafted copy → Empty KB. |
| No access yet | After sign-in | Full content-box empty state with drafted copy; rail shows no switchers [ASSUMPTION]; never a blank screen (FR-8). |
| Deactivated account | Login | Sign-in with the right password shows the deactivated copy in the error slot; a wrong one gets the usual answer. Open tabs go to sign-in by themselves; access tokens stop working for good (FR-9). |
| Username taken | Settings › Users → Add user | Inline under the username field; the dialog stays open. |
| Link that leads nowhere | A wrong issue key, page, project, workspace, organization or path, or an item the user can't open | The frame stays, so the rail, search and tab bar work (an unknown organization: the frame of the user's first one). An empty state with the drafted copy, whose heading takes the focus; never reveals the item's title, nor whether it exists. Signed out: sign-in first, then the link (FEN-291). Read-only role: content readable, edit affordances absent rather than disabled [ASSUMPTION, E9]. |
| Locked setting | Settings | Grayed + lock + source; focusable but read-only; its accessible description and tooltip name the locking level. |
| Reconnecting | Global | Slim "Reconnecting…" banner at the top of the content box while the live connection is down; disappears on reconnect, announcing "Connected" once. Timing and handling of edits typed while disconnected are open (E10). Never an error toast. |
| Changed item | Open page / issue | Slim notice: "This page changed…" + Reload. Changed content does not appear until reload; autosave never overwrites newer content; local edits kept as a version before reload (FR-66). If saving the version fails, keep the editor and draft open, announce the error and offer Retry. |
| Stale agent write | (agent side) | No UI; agent retries (FR-60). |
| Undo (FEN-303) | After a status change, a move or trash | One message says what happened, with **Undo** and **Dismiss (×)**. It covers issues, pages and folders, also several at once: **status changes** (Accept and Send back included), **moves** (another column, position, parent, folder or project) and **trash**. Other changes show no Undo; history covers those. **No timer:** it stays until dismissed, until another action replaces it, or until the view changes; after Accept it stays with the next issue, and after trash with the list that opens. Undo reverts the **single most recent action**: the earlier status, the earlier place among its neighbours, or the trashed item with its sub-items; it appears in the history as its own change, and works while offline changes wait to be sent. If someone changed the item meanwhile, Undo doesn't overwrite it and says why. The message is a polite `role="status"` live region and **never moves focus**, and never covers the tab bar or the comment box. **Keyboard route:** `⌘Z` / `Ctrl+Z` outside a text field triggers Undo; `F6` (or the palette command "Undo last action") moves focus to the message, where Tab moves between Undo and Dismiss. `Esc` dismisses it and returns focus to where it was before `F6`. After Undo, "{Verb} undone" is announced and focus returns to the affected row or card; where the view doesn’t show it, focus stays. Built (FEN-303) for every status menu, board and list moves, the parent picker, the folder tree and issue trash; the app has no trash for a page or folder yet. An undo goes back between the issues that stood around it. When the server refuses the action itself, it snaps back and the message goes. |
| Claim refused or taken over (BEN-108) | Issue | A second claim is refused with who holds it and since when. An agent may take over only a quiet claim; a person may take over or clear any claim they may edit. |
| Choices changed after "done" | Page, issue | The mark stays with who and when, and says that a choice changed since (FEN-321). |
| Completion | Status → done category | Calm celebration on the row/card: the status icon fills, a brief `glow-special.pulse` (DESIGN `components.glow-special`) and faint accent tint, then it settles to the glowing done tick; "Done" is announced with the status change. Duration and reduce-motion: Motion. |
| Save | Editor | Continuous autosave; quiet "Saved · {time}" (not announced); `⌘S` creates a version and announces "Version {n} saved". Closing the tab without `⌘S` loses no content (FR-66). |
| AI-tagged page | KB page | Banner in read and edit mode; editing allowed. |
| Item changed elsewhere, reopened here | Issue view, page view | The cached copy shows at once and the server is asked again. In read mode, with nothing unsaved in this tab, the newer description or page body replaces the cached one as soon as it arrives; in edit mode it waits until Done. With unsaved edits, their save is refused and the changed-item notice appears; nothing newer is written over. |
| Unsent edits not cleared at sign-out | Sign-in screen | Only when the browser refuses both the deletion and the sign-out marker (FEN-103): "Signed out, but this browser’s unsent edits could not be cleared. Clear this site’s data before anyone else uses this browser." |
| Non-AI page | KB page | Lock badge in tree; user edits normally. |
| Upload refused | Editor | Inline message near the drop point or caret (video, size), also announced (assertive); it clears on the next edit or after a few seconds. Nothing is inserted. |
| Solo mode | Settings, sharing UI | Members and sharing UI hidden, with the explanatory note in Settings. |
| Sign-in error | Login | Quiet inline message under the fields in a polite `role="status"`; no toast, no shake [ASSUMPTION: no shake]. Does not say which field was wrong [ASSUMPTION]. Password cleared, username kept [ASSUMPTION]; focus returns to the password field. |
| Rate-limited | Login | Inline lockout sentence in the same slot, **announced once**; the countdown value sits in an `aria-live="off"` span and counts in minutes, then in seconds under 60 s; at zero it is replaced by "You can sign in again." (polite). The button stays focusable with `aria-disabled` and `aria-describedby` pointing at the lockout message [ASSUMPTION: unavailable until zero]. |
| Offline | — | Not supported in v1; covered only by Reconnecting. |
| Focus | Everywhere | DESIGN `focus-indicator`: a thin line around the focused control during Tab, Shift+Tab or arrow navigation; rows and menu items draw it inside their edges. Pointer presses and other keys clear it. Large areas show nothing. Focus follows Focus management below. |

## Interaction Primitives

**Keyboard-first** (FR-55). Shortcuts are listed via `?` or the palette. **Single-key shortcuts** (`C`, `E`, `S`, `J`, `K`, `[`, `]`, `?` and the picker letters) fire only when focus is **not** in a text input, textarea, contenteditable (the editor) or an open menu. The personal **Single-key shortcuts** switch (Settings → You → Accessibility, on by default) turns them off entirely; every action stays reachable through the palette and `⌘` shortcuts are unaffected (WCAG 2.1.4). Built (FEN-79): every shortcut is an entry in one command registry (`web/src/ui/commands`), which key handling, the palette and the shortcut list read; the list opens from the palette's Show shortcuts Built (FEN-80): `?` opens the list too. On cold entry, the workspace waits for the saved preference before enabling its key handlers (FEN-159); off, the character keys do nothing (arrows, ⌘ shortcuts and the palette stay), character-key caps and attributes are hidden, and the list marks them Off, with a link to turn them on.

| Key | Action | Source |
|---|---|---|
| `⌘K` / `Ctrl+K` | Command palette (everywhere, including the editor): mixed results + commands; first char `>` = commands only | FR-54 |
| `?` | Shortcut list | FR-55 |
| `Esc` | One step per press, in this order: close the topmost popover / menu / sheet / palette / message focus → **leave edit mode** (saving) → in a field or editor outside edit mode, leave it → leave the issue view one level back (there is no Back button on the computer) | FR-40 |
| `E` | Enter edit mode on the open issue or page (a single-key shortcut: never while typing) | FEN-10 |
| `[` / `]` | Hide or show the navigation / the side panel (phone: `[` opens the menu; phone and tablet: `Esc` closes an open column). Single-key shortcuts that also rest in **edit mode**, where the panels toggle by clicking only; off in the folder tree and with a menu or dialog open | FEN-22, FEN-25 |
| `↑` `↓` / `J` `K` | In a project's issue list: the next or previous issue; arrows reveal the focus line, J and K move without marking; `Enter` opens it | FEN-27 |
| `→` / `←` | On a focused parent in a project's issue list: show / hide its sub-issues | FEN-108 |
| `J` / `K` | Next / previous issue in the filtered list (issue view), flashing the corresponding header arrow accent for about 300ms (no transition under reduced motion). Phone: in the ⋯ menu [ASSUMPTION] | FR-40 |
| `Enter` | Open the focused row / run palette item | — |
| `C` | New issue (focus quick-add) | mock [ASSUMPTION] |
| `S` | Change status of open/selected issue | mock [ASSUMPTION] |
| `1`–`9` in the open status menu | Choose the status with that number. A number that goes on with a name being typed ("phase 2") belongs to the type-ahead. Also with single-key shortcuts off: they work only in the menu. Not in the shortcut list, which has no menu keys; the menu shows them | FEN-323 |
| `T` | Change type of the open issue | FEN-37 (2026-12-08) |
| `P` | Change priority of the open issue | FEN-36 (2026-12-08) |
| `A` | Assignee picker of the open issue or the focused list row | FR-41, FEN-63 |
| `L` | Labels picker of the open issue or the focused list row | FR-41, FEN-63 |
| `D` | Due date picker of the open issue | FR-41, FEN-63 |
| `P` on a list row | Priority picker of the focused row | FEN-63 |
| `⌘Z` / `Ctrl+Z` (outside text fields) | Undo the last status change, move or trash (the message's Undo) | — |
| `F6` | Move focus to the message (then back) | — |
| `⌘S` | Save a version of the page/issue | FR-66 |
| `⌘B` · `⌘I` · `⌘E` · `⌘⇧H` · `⌘⇧K` | Bold · Italic · Code · Highlight · Link (in the editor) | — |
| `Alt+F10` | Move focus into the floating toolbar | — |
| `/` | Editor insert menu | FR-22 |
| `[[` / `@` | Suggest pages / issues to link (in the editor) | FEN-300 |
| `Alt+↑` / `Alt+↓` (alias `⌘⇧↑` / `⌘⇧↓`) | Move the focused block up/down — any block, including tables, images and code blocks | — |
| `Shift+F10` | Open the "⋯" menu of the focused card, row, tree item or block (Move to…, Move up / Move down) | — |
| `⌘⇧1`, `⌘⇧2`… | Switch workspace | [ASSUMPTION] |
| `⌘↵` | Send comment | mock [ASSUMPTION] |
| Arrows, type-ahead | KB tree navigation | FR-33 |
| (not set) | Expand/contract content box | FR-79, E4 |
| ⌘⇧L / Ctrl+Shift+L or palette command | Toggle safe mode, including with single-key shortcuts off. The chord works in fields and sheets. | FR-77 |

**Pointer & touch**
- Drag: board cards between columns and within a column (drop line + target-column highlight + slot among the other cards from the first move); KB tree items (drop line, Escape or pointer cancellation clears the line and leaves the item in place); tables, images, code blocks, attachments and embeds via their handle; table rows and columns via their handles. Text blocks are not draggable (Component Patterns → Block handle).
- **Every drag has a single-pointer and keyboard alternative:** the item's "⋯" menu (button, `Shift+F10`, long-press on phone) with **Move to…** (folder picker for tree items; status / attribute picker for cards) and **Move up / Move down** (card order, blocks, table rows / columns). The result is announced, for example "Squats moved to Fitness".
- Phone: board shows **one column at a time, swiped sideways**, with status tabs (one tab stop; ←/→, Home, End). A card held still lifts: moving it drags, letting go opens the "⋯" menu. With VoiceOver or TalkBack on, the "⋯" button and its Move to… are the route (Board card). Other swipe gestures (row swipe actions) are not decided (E13).
- Hover-only affordances always have a focus and touch equivalent; tooltips follow the Tooltip pattern.

### Focus management

Tab, Shift+Tab and arrow keys enable the focus line. A pointer press or any other key clears it, including shortcuts that move focus. Returning to an issue row restores focus without a mark. The line follows the focused control; controls that use roving focus mark the current row only during keyboard navigation. Large areas remain unmarked.

**Modal** (focus trapped, `aria-modal="true"`, background inert, `Esc` closes): command palette, confirmation dialogs (permanent delete, Reset password, Deactivate, Discard theme changes), bottom sheets and the phone menu, the rail and right column while open over a tablet's content, the theme Preview popover, the image viewer. **Non-modal** (no trap; `Esc` closes; Tab leaves and closes): menus and switchers, pickers on desktop, slash menu, Link-to-issue picker, floating toolbar, tooltips, message.

| Surface | Focus on open (and keys inside) | Focus on close |
|---|---|---|
| Command palette | Its input (combobox; `aria-activedescendant` moves through rows; results count announced politely) | The invoker |
| Menus, switchers, pickers, slash and Link-to-issue menus | The current item (or the first item) | The invoker (slash / link menus: the caret in the editor). Every dropdown leaves focus alone if something else has taken it since the dropdown closed (FEN-234) |
| Avatar menu | Its first item | The avatar |
| Phone menu, + and other bottom sheets; a tablet's rail or right column | The heading, or the first item | The button that opened it |
| Send back | The "What is missing?" field | Cancel: the Send back button. After sending: the issue's heading |
| Accept | The next issue's title | After Undo: the title of the issue that was accepted |
| Theme Preview popover | The Light/Dark switch | The Preview button |
| Image viewer | Close; the arrow keys move a zoomed image | The image (reading) or its open button (editing, still in edit mode), without scrolling |
| Confirmation dialog | The least destructive action (Cancel) | The invoker, or per Delete / restore below |
| Issue view (from a list, board or Today) | The title (h1), with no focus box: a heading is not a control, here and on every screen heading that receives focus | The originating row or card |
| Delete, trash, restore, move out of view | — | The next row, else the previous row, else the list heading |
| Message (via `F6`) | Undo | Where focus was before `F6` (after Undo: the affected row) |
| Quick-add project chip and its picker | `Tab` from the title reaches the chip (`Shift+Tab` returns); `Enter`, `Space` or `↓` opens the picker (listbox) with focus in its filter field; typing filters, `↑`/`↓` move | `Enter` picks and returns focus to the title (typed text kept); `Esc` closes without change and returns focus to the chip |
| Heading buttons (Copy for agent) | One tab stop in the text, at first on the first heading; `↑`/`↓` go to the previous and next heading, `Home`/`End` to the first and last. Headings in a closed toggle are left out. After a jump from On this page, `Tab` goes to that heading's button | `Enter` copies; `Tab` goes on in the text |
| KB tree | One tab stop with roving focus: arrow keys move, `→`/`←` expand/collapse, Enter opens, type-ahead jumps (FR-33) | Tab leaves the tree |
| After sign-in | Today's h1 | — |
| Wizard step change | The new step's heading | — |

**Rail order:** skip link "Skip to content" (first tab stop on every page), Today link (logo), context row, Today, Search, Activity, Projects header and rows, Knowledge header, tree (one tab stop, roving), Settings, theme button, avatar. **Issue view order:** navigation toggle, path, Copy for agent, previous and next, Edit, History, ⋯, side panel toggle (phone: Back, Copy for agent, ⋯, then status and next step), main column (title, description, sub-issues, linked pages, timeline), composer or Accept and Send back, then the attribute sidebar. **Page order:** navigation toggle, path, Copy for agent, AI mark, Edit, History, ⋯, side panel toggle, title, body, side panel (phone: Back, AI mark, Copy for agent, ⋯, title). **Landmarks:** rail `<nav aria-label="Workspace">`, content box `<main>`, issue sidebar `<aside aria-label="Attributes">`, phone tab bar `<nav aria-label="Main">`. **Sticky chrome** never hides focus: scroll containers reserve the tab bar, composer or action bar, and message heights (DESIGN → Layout).

## Accessibility Floor

Behavioral. Visual contrast lives in `DESIGN.md` → Colors → Contrast.

- **WCAG 2.2 AA** for default themes and shipped presets (NFR-15); custom themes warn below AA before apply (FR-75).
- **Screen readers on desktop and phone:** every control labelled with role and state (Accessible names); landmarks and focus order per Focus management; surface changes announced (Live regions).
- **Fully keyboard-operable** (NFR-15, FR-55); focus is trapped only inside the modal surfaces listed in Focus management, which `Esc` closes; single-key shortcuts are scoped and can be turned off.
- **Focus visible:** every button, link, field, check box, switch, segment, tab, menu item, card and row shows DESIGN `focus-indicator` during keyboard navigation. Large areas show nothing, and the line follows its control out of sight; sticky chrome must not cover the focused control.
- **Hit areas ≥ 44 × 44px everywhere** (desktop and touch, `{spacing.touch-min}`); drawn controls may be smaller with the hit area extending into padding and gaps (DESIGN → Layout → Hit areas); the two midpoint-split exceptions are stated once in DESIGN `components.hit-area`.
- **Non-drag alternatives** for every drag (Interaction Primitives).
- **Non-color state cues:** overdue = relative due wording + heavier weight + "N overdue" in the group header + "overdue" in the row's accessible name; status = glyph shape + text equivalent; active tab = filled icon + `aria-current`; selected segment / column tab = raised tile or fill + `aria-checked` / `aria-selected`; quiet claim = clock icon and "Quiet for" in words; chosen item = tick or filled round mark; collapse / open state = chevron or folder glyph in `state-mark` + `aria-expanded`; KB current folder and page = accent glyph / text + `aria-current`; switch = thumb position + `aria-checked`.
- **Agent attribution** is textual ("Vipin (Claude Code)"), not only the tint and badge.
- **Reflow and text spacing:** layouts work at 320 CSS px (the phone layout applies below 600 CSS px, so desktop zoom ≥ 250% gets it); bars and pills grow with text; nothing is truncated without its full value in the accessible name or a tooltip.
- **Forced colors:** under `forced-colors: active`, boundaries use `border` and selection a system-color fill; the focus line takes `Highlight`; glows are dropped.
- **Authentication:** password managers and paste always work on the login and wizard forms (WCAG 3.3.8); username `autocomplete="username"`, password `autocomplete="current-password"`; paste is never blocked and no field asks managers to ignore it. What a manager **draws on** these fields (icons, buttons, fill colors) is hidden, whatever the manager, and stays hidden after sign-in; a list it opens below a field is left alone (FEN-28, FEN-29).
- **Safe mode** reachable from keyboard (`⌘⇧L`), the palette and Settings → You → Appearance, on the phone too, even when a theme is unreadable (FR-77).

**Live regions**

| Event | Politeness | Announcement |
|---|---|---|
| Message (status change, move, trash) | polite (`role="status"`) | The message; after Undo "{Verb} undone" |
| Optimistic create confirmed / failed | polite / assertive | "Created {KEY} {title}" / "Couldn't save {title}" |
| Move / attribute change failed | assertive | The failure copy |
| Drag or Move to… result | polite | The message ("{item} moved to {target}") |
| Palette and search results | polite | Result count, after typing pauses |
| Sign-in error | polite (`role="status"`) | The error line |
| Lockout | polite, once | The lockout sentence; at zero "You can sign in again." |
| Loader | polite (`role="status"`), once | "Loading" |
| Reconnecting / reconnected | polite | "Reconnecting…" / "Connected" |
| Changed-item notice | polite | The notice line |
| `⌘S` | polite | "Version {n} saved" (routine autosave is silent) |
| Completion | polite | The message ("FEN-260 moved to Done") |
| Undo refused, or the item was changed meanwhile | assertive / polite | The message’s text |
| Choice count | polite | "3 of 5 chosen" |
| Done choosing | polite | "You finished choosing."; when it is refused, the reason |
| Reordered status, card or row | polite | the new position |

## Key Flows

### UJ-1. Vipin plans the day before work starts

1. Vipin opens NUCLEUS on the laptop, already signed in. Today loads as the start screen (FR-51), scoped to the current workspace; the branded loader shows only if the fetch is slow.
2. Vipin turns on **All workspaces**. Today now lists Vipin's open issues due today and overdue across the organization under **Due** — work projects and the *Life* chores together, the key showing the project. Overdue issues are at the top with a tinted row and "Yesterday" in red. Below, **Needs you** and **Agents at work** show what else is going on.
3. Vipin presses `C`, types "Today's workout: squats" and presses Enter. The row appears at once with `LIFE-…` and "Saving"; a moment later the key fills in. The issue lands in Life, the project shown on the quick-add chip [ASSUMPTION: Life was the last-opened project].
4. Vipin presses Enter on the new row; the issue view opens full screen. Under the description, Vipin adds a linked page, types "Squats", and picks the page [ASSUMPTION: link picker].
5. Vipin presses `Esc` and is back on Today, scope, scroll and grouping unchanged, focus on the workout row.
6. Vipin focuses another issue, presses `S`, chooses In progress. A message offers Undo (`⌘Z`).
7. **Climax:** under a minute in, Today (All workspaces) shows every issue for the day in one place, the workout already linked to *Squats* — the Squats page's backlinks now list today's workout among past ones.

Failure: the server doesn't confirm the new issue → the row keeps its pending look with "Couldn't save … Retry" (E7); nothing is lost.

### UJ-2. Vipin plans a new app with an AI agent

1. In Settings → You → Access tokens, Vipin creates "Claude Code", copies it (shown once), and configures the client outside NUCLEUS.
2. In Settings → General, at the *Apps* workspace, Vipin enables the KB if it is off (FR-14).
3. Vipin asks Claude Code to draft the PRD and specs. The agent creates folders and pages; then creates development issues in a project, each linked to the spec section it implements.
4. Vipin switches to *Apps* via the context row and opens **Activity**. Every entry reads "Vipin (Claude Code)", one run per line; Vipin filters by client to see the whole batch.
5. Vipin opens a spec page from the feed. If the page is AI-tagged, the banner says so; Vipin presses `E`, edits, then presses `⌘S` to save a version.
6. Vipin opens the project board: the new issues sit in Backlog/Todo, each linked to its page; the page's backlinks list them.
7. **Climax:** development starts from issues that point at their specs, and one Activity view shows everything the agent created, updated or deleted, each revertible.

Edge case: the agent rewrites the page Vipin has open → the slim notice "This page changed. Vipin (Claude Code) saved a newer version." appears; Vipin's typing keeps autosaving locally but never overwrites; Vipin clicks Reload and sees "Your edits were kept as version 15." To undo the agent's change, Vipin opens History, picks the prior version and selects Restore (FR-67).

### UJ-3. Arjun gets an account

1. Vipin signs in as **root** (the separate instance-admin account, not his daily `@vipin` account) and creates the account "arjun" with an initial password in **Settings › Users** (FR-8; `mockups/key-settings.html` §6).
2. Arjun opens the login page, enters username and password, signs in.
3. Arjun lands on the **no-access** state: "You don't have access to anything yet." — never a blank screen.
4. Vipin switches the shared organization from "Just me" to "A team" if needed (FR-6), opens Settings → **Members** at the level of the workspace Arjun will join, and grants Arjun Admin.
5. Arjun signs in again (or reloads) [ASSUMPTION: no live push of new grants].
6. **Climax:** Arjun's rail shows one workspace with its projects and Knowledge — nothing from Vipin's other organizations exists in Arjun's world.

Failure: Arjun lacks the create-organization permission → the avatar menu shows no "New organization" [ASSUMPTION]. Root never appears in Arjun's member lists or assignee pickers (FR-12).

### UJ-4. Vipin checks finished work on the phone

1. Vipin opens Today. **Needs you** shows two issues with "To check", each with since when.
2. Vipin taps the first. It opens with its Outcome and ticked acceptance criteria; Problem and Agent notes are folded below.
3. Vipin taps **Accept**. The issue moves to Done, the next one opens, and a message says "FEN-271 accepted. This is the next one" with Undo.
4. The second one isn't right. Vipin taps **Send back**, writes one sentence and sends it. The issue goes back to Todo with that sentence as a comment, where the agent finds it.
5. **Climax:** two checks in under a minute, without opening Edit or a status menu.

Failure: an issue without an Outcome says so and shows the full description.

## Responsive & Platform

| Context | Behavior |
|---|---|
| Desktop (airy) | Floating rail + content box with frame margin; one top strip; text and right column side by side, each with its own scroll. List grows up to 1,440px and Today up to 960px; Board has no limit and shows more columns (FEN-296). |
| Tablet (600 to 1,024px; FEN-307) | The left rail and the right column **start hidden** and the content uses the full width. Each opens from its button, over the content (the rail with a scrim), and closes with `Esc`, its button or a tap outside. The choice made on a wide screen is kept separately and comes back when the window gets wide again. Nothing scrolls sideways except the board. Touch areas are at least 44px. Resizing across 600 and 1,024px keeps the open item, the text being typed and the scroll position. Drawn at 834px. |
| Phone (compact) | No frame margin; one header row with Menu or Back; bottom tab bar with + in the middle; two-line issue rows; status and next step above an issue's title; comment box, or Accept and Send back, at the bottom; board one column at a time with sideways swipe. |
| Breakpoints | Phone layout below **600 CSS px**; tablet from 600 to 1,024px; desktop above. |
| PWA | Use the browser’s install or Add to Home Screen action (FR-81). The icon opens / in a standalone window with normal sign-in and navigation. Content requires a connection. The browser remains usable without installation. Updates wait for pending saves. An untouched tab can reload at startup. Otherwise a notice asks the user to save drafts and choose Reload. If the outbox needs another check at the click, the notice explains the pause and asks for another explicit Reload once ready. |
| Browsers | Per NFR-14. |

## Editor

- One continuous surface: reading and editing look the same, and Edit only makes the text editable (FR-22, Read and edit mode); no chrome while reading or typing.
- Formatting via the floating toolbar on selection, `⌘` shortcuts, Markdown shortcuts and `/`.
- Block handles and moving text blocks: Component Patterns → Block handle (PRD delta P3).
- Smooth caret (FR-23), keystrokes within one frame (NFR-5).
- Save model, width and issues in pages: Component Patterns → Save status, Width toggle, Slash menu and Inline issue chip.
- Issue descriptions use the same editor and rules, including read and edit mode and the `Esc` order (Interaction Primitives).
- Blocks: paragraphs, headings, lists, check list, callout, toggle block, code, table, image, attachment, video link embed (FR-24..27), and Mermaid diagrams (FR-30; Component Patterns → Mermaid diagram).
- Paste (FR-28): copied web pages and Google Docs keep their headings, lists, tables, links and code; scripts, styles, frames and event attributes are dropped. Plain text that looks like Markdown (headings, lists, fences, tables, quotes, links) is converted by the server's Markdown reader and lands as formatted blocks where the caret was, even if you kept typing; issue keys and page paths in it stay text. If conversion fails or takes over 5 seconds, the text is pasted as plain text. Pasting inside a code block, copying within Nucleus, files and lone image or video URLs keep their own behaviour.

## Settings & Inheritance

- The settings area, the level path, the source tags and the status rows: Component Patterns → Settings area, Settings level path, Setting row, Statuses and types.
- **No level to choose** (FEN-239, FEN-241). A member with only a knowledge base grant still opens Settings: You is there for everyone, and Workspace → General reads "There are no settings for you to view in this organization." in place of the level path. With no organization the message is "Open Settings from an organization."; a direct link to a level the member can't see reads "Not found or no access." This replaces the Overview entry (FEN-298) [ASSUMPTION].
- **Root access note** (FR-12): while the instance setting `root_access` is on, Settings shows one sentence above the level path at the organization, workspace and project levels: "The root user of this Nucleus instance can see and change everything in this organization, without appearing in its member list." Every member who opens Settings sees it, whatever their role, on desktop and phone. It can't be dismissed. The Instance level never shows it, and nothing shows while `root_access` is off.
- Side menu entries and groups: Component Patterns → Settings area. The level path chooses what a Workspace entry applies to. Delete {level} stays at the end of General [ASSUMPTION: not drawn].
- Personal settings (password, access tokens, appearance, safe mode, single-key shortcuts) are under **You** (FEN-298).
- **Settings › Backups** is available to root before organization setup. Root can start a local backup immediately or save an S3-compatible destination and select it for a run. Saved secrets are write-only. An in-progress run disables Start backup. The screen shows the completed set name or an error and allows root to retry after a failure. When pages of a completed set have no Markdown copy, the same line says how many and points to `pages/README.md` in the backup (BEN-104).
- **Settings › General** at the instance shows "Keep old versions for" (version retention) as a read-only policy. The value comes from the instance settings response and is fixed at three days through v1 (FR-68). Older versions are pruned automatically.
- **Audit log** is available to root in Settings → Instance and is instance-wide. Show newest events first with the exact time, actor, event and available target context. Offer a way to load older events and present empty, loading, error and access-denied states.
- **Settings › Users** (root; `mockups/key-settings.html` §6): list of every account with **Add user** (username + initial password, FR-8), row actions **Reset password** and **Deactivate** (FR-9; both confirm), or **Activate** on a deactivated person's row. A new account shows "No access yet" until a role is granted. The list is shown **as root sees it**: root's own row is visible **only to root**, labelled **"root · You"**, with no row actions; root never appears in organization member lists, assignee pickers or sharing UI (FR-12). Reachable before any organization exists (FR-4) from Settings or the no-org **Manage users** button.

## Theming

- The nearest theme replaces the whole inherited theme unless an ancestor locks it. Changing the selected level, navigating between containers or switching appearance replaces all overrides without animation. Missing fields use the selected preset. A failed read restores the built-in appearance.
- Themes are per-level token overrides (FR-72); which tokens are themeable is listed in `DESIGN.md` → Appendix — Themes.
- **Presets** (FR-75): the Preset picker lists every shipped preset as small swatch chips (room / box / accent); the catalogue is in `DESIGN.md` → Appendix — Themes → Presets. Each preset ships its own AA-passing text ramp and control boundary, so no shipped preset trips the AA warning. Light mode uses the chosen light preset, dark mode the chosen dark preset. Picking a preset sets every light/dark token at that level; individual controls can then be overridden. Rendered: `mockups/key-settings.html` §4b.
- Edit flow and reset levels: Component Patterns → Theme editor.
- Cover images appear on workspace cards and project overview headers. Project overview text sits on an opaque box surface. The shared header shows the current context’s brand mark and accent.
- Image controls prepare a local preview and resize and compress selected images before upload. The editor keeps the draft available if an upload or save fails. Locked values show their source and the level that locked them.
- The Theme screen at every settings level shows the source and lock state. Preview remains available to readers. Choosing an override starts without the parent’s images. Apply uploads local files and saves both appearances together. A failed save keeps the draft available for retry. Revert clears the local value and its lock in one action, restoring inheritance or the built-in default at the instance.
- The preview shows the current draft in either appearance. Discard returns the editor to the saved values. After a contrast warning, the administrator can apply the suggested correction or confirm the existing colors.
- Personal appearance Light / Dark / System (FR-76) follows the account. System is the initial and loading state. Device changes update both page and rail while System is selected. Settings → You → Appearance offers all three choices. The rail button saves the opposite of the current light or dark appearance. Safe mode overrides every level (FR-77). Its checked state follows the account. When active, Nucleus announces that it ignores custom themes and images. Turning it off restores the current context. Settings previews stay local so an administrator can check a correction.
- Branding (FR-74). Admins save organization and workspace names separately from uploading or removing a logo. **Choose image** opens the file picker by pointer, Enter or Space and uploads the logo at once; "Saving…" shows and is announced meanwhile. The organization or workspace switch **Allow project logos** starts off. Disabling it hides project images and editing until restored. Read-only users see the name and logo. The header always names its workspace or project for assistive technology, including when the image fails. Conversion, size and access errors appear beside the controls and are announced. Workspaces and projects get an auto-assigned palette color at creation, overridable.

## First-run wizard

- Sequence: root setup with one-time token (FR-3) → first organization (FR-5) → "Just me" or "A team" (FR-6). Errors: State Patterns → Root setup errors, Wizard org errors.
- Full-screen, one step per screen, using the app's own frame (L1 Mist / Nucleus Dark room with a single content box), not the login split layout.
- Three-step stepper in the box header; one primary action per step; Enter continues; Back returns one step.
- **Theme switch:** the same **Light / Dark / System** control as the login page sits top-right of every wizard screen; an explicit choice applies immediately and is saved for root after account creation. Later wizard steps save to the signed-in account.
- The **create-first-organization** step offers **"Skip for now"** (secondary text button); what skipping does: State Patterns → No organization yet (FR-4 allows users before any organization).
- Step transitions: State Patterns → Wizard step change.
- Every step is specified in light and dark, with the Core N mark and `glow-special.button` on the primary only.
- Remaining step copy as rendered in `mockups/key-first-run.html` is *[DRAFT]* (E16).

## Motion

Noticeable but calm. This table is the single source for timings and the reduce-motion inventory. **Durations approved** by the owner: expand ~220 ms spring, chevrons 150 ms, content box ~500 ms spring, drop line 120 ms, sign-in sweep 420 ms, sign-in fade 300 ms, completion celebration ~600 ms, loader line ~1.3 s per pass, loader pulse 1.6 s. Special glow is static except the completion pulse and never animates on hover. Rules: no loop faster than 1 cycle per second; no full-screen luminance change faster than 300 ms; nothing flashes.

| Animation | Duration | Default | Reduce-motion |
|---|---|---|---|
| Caret glide (FR-23) | per keystroke | smooth glide | jumps |
| KB tree / Knowledge section / toggle block expand | ~220 ms spring | spring height | instant |
| Group, tree and list chevron rotation | 150 ms | rotates | glyph swaps without rotating |
| Content box expand / contract | ~500 ms spring | spring width | instant |
| Card lift on drag | while dragging | lift + −2.2° tilt | lift without tilt |
| Drop line between slots | 120 ms | glides | jumps |
| Completion celebration | ~600 ms (glow pulse peak ~300 ms) | fill, glow pulse, tint, settle | settled state only |
| Saving shimmer (pending row) | 1.2 s loop | shimmer sweep | static bar at 55% |
| Loader delay (in-app loads) | ~300 ms before the loader shows [ASSUMPTION; E6] | — | same |
| Loader line segment | ~1.3 s per pass, looping | slides left to right | static accent bar at 55% |
| Loader core pulse | 1.6 s loop, ease-in-out | breathe | still |
| Loader fade in / out | ~150 ms | opacity | opacity (kept) |
| Post-sign-in hold | at least 1 s and until loaded, whichever is longer, counted from the moment the loader is fully shown; never shorter, even when cached | loader holds | same |
| Wizard step hold | exactly 1 s | loader holds | same |
| Sign-in press dip + fill sweep | 420 ms sweep, ease-in-out | dip, sweep | none |
| Sign-in → loader | 300 ms, ease-out | whole-screen fade | 150 ms crossfade on press |
| Today after the loader | ~200 ms | fades in | instant |
| Menus, popovers, palette, bottom sheets open / close | 120–200 ms | scale + fade / slide up | ≤ 100 ms opacity only |
| Message enter / exit | ~180 ms | slide + fade | ≤ 100 ms opacity only |
| Optimistic page switch | ~150 ms | crossfade | instant |
| Scroll on J/K, palette jumps, focus into view | — | smooth scroll | instant jump |

## Inspiration & Anti-patterns

- **Lifted from Linear:** issue view layout (title, description, sub-issues, links, timeline), keyboard-first, J/K, ⌘K, compact phone density.
- **Lifted from Notion:** continuous editor, airy desktop density, readable width.
- **Lifted from Obsidian:** clean tree nesting with folders first and indent guides.
- **Lifted from Jira:** attribute sidebar.
- **Lifted from the owner's login sample:** split hero, PLAN/TRACK/KNOW, giant faded wordmark, glow buttons, small-caps eyebrow.
- **Rejected:** L2 Glass light theme (contrast at box edges, blur cost); rail A Unified and B Dual (cluttered, all workspaces visible); skeleton loaders; the rotating-arc loading circle; green-tinted dark surfaces; handles on text blocks; persistent theme preview side panel; red edge + pill overdue styling; timed/batched undo; email sign-in, self-signup and "Forgot password" on login; long-press drag on phone.

## PRD deltas (for bmad-correct-course)

Owner UX decisions that differ from the PRD. The spines follow the decision; the PRD and addendum need aligning via bmad-correct-course. Decisions are recorded in `.memlog.md`.

| ID | PRD item | UX decision |
|---|---|---|
| P1 | FR-50 — Today scoped to the current organization | Today defaults to the **current workspace**, with an **"All workspaces"** switch that widens to the whole organization. (Partial delta: default scope only; org-wide view stays reachable.) |
| P2 | FR-78 — KB tree inside the content box | KB tree stays in the **floating rail**; several folders may be open at once, each with an open-folder icon; the folder holding the open page is marked by an accent open-folder glyph only; the whole Knowledge section is collapsible. |
| P3 | FR-22 — block controls on hover/focus for blocks | **No hover handles on text blocks** (move with `Alt+↑/↓`); handles only on tables, images, code blocks, attachments and embeds. |
| P4 | Addendum A4 — completion micro-animation not adopted (backlog) | **Calm completion celebration reinstated**; reduce-motion shows the settled state. |
| P5 | Open Question 3 / addendum A3 — product name | **OQ3 resolved: NUCLEUS**; availability and trademark not yet checked. |
| P6 | FR-50 — Today lists due and overdue issues by project | Today has four groups by what needs you: Due, Needs you, Agents at work, Changed since you last looked (FEN-319). |
| P7 | FR-40 — no breadcrumbs in the issue view | The issue header shows "project / key", as a page shows its folder; it replaces the Back button (FEN-310). |

Not deltas: the bottom tab bar and the phone menu are compatible refinements of FR-80 / FR-81.

## Open Questions

| ID | Question |
|---|---|
| E2 | Settled: non-root admins create, reset and deactivate users within their scope in Settings › Users too. Root manages users there and opens the audit log in Settings. |
| E3 | Root sees completion or failure in Settings › Backups (FR-83). |
| E4 | Shortcut for expand/contract content box. |
| E6 | Loader delay threshold for in-app loads (post sign-in and wizard steps are decided). |
| E7 | Failed optimistic create: retry/discard treatment beyond Retry. |
| E9 | Read-only role: hide vs disable edit affordances. |
| E10 | Reconnecting banner timing; handling of edits typed while disconnected (the banner copy assumes they are kept). |
| E13 | Phone swipe gestures beyond board columns. |
| E16 | First-run wizard step copy (structure, Skip, step loader decided; copy as rendered is [DRAFT]). |
| E17 | Approve drafted copy (no access, no organization yet, changed item, failures, permission denied, login hero subcopy and error wording). Empty Today, AI banner and login card subline are approved. |
| E18 | Persistence of the rail Knowledge collapse (per user, per session, or none). Today's scope and group collapse reset on each visit. |
| E19 | Empty Today with work due in other workspaces: hint at "All workspaces" or stay silent? |

Closed on 2027-01-01 ([Owner decisions: v1 drawings](#owner-decisions-v1-drawings-2027-01-01)): **E11** Undo covers status changes, moves and trash (State Patterns → Undo; FEN-303); **E14** on a tablet the left rail and the right column start hidden (Responsive & Platform; FEN-307); **E15** the settings side menu (Component Patterns → Settings area; FEN-298).

Closed earlier (see `.memlog.md`): E1 phone placement of rail-only surfaces (now the phone menu), E5 Today quick-add project (project chip, default last-opened), E8 login error states, E20 login button label, E21 dark theme, E22 dense desktop list hit areas (drawn height kept, 44px hit areas into the inter-row space), E12 single-key letters for the attribute pickers (`A` assignee, `L` labels, `D` due date, with `S`, `T`, `P`; FEN-63).

## Assumptions index

Every `[ASSUMPTION]` tag in this file, in one place. Decided timings (sign-in sweep, completion celebration, loader line) are approved and no longer listed.

| Assumption | Location | Related ID |
|---|---|---|
| "New organization" is hidden, not disabled, without the create-organization permission | Component Patterns › Avatar menu; Key Flows › UJ-3 failure | FR-11 |
| Switching workspace lands on Today | Component Patterns › Switcher menu | — |
| Workspace shortcuts `⌘⇧1`, `⌘⇧2`… | Component Patterns › Switcher menu; Interaction Primitives | — |
| Content-box expand state persists per browser | Component Patterns › Content box expand | FR-79, E4 |
| `C` focuses quick-add (from mocks) | Component Patterns › Quick-add field; Interaction Primitives | — |
| `S` changes status (from mocks) | Interaction Primitives | — |
| Quick-add chip choice stays while the field keeps focus, then resets to the default | Component Patterns › Quick-add project chip | — |
| Quick-add chip picker is a bottom sheet on phone | Component Patterns › Quick-add project chip | — |
| Today group keys `←`/`→` on a focused header | Component Patterns › Today group | — |
| Done column shows the last 7 days, with "Show all done" | Component Patterns › Board card | — |
| Phone: attributes other than status, and previous / next issue, are in the issue's ⋯ menu | Component Patterns › Attribute sidebar, Header row (phone) | FEN-330 |
| Tablet: Sort and Group are in the ⋯ menu | DESIGN › Layout › Tablet | FEN-307 |
| Today keeps its "done today" footer | Component Patterns › Today row | FEN-253 |
| The created date follows the drawn "Updated … by …" where there is room | Component Patterns › Item meta line | FEN-310 |
| Lock for levels below, Issue attributes, Safe mode, Delete {level} and the no-level message keep their function at the places named | Component Patterns › Setting row, Custom attributes, Appearance and Accessibility; Settings & Inheritance | FEN-298 |
| Command palette is a row in the phone menu | Phone command access | FEN-93, FEN-330 |
| `⌘↵` sends a comment (from mock) | Component Patterns › Comment composer; Interaction Primitives | — |
| Slash menu trigger and behavior (assumption carried from the PRD) | Component Patterns › Slash menu | FR-22 |
| Link-to-issue picker scope is the current organization, all projects | Component Patterns › Slash menu | — |
| Save status briefly reads "Version {n} saved" after `⌘S` | Component Patterns › Save status | FR-66 |
| Non-AI pages show a lock badge in the tree and no banner | Component Patterns › AI banner | FR-38 |
| Users see only the settings levels they administer | Component Patterns › Settings level path | — |
| Login card heading "Welcome back" | Voice and Tone › Drafted copy › Login card | D21 (DESIGN) |
| "No organization yet" copy | Voice and Tone › Drafted copy | E17 |
| Skipping organization creation lands root on a "no organization yet" state, with Manage users → Settings › Users | State Patterns › No organization yet | FR-4 |
| "Create organization" from the no-org state continues to "Just me / A team" | State Patterns › No organization yet | FR-6 |
| Wizard Back uses the same loader beat | State Patterns › Wizard step change | — |
| Failed optimistic create stays as a row with a focusable Retry | State Patterns › Optimistic create | E7 |
| KB disabled hides Knowledge from the rail and tab bar | State Patterns › Empty KB / KB disabled | FR-14 |
| No-access state shows no switchers in the rail | State Patterns › No access yet | FR-8 |
| Read-only role: edit affordances absent rather than disabled | State Patterns › Link that leads nowhere | E9 |
| Sign-in error: no shake | State Patterns › Sign-in error | — |
| Sign-in error does not say which field was wrong | State Patterns › Sign-in error | — |
| Sign-in error clears the password and keeps the username | State Patterns › Sign-in error | — |
| Sign-in button unavailable until the lockout countdown reaches zero | State Patterns › Rate-limited | — |
| Loader delay ~300 ms before showing on in-app loads | Motion › Loader delay | E6 |
| The workout lands in Life because Life was the last-opened project | Key Flows › UJ-1 step 3 | — |
| A link picker adds the linked page | Key Flows › UJ-1 step 4 | — |
| New grants apply on the next sign-in or reload (no live push) | Key Flows › UJ-3 step 5 | — |


## Owner decisions: v1 drawings (2027-01-01)

The owner approved every drawing in [`mockups/v1-screens.html`](mockups/v1-screens.html) without changes: Today, List, Board, Issue, To check, Page, Choices, Search, Activity, Settings and Elements, with ten points that follow from them (FEN-314). The rules above and `DESIGN.md` carry them. Where an earlier owner decision below says otherwise, this one wins; that includes what FEN-255, FEN-256, FEN-266, FEN-270 and FEN-274 built.

1. Save version is in the ⋯ menu, also on the computer; `⌘S` stays.
2. An issue has no Back button; the path and `Esc` do the same.
3. Audit log and Trash are in Settings, not in the rail. The light and dark button stays in the rail.
4. Today is grouped by what needs you, not by project.
5. The next-step button says "Ready to check" when the next status is To check.
6. On the phone, Board and List switch with one button in the header; Sort and Group are in the ⋯ menu; the account is in the menu on the left.
7. Collapse all is in the Group menu.
8. List grows up to 1,440px and Today up to 960px; Board has no limit.
9. Long titles have the same colors on every line.
10. Screens show their title in the phone's header row; an issue or page keeps its large title, which moves there on scroll.

Decided with them: finished work the owner can see waits in **To check**; Accept moves it to Done, Send back to Todo with a comment. Undo covers status changes, moves and trash (E11). A tablet's side columns start hidden (E14). The phone's + asks each time. The glow and gradients, counts of zero, and the Edit button on pages stay.

## Owner decisions: content layout and history (2026-11-29)

Page titles, folder names and issue titles are limited to 50 Unicode characters. Page titles wrap long words; in the rail's tree a folder or page name that is cut off shows its full name in a tooltip on hover and focus, and one that fits shows none (one rule for both, FEN-164); every name is in the accessible name. The navigation rail and the page or issue side panel can be hidden independently and restored using buttons or keys (`[` and `]` in read mode since FEN-25, `L` and `R` before it; the earlier Cmd/Ctrl+Alt+Shift combinations are gone). Tables may use the available content width and scroll locally; prose stays readable. History compares a selected version with current by default or with another selected version. Editing focus follows the keyboard-navigation focus-line rule, with no mark around the title or content body.


## Owner decisions: FEN-8 to FEN-16 (2026-11-29)

The rules above carry these decisions, as later changed by FEN-19 to FEN-24 below. In summary: the issue and page content column keeps its left edge fixed and every block in it shares that edge (its width is now `{spacing.text-width}` for text, FEN-329). Editors open read-only. Screen headings draw no focus box. The Knowledge tree is re-spaced. Name fields stop at 50. Versions compare with names instead of ids. Issues and pages show created and updated date and time.

## Owner decisions: FEN-19 to FEN-24 (2026-11-30)

The rules above carry these decisions. The version diff is the whole page with changes marked in place. Hidden panels stay hidden across items and reloads. `L` and `R` (now `[` and `]`, FEN-25) toggle them in read mode; edit mode toggles by clicking only. Desktop issue and page views have one top row with the toggles equally inset.

## Owner decisions: FEN-25 to FEN-29 (2026-11-30)

The rules above carry these decisions. `[` and `]` replace `L` and `R`. FEN-26 introduced the glowing focus dot; FEN-175 supersedes it with the keyboard-navigation focus line, including on sign-in. The project list moves with the arrows and `J` / `K`. Filled sign-in fields look like typed ones, and what password managers draw on them is hidden.

## Owner decisions: grants core, BEN/FEN batch 2 (2026-12-04)

The rules above carry these decisions, with v0 scope. This section describes the settings screens as built. The v1 settings area (FEN-298, FEN-299, FEN-311) replaces their layout: the gear menu, the Level picker, the wording of the source tags, the row controls for statuses, types and labels, and the places of Trash and Password; what each one can do, and for whom, stays. Grants exist: root and admins add users in **Settings › Users** (reached from the no-organization state's **Manage users**), and grant or revoke Admin, Editor or Read-only on an organization, workspace, project or knowledge base in **Settings › Members** (for those who administer something in the organization). Members picks a level from those you administer, lists who holds a role there with what they inherit from above, and offers only roles up to your own. Root is never listed or offered. Root's Users list shows every account; another admin's list, and the people offered in Members, are only those holding a role somewhere they administer plus the accounts they added (owner decision, 2026-12-04): no username from another organization is ever shown to them. A signed-in user with no role sees **No access yet** (no longer a draft) with Sign out. Read-only hides Edit, rename, the tree's menu and drag, New in Knowledge, New project, quick add, Save version, Restore, Link page and link removal, and the status menus (status shows as plain text); a Knowledge section the user cannot read is hidden. Linking an issue and a page needs Editor on both, so the page picker offers only pages the user may edit. Controls wait while the user's roles load (a page just created opens in edit mode once they arrive); if they cannot be read, the controls show and the server decides. A refused command reads the roles again. **Password** (Settings → You, and the plain shell's account bar) changes your own password: current password, new password, confirm, with the policy under the new one; errors show in place under the fields and keep what was typed; success says how many of your other sessions were signed out (this one and your access tokens stay). In **Users**, **Reset password** shows on a row only where the server would accept it (root: anyone else; an admin: people whose every role is somewhere they administer, or accounts they added with no role yet); it opens a confirmation dialog with the new password twice and the note that the person is signed out everywhere while their access tokens keep working, and on success a status line above the list says how many sessions ended; focus returns to the row's button. **Deactivate** (danger button, BEN-76) shows on the same rows and asks "Deactivate {name}?": they are signed out everywhere at once and can't sign in, their access tokens end for good, their name, roles and assigned issues stay, and they can be activated again but then need new tokens. On success the status line says how many sessions and tokens ended, the row dims its name and says "Deactivated", and its button becomes **Activate**, which has focus and acts without asking. A refusal stays in the dialog and is announced. On a phone the row's buttons are at least 44px high. Members keeps a deactivated person in the list, marked, with Revoke, and doesn't offer them. The issue filter offers a deactivated person only while the filter already has them; the group by Assignee always shows their issues, and Move to… leaves out their column. Root sees a **Can create organizations** checkbox on every other row; others see "Can create organizations" in the row's details for holders. A holder sees **New organization** in the avatar menu and, with no organization yet, the no-organization state's **Create organization** (with **Manage users** only if they manage users); creating one makes them its Admin. **Settings** (FEN-52, FEN-56, FEN-57): the rail footer's Settings menu (phone: the avatar sheet's Settings group) opens one layout for every level: **Instance** (root), **Organization**, **Workspace** (the current one) and **Project** (when a project is open), each only for those who can read that level, plus Members and Users. A **Level** picker on the screen jumps between the instance, the organization, each workspace and each project the user can read. Sections: **General** (switches) and **New projects** (templates); a project level shows "No settings can be set at this level yet." Each setting row names the setting, says what it does, and states where its value comes from: **Set here** (or "Set here, overriding {level}"), **Inherited from {level}**, **Default**, or, with a lock icon, **Locked by {level}**, where the control is greyed, focusable and read-only (its accessible description carries the state). Admins see **Revert to inherited** on a value set here and **Lock for levels below** / **Unlock** (a pressed toggle) where a lower level could set the key; readers see "View only" and no actions. The **Knowledge base** switch (instance, organization, workspace; off by default, the first workspace's on) confirms before turning off: "Turn off the knowledge base?", saying its folders and pages are kept and come back unchanged; Knowledge then leaves the rail for everyone. **Statuses for new projects** and **Issue types for new projects** are lists edited in place: rename, category (statuses), move up or down, remove (never the last), **Add status** / **Add issue type**, then **Save** or **Discard**; the help text says changes affect only projects created afterwards. Phone: the name takes its own line, the category and order buttons below. A **project** level (FEN-42, FEN-58) shows the project's own lists, each section with a line of help. **Statuses**, in list order (by category, then rank), each with its category glyph, its name as a field (Enter or leaving saves, Escape puts it back), its category, Move up / Move down (only within its category, since lists group by category) and Delete. Below them, a name, a category and **Add status**. **Issue types** work the same way, without a category. **Labels** are listed by name, each with its color dot (named for screen readers), a name field and Delete. Below them, a name, the eight color dots as a radio group and **Add label**. Deleting a label asks first ("Delete label {name}?": every issue that carries it loses it). A refusal shows under its section and is announced: "{n} issues use {status}. Move them to another status first.", "A project keeps at least one Done status, so issues can be closed.", or a duplicate name. Non-admins see the lists without controls, under "View only". **Trash and Delete** (FEN-59) close the organization, workspace and project levels, for their admins.
- **Trash:** an organization's level lists its deleted workspaces, a workspace's its deleted projects, and the instance level (root only) the deleted organizations. Each row shows the name (with the project key), what it holds ("1 issue", or "2 projects, 5 issues, 12 pages") and "deleted by {name} {when}", with **Restore** and **Delete permanently…**. A permanent delete asks first, naming what is lost ("Flow and its 3 issues, statuses, issue types and labels are deleted for good"), and the delete button only works once the name is typed. Restore refusals show under the list: the workspace is in the trash, or the name was taken. "No deleted projects." when empty.
- **Delete {level}:** the button opens "Move {name} to the trash?", which says what goes with it and who can restore it. After the delete the app leaves: a project for its workspace's home, a workspace for the organization, an organization for the start screen. The last workspace can't be deleted ("An organization keeps at least one workspace").
Not built yet: the solo/team switch for Members.

### Phone command access (FEN-93)

Tap Menu, then **Command palette** (until FEN-330: the workspace avatar) [ASSUMPTION: the drawing doesn't show it]. The menu closes and the search field takes focus. Tap a result to open it, or type `>` and tap a command. Cancel returns focus to the Menu button. **Show shortcuts** opens the grouped list and Close returns there too. Add the touch action and observable result to [Phone acceptance](PHONE-PARITY.md) as each capability ships.
