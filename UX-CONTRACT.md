# Nucleus UI contract

The [experience spine](./_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md) owns the product's behavior and takes precedence. The [visual spine](./_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md) owns appearance. This map locates existing implementations and their evidence; it does not supersede either spine.

| Capability | Canonical owner | Source of truth | Allowed variants | Verification |
|---|---|---|---|---|
| Select/Listbox | Radix DropdownMenu radio and existing Radix menu primitives | Experience spine, Menus | Authored picker and menu | web/e2e/editor.spec.ts; web/e2e/issues.spec.ts |
| Form | Feature forms with useCappedField and inline errors | Experience spine, State Patterns | Create, edit, filter | web/e2e/editing-layout.spec.ts; web/e2e/links.spec.ts |
| Scrollbar | web/src/ui/shell.css and theme tokens | Visual spine, Scrollbars | Native geometry and panel gutters | web/e2e/issues.spec.ts |
| CRUD | KB and issue routes and data hooks | Experience spine, Key Flows | Per-workflow create and edit destinations | web/e2e/issues.spec.ts; web/e2e/kb.spec.ts |

## Workflow evidence

Issue creation and status changes use the issue data hooks, show pending states, and preserve failure recovery; see `web/e2e/issues.spec.ts`. Page editing and links preserve drafts and explain failures in place; see `web/e2e/editing-layout.spec.ts` and `web/e2e/links.spec.ts`. Permissions are enforced by the server command pipeline (`internal/access` and `internal/pipeline`) and surfaced according to the experience spine; UI visibility is not an authorization boundary. Code-language selection uses the established Radix radio-menu primitive because Radix Select injects an inline style that violates the application CSP. Its popup uses theme tokens and retains unknown stored values. Issue tests exercise create, read, and status update plus failure recovery; they do not claim full CRUD coverage. The current v0 product is English-language and uses existing locale behavior. Table selection, date pickers, and a global toast provider are not declared as canonical capabilities by this slice.


### Interactive HTML blocks

Pages and issue descriptions share an HTML block. Its source is edited and saved like other blocks; in edit mode, Run preview explicitly opens an isolated preview, Refresh preview runs the latest source, and Close preview stops it. In live read mode the current HTML renders automatically, with source and editing controls hidden. Both previews can run scripts and request external resources, so opening a page or issue may contact external services. History previews and diffs show source without executing it. Block handles provide move and delete actions in edit mode.

Live read previews expand and shrink independently with their rendered content, including after asynchronous changes and width reflow, so vertical scrolling belongs to the page or issue. Intrinsically wide content can scroll inside its preview. If a preview navigates to a non-cooperating site, the last measured height remains available as a fallback.
