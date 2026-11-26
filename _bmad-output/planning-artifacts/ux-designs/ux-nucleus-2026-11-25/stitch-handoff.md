# NUCLEUS — Google Stitch handoff

Source spines: `DESIGN.md` (visual) and `EXPERIENCE.md` (behaviour). Visual references: `mockups/key-*.html`.

## How to use

1. Open https://stitch.withgoogle.com and paste the **PROMPT** block below. Generate all seven screens at once, or one at a time: paste the PROMPT once, then each **per-screen follow-up** in turn.
2. Save everything Stitch produces (its `DESIGN.md` and the per-screen HTML) to `stitch-output/` in this workspace. Do not overwrite the spine files here.
3. **`DESIGN.md` and `EXPERIENCE.md` in this workspace win on any conflict** with Stitch output, as they do over the mocks. Treat Stitch output as a rendering aid, not a source of decisions.

## PROMPT

```text
Design NUCLEUS, a responsive web app (desktop-first, full phone parity) where one person's projects, issues and knowledge base stay connected, ready for a small team. Calm, owned, quietly premium; Linear-grade issues, Notion-grade writing.

BRAND
Name in uppercase: NUCLEUS. Line: "Your work has a home". Logo "Core N": a rounded single-stroke N whose diagonal runs through a glowing centre dot held in a small gap; mint gradient and glowing core at every size; wordmark beside it.

VISUAL SYSTEM
- Light "L1 Mist": pale mint room #EEF7F4 to #E7F2EE with soft glows; white boxes on jade-tinted shadows; ink #16191B; jade accent #0E9F8C (text #0B8575); control borders #74948C.
- Dark "Nucleus Dark": neutral near-black room #0E0F11 to #050506, one mint bloom; boxes #111214, cards #18191C; ink #ECEEF0; mint #3BE8B5; no green surfaces.
- Primary buttons: mint gradient #5BF2C4 to #16B98A with dark ink #03231A in both themes.
- Danger #D42A2F (dark #FF6B6E). Overdue = tint #FDF0F0 plus red relative due date.
- Status = colour plus shape: backlog dashed ring, todo empty ring, in progress half ring, review ring with dot, done filled tick.
- Type: system SF Pro. Surface titles heavy and tight (800, -0.035em, 40-52px, phone 30px) with a subtle gradient (#16191B to #155E54; dark #F6F7F8 to #C4F2E2). Keys, dates, counts in mono. Section labels in small caps (10.5px, +0.14em).
- Radii: boxes 24px, login 30px, cards/columns 13-18px, buttons and rows 12px; chips and avatars round.
- Glow: bright ONLY on primary buttons, FAB, quick-add field, done tick, checked boxes, completion; small glow on the avatar; everything else subtle.
- Density: airy on desktop, compact on phone.

LAYOUT (desktop)
Window inset 14px on the tinted room. Left: floating rail (260px elevated box): Core N + NUCLEUS with the org pill "Vipin's space" right-aligned; workspace card "Nucleus · 2 projects · 9 pages" on a mint hero wash; project dropdown "Build · BLD · 12 open"; nav Today (5), Search (⌘K), Activity; a collapsible small-caps "Knowledge" header over the tree: Brand (Logo usage, Voice and tone), Specs (Live updates spec, Architecture, Auth tokens), Skills (closed), Roadmap; footer: Trash, Settings, theme toggle at left; glowing avatar "VK" at right. Right: the elevated content box, same radius.

SCREENS
1. Login: one large rounded container. Left poster hero: lockup, small-caps eyebrow "YOUR WORK HAS A HOME", huge "PLAN IT / TRACK IT / KNOW IT" (KNOW IT in accent), Plan · Track · Know icon row, giant faded NUCLEUS. Right: Light/Dark/System switch; card "Welcome back" / "Sign in to continue", Username, Password with reveal, full-width "Sign in to Nucleus". States: inline error "That username and password don't match."; lockout "Too many attempts. Try again in 4 min."
2. First-run wizard: one centred 820px box on the room, stepper Root account › Organization › How you'll work. Step 1 "Set up the root account" (setup token). Step 2 "Name your first organization" with "Vipin's space", Back, "Skip for now", Continue. Step 3 "Just you, or a team?", "Open Nucleus".
3. Today: eyebrow "Wed · 25 Nov · Nucleus", title "Today", line "Five things in Nucleus. Two slipped, so they sit at the top of their project.", "All workspaces" chip with switch, "New issue". Glowing quick-add with project chip "Build BLD" and "due today". Collapsible project groups: Build (BLD-27 Fix token revoke flow, Yesterday, overdue; BLD-31 Wire SSE live updates, In progress; BLD-28 Draft settings layout; pending "BLD-…" "Saving"); Design collapsed "DSN · 2 · 1 overdue". Footer "1 done today · BLD-32 Reconnect with backoff". Giant faint NUCLEUS watermark. Empty: "All clear."
4. Board "Build": Board/List toggle, Filter, New issue; columns Backlog, Todo, In progress, In review (empty: "Nothing waiting on review"), Done (last 7 days, "Show all done · 14"). Cards: key, title, priority, labels, avatar, due; sub-issues "↳ BLD-31".
5. Issue BLD-31 "Wire SSE live updates": top bar Back (Esc), "4 / 12 in Build", J/K; Sub-issues 1/3 (BLD-32 Done, BLD-33 In progress, BLD-34 Todo); Linked pages; oldest-first timeline with agent comment "Vipin (Claude Code)" tagged AGENT; composer. Sidebar: Assignee, Status, Type, Priority, Labels, Due date, Parent. Undo toast.
6. Knowledge page "Live updates spec": path "Nucleus / Specs", AI banner "Only AI is expected to change this page.", quiet "Saved · 2 min ago" + ⌘S, 720px column, floating toolbar, checklist, code block with grip, issue chip BLD-31; Backlinks panel. State: slim "Reconnecting…" bar.
7. Settings for Build: level picker Instance › Vipin's space › Nucleus › Build; nav General … Danger zone; Members hidden while solo. Rows: own (no tag), inherited "From Nucleus", locked "Locked by Vipin's space", overridden with "Revert to inherited".

PHONE (below 600px)
No frame margin. Header avatar top right opens a bottom sheet (switchers, Activity, Trash, Settings, personal items). Tab bar Today · Projects · Knowledge · Search plus glowing FAB. Board one column at a time; issue attributes as a chip row.

ACCESSIBILITY
WCAG 2.2 AA both themes: text 4.5:1, controls 3:1; 2px focus outline with 2px offset everywhere; 44px hit areas; never colour alone; visible labels.

DO
Jade only for what is live; two floating boxes over a tinted room.
DON'T
Grey shadows or frosted glass; glow on nav, chips or cards; red edges or titles for overdue; white text on mint; watermark outside Today; handles on text blocks; skeleton loaders; breadcrumbs.
```

## Per-screen follow-up prompts

Use after pasting the PROMPT above, one per generation. Ask for light (L1 Mist) and dark (Nucleus Dark) each time.

**1 · Login**
```text
Generate screen 1, Login, in light and dark. Split poster hero inside one 30px-radius container over a 20px room margin; sign-in card on the calmer right half with the Light/Dark/System switch top right. Show three states: at rest, invalid credentials ("That username and password don't match." under the fields, password cleared), and lockout ("Too many attempts. Try again in 4 min.", button unavailable). Only the Sign in button glows.
```

**2 · First-run wizard**
```text
Generate screen 2, First-run wizard: three frames in the app's own room with one centred 820px box (no rail, no watermark). Step 1 root setup with the one-time setup token; Step 2 "Name your first organization" with "Vipin's space", Back, quiet "Skip for now" and Continue; Step 3 "Just you, or a team?" with Just me / A team and "Open Nucleus". Stepper in the box header; only the primary glows.
```

**3 · Today**
```text
Generate screen 3, Today, desktop with the full floating rail. Show: default (current workspace Nucleus, Build open with overdue BLD-27 pinned and tinted, pending BLD-… row, Design collapsed); "All workspaces" on (workspace groups Nucleus and Life, project Home with LIFE-9, LIFE-14 "Today's workout: squats", LIFE-11); empty state "All clear." with "Nothing due today, nothing overdue. Your work is where it belongs."; and the phone version with the avatar sheet open.
```

**4 · Board**
```text
Generate screen 4, the Build board, desktop plus phone. Five equal columns on 18px-radius tinted panels; avatar-only cards; In review empty but kept as a drop target with "Nothing waiting on review"; Done limited to the last 7 days with "Show all done · 14"; overdue BLD-27 tinted with a red date. Phone: one column at a time with status tabs, next column peeking, page dots, tab bar and FAB.
```

**5 · Issue view**
```text
Generate screen 5, issue BLD-31 "Wire SSE live updates", full screen in the content box with no breadcrumb. Main column: mono key line, gradient title, meta "Created 18 Nov by Vipin", description, Sub-issues, Linked pages (Live updates spec, Architecture), oldest-first timeline with the agent comment from "Vipin (Claude Code)", composer. 316px attribute sidebar. Also show the Undo toast bottom centre and the phone version with the attribute chip row.
```

**6 · Knowledge page editor**
```text
Generate screen 6, the Knowledge page "Live updates spec" with Specs open in the rail tree (Specs folder glyph and the page in accent, no row highlight). Show the AI banner, save status with ⌘S and width toggle, selected text with the floating toolbar (Bold, Italic, Link, Code, Highlight, Issue), a checklist with checked glowing boxes, a callout, a TypeScript code block showing its grip, and the Backlinks / Links out panel. Second frame: the slim Reconnecting bar.
```

**7 · Settings**
```text
Generate screen 7, Settings scoped to project Build, General section. Level picker on top, section nav on the left, three-column setting rows: Project name "Build" and Issue key "BLD" own (no tag); Default view "Board" and Done column "Last 7 days" from Nucleus; Week starts on "Monday" from Vipin's space; Time zone "Asia/Kolkata · IST" locked by Vipin's space; Default assignee "Me · Vipin" overriding Nucleus with "Revert to inherited". Add the avatar menu open from the rail footer.
```
