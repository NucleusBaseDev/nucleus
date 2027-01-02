# Phone acceptance (FR-81, FEN-93)

Keep this inventory beside [Experience](EXPERIENCE.md). When a web feature lands, add its spec, touch action and expected result in the same change. Names below are files in `web/e2e/`. Run them in the existing Pixel 7 `phone-touch` project. For example, run `scripts/dev.sh e2e web/e2e/phone-frame.spec.ts --project phone-touch --repeat 1` against the current build.

Use `activate(locator)` for a tap on touch projects and a click elsewhere. For gestures use real touch events. Keep text entry, paste fixtures, native select and file chooser input, API setup and separate keyboard assertions where needed. Exercise the visible effect of agent and server operations through the app. The browser owns installation prompts and native pickers. This inventory identifies checks, not the result of any one run.

| Requirement | Spec | Phone action and observable result |
| --- | --- | --- |
| FR-1, FR-2 | Excluded by FR-81 | Binary installation and direct HTTPS |
| FR-3 | auth.spec.ts | Submit a setup token, see invalid-token feedback and create root. |
| FR-4, FR-8 | grants.spec.ts | Open Users before creating an organization, add a user and see duplicate-name feedback. |
| FR-5, FR-6 | auth.spec.ts | Continue through onboarding or skip and create an organization later. Verify the destination. |
| FR-7, FR-82 | auth.spec.ts | Sign in and out, reveal a password and switch the login theme. |
| FR-9 | phone-frame.spec.ts, grants.spec.ts, deactivate.spec.ts | Change the signed-in password and reset another user’s password. Sign in with the reset password. Deactivate another user from their row, confirm, and activate them again. |
| FR-10, FR-12, FR-13 | grants.spec.ts, phone-frame.spec.ts | Grant Read-only, inspect Members for hidden root, open shared content without write actions, revoke and verify lost access. |
| FR-11 | grants.spec.ts | Toggle permission to create organizations on and off in Users. |
| FR-11 | organizations.spec.ts | From the avatar in the menu, switch to another organization and back: each opens at the workspace used last there. Scroll a long list. With one organization there is no list. |
| FR-14 | workspaces.spec.ts, settings.spec.ts | Create and switch workspaces, turn off Knowledge with confirmation and check the saved value. |
| FR-15 | issues.spec.ts | Choose New project from the project menu and open the new list. |
| FR-16 | settings.spec.ts | Save a status template and check the statuses copied into a new project. |
| FR-17, FR-18, FR-19 | settings.spec.ts | Open workspace settings, reset an override, lock above and see the locked source and disabled switch below. |
| FR-20, FR-21 | trash.spec.ts | Confirm deletion, restore containers and confirm a project purge by name. |
| FR-22, FR-24 | editor.spec.ts | Tap into a continuous document, insert a quote from the slash menu and format text. Check touch height and horizontal overflow. |
| FR-23 | editor.spec.ts | Enter Edit by touch and type. Check caret transitions with and without reduced motion. |
| FR-25, FR-27 | files.spec.ts | Tap Image or File in the slash menu, supply a file and verify the reloaded image or downloaded filename. |
| FR-25 | files.spec.ts | Tap an image in a page, a description and a comment to open it full size. Tap for its real size, pinch to zoom, drag with one finger and close it. Check the 44 px Close button and that the page behind did not move. While editing, a tap selects and the image’s button opens it. |
| FR-26 | editor.spec.ts, files.spec.ts | Paste a video URL, tap Play and check the player URL with the external request stubbed. Verify video upload refusal. |
| FR-28, FR-29 | paste.spec.ts, tokens.spec.ts | Enter Edit, paste Markdown or HTML and inspect saved blocks. Open Markdown written through MCP and check the rendered section. |
| FR-30 | mermaid.spec.ts | Switch between source and diagram, then open the error’s Edit source action. |
| FR-31, FR-32, FR-33 | kb.spec.ts, tokens.spec.ts | Open the drawer, expand a folder, select a page and use tree menus to create, rename and move items. The keyboard test also covers arrow navigation. |
| FR-34 | links.spec.ts | Open a backlink card and add or remove explicit links. |
| FR-34 | links.spec.ts | Type `[[` and `@` in a page, a description and a comment, then tap a suggestion. Check its touch height and that it stays on screen. |
| FR-35, FR-38 | tags.spec.ts, templates.spec.ts | Save a folder purpose, mark Non-AI and check the inherited tag on a page. |
| FR-36 | templates.spec.ts | Mark a page as a template and choose it to create another page. |
| FR-37, FR-65 | tokens.spec.ts | Expand Skills and open the same page returned by skill_get. |
| FR-31, FR-39 | phone-add.spec.ts | Tap + on every screen. Add an issue, also to another project, and open it from the message. Add a page to the open page's folder and to Home. With read access only there is no +. Check that five items fit at 320 px, that nothing covers the content, and that an open keyboard takes the place of the tab bar. |
| FR-39, FR-40 | phone-frame.spec.ts, filters.spec.ts, large-projects.spec.ts | Tap + and New issue, verify input focus, submit a title, open its row and use Back to recover the list. In a project of 1,200 issues, tap Next issue in the ⋯ menu and verify the position and the counts. |
| FR-41 | attributes.spec.ts, issues.spec.ts | Pick an assignee and label, change status and open the attributes from the ⋯ menu. |
| FR-42, FR-43 | subissues-links.spec.ts | Open a child, return to its parent and manage typed links. |
| FR-42, FR-46 | nesting.spec.ts | Read nested rows at the indent; tap a parent's arrow to hide and show its sub-issues. |
| FR-44, FR-45 | catalog.spec.ts, settings-order.spec.ts | Save project statuses, types and labels and inspect the catalog; drag a status into place with a finger. |
| FR-46 | board.spec.ts | Swipe columns, hold a card for its menu and drag to a tab. Sorted by Manual, hold and drag a card within its column. |
| FR-47 | filters.spec.ts, project-looks.spec.ts | Tap Filter, and Sort and Group in the ⋯ menu, and verify the remembered view. Take a filter off with its chip. |
| FR-81 | phone-add.spec.ts | Open every menu and picker and check that each row is 44 px high and none reaches over another. |
| FR-48 | comments.spec.ts | Post a comment, trash it and undo. Check the activity and agent author. |
| FR-49 | custom-attributes.spec.ts | Define attributes, verify values and delete a definition with confirmation. |
| FR-50, FR-51 | today.spec.ts, today-groups.spec.ts | Sign in to Today, turn on All workspaces in the ⋯ menu, change a status in place and undo it. |
| FR-52, FR-53 | search.spec.ts | Open Search, filter by kind and project and open a matching result. |
| FR-54, FR-55 | phone-frame.spec.ts | Open Command palette from the menu, cancel to restore focus, select a page and run Show shortcuts. Toggle single keys and reload. |
| FR-56, FR-57 | tokens.spec.ts | Create and copy a token, use it over MCP, check last use and revoke it. |
| FR-58, FR-59, FR-61 | tokens.spec.ts | Open an agent-created issue and an agent-edited page from the list and tree. Check the description and section content. |
| FR-60 | kb.spec.ts, history.spec.ts | Reload from a stale-write notice and open the rejected draft in History. |
| FR-62 | tags.spec.ts, tokens.spec.ts | Apply the Non-AI tag, inspect inheritance and check that refused agent creation leaves the tree unchanged. |
| FR-63 | comments.spec.ts, activity.spec.ts, history.spec.ts | Check the client label in the timeline and use Activity to open and restore a version. |
| FR-64, FR-69 | tokens.spec.ts, trash.spec.ts | Restore an agent-trashed page and check the empty trash. Verify recovery after a folder purge. |
| FR-66, FR-67 | history.spec.ts | Tap Save version, compare and restore. Reload after a live change and inspect the recovered version. Diff refinements remain in FEN-102. |
| FR-68 | settings.spec.ts | Open level settings and inspect the read-only retention value at instance level. |
| FR-70 | activity.spec.ts | Filter the feed, clear it, open a result and revert a change. |
| FR-71 | audit.spec.ts | Open Settings › Audit log and find sign-in and organization creation events. |
| FR-72, FR-73, FR-75 | settings.spec.ts | Choose a workspace preset, switch the preview to Dark, apply, reload and reset to the inherited defaults. |
| FR-74 | settings.spec.ts | Save a workspace name, switch Allow project logos, upload a logo, verify it in the menu, and remove it. |
| FR-76, FR-77 | phone-frame.spec.ts | In Settings › Appearance, choose Dark and enable safe mode. Reload to check persistence. |
| FR-78, FR-79, FR-80 | phone-frame.spec.ts | Cross the 600 px breakpoint, check full width, open and close the drawer, verify focus and navigate by the visible bottom bar. |
| FR-81 | phone-frame.spec.ts, pwa.spec.ts | Navigate by touch. Check standalone launch metadata, icons, authenticated start and shell caching under FEN-94. |
| FR-83 | settings.spec.ts | Open Backup, start a local backup, verify completion and check the S3 configuration form. No external storage is contacted. |
| FR-84 | Excluded by FR-81 | Command-line restore |

The separate five-screen visual sign-off is FEN-100. The Post-v0 tasks and Open issue order pages in Nucleus track release work. A reference to an unshipped action above records scope and does not count as a passing check.
