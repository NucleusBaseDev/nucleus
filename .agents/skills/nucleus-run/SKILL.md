---
name: nucleus-run
description: Run the whole Nucleus flow in order - file new issues, fix and ship the batch, deploy only if the owner asked, and record decisions and release notes in the KB. Use when the owner asks to take work end to end ("file and fix", "do the whole thing", "run the process") or names issues and wants them shipped.
---

# Nucleus run

Runs the same way on Claude Code and Codex (Cursor later). It runs the other
Nucleus skills in order and adds nothing of its own; each step follows that
skill's rules, including when to stop and ask, and hands its heavy steps to
the subagent roles those skills name (`nucleus-scout`, `-builder`,
`-triage`, `-triage-deep`, `-reviewer`, `-recorder`).

Run it in a session on the everyday model at medium (KB "09 Model and
effort guide"): the roles bring in the large model where it pays off.

1. **Issues**: `nucleus-issue` for anything the owner described that isn't
   filed yet. Only files: `nucleus-fix` step 2 normalises the batch, once.
2. **Fix**: `nucleus-fix`: select (or confirm the batch; at selection show
   its recommendation of up to three recurring `flaky` issues, which the owner
   adds or not), normalise, clarify, claim, build, review, `dev check`,
   `dev ship -m` (commit, reuse the gates that passed, push, CI), close. Skip fix's step 9 report: its
   facts go into the run report (step 5). Issues the owner sent back from To
   check come before new work.
3. **Deploy**: `nucleus-deploy`, **only** if the owner asked to deploy for
   this run. Otherwise skip, and say the batch is not deployed.
4. **Record**: `nucleus-kb` for lasting decisions and process changes that
   steps 2 and 3 didn't already record.
5. **Report**: one summary for the whole run: issues and statuses, what the
   owner should check (the issues in **To check**, which only they move to
   Done), the
   commit or PR, each issue's Usage line, the test results, the deploy (or
   "not deployed"), KB pages
   written, issues filed (including process issues), and anything the owner needs to do.

Run no background agent (a review, a fork, a builder) while `dev check` or
`dev ship` runs: the load makes e2e time out (AIO-16).

Stops for the owner, from the skills it runs: questions on a feature or
unclear issue, a rebase conflict, a design problem found while fixing a bug,
any deploy, and anything destructive.
