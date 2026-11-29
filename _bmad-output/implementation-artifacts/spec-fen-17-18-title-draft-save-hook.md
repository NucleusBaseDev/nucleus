---
title: 'FEN-17–18: Stale title draft and shared save-on-leave hook'
type: 'bugfix'
created: '2026-11-30'
status: 'done'
route: 'oneshot'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** A title draft that makes no real change (such as an added trailing space) stays pending, so after a rename elsewhere, leaving the field sends the old title back over the newer one (FEN-17). The page body, issue description and title field each register the same save-when-hidden listeners (FEN-18).

**Approach:** Never send a draft that matches, once trimmed, the title the user started editing from; a real edit still saves. Move the listeners into one hook used by all three, with behaviour unchanged. The owner asked for both to be fixed together, committed, pushed, then backed up and deployed to production.

</frozen-after-approval>

## Implementation Notes

- `ItemTitle` remembers what a draft is a change to (`began`): the stored title when typing started, or a newer stored title the draft has since matched. A draft equal to it, once trimmed, is not sent; the draft stays in the field so typing carries on.
- Accepted limit: typing the starting title back after a rename elsewhere counts as no change, so the newer name stays. Nothing announces an outside rename while a draft is open; further typing that makes a real change saves over it.
- `ui/useSaveOnLeave.ts` holds the pagehide, hidden and unmount saves for the page body, the issue description and the title.

## Review Triage Log

- Blind: a draft that matched a newer name could overwrite the next rename. medium, reproduced by a failing test; patched.
- Blind: typing the starting title back after an outside rename is dropped. low; rejected, it follows the intent; recorded as an accepted limit.
- Blind: nothing announces an outside rename while a draft is open. low; rejected, rare and needs new UI.
- Blind: the stored-title comparison was untested. low; covered by the new rename test.
- Blind: untested paths. low; added edit-mode-end and keepalive tests; page titles run the same code.
- Blind: no browser test with a second client. low; rejected, the unit tests drive the same value path.
- Blind: replacing the hook's function was untested. low; added.
- Blind: hook comment unclear and nested useCallback. low; patched.
- Blind: component comment omitted the exception. low; patched.
- Blind: implementation notes empty. low; filled in.
- Code review: `began` never reset after a save. false: `commit` clears the draft after each save, and a test puts back an earlier name.

