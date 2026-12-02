# Nucleus deployment readiness

The candidate contains organization schema migrations 0009 and 0010. The previously reported VM version is `94b8264`; the deployed process and the VM architecture have not been independently checked. The repository's deployment script uses SSH, which the owner has asked the agent not to use.

## Local evidence

- The Go suite, 327 frontend tests, lint, typecheck, and build passed. The owner ran the browser suite: 360 tests passed, 28 were skipped, and two new cases initially failed because the test used the wrong navigation locator. The owner reported both cases passed after the test-only correction.
- A disposable local rehearsal used a binary built from baseline `94b826427342318fd6842b4e403f08e92254474f`. The candidate upgraded an organization database from schema 8 to 10. The baseline binary restored a pre-upgrade backup and served its organization; it rejected the candidate's post-upgrade backup because the schema was newer. This tests the mechanism locally; it does not verify any production backup or VM state.
- A pre-existing issue remains: if browser storage deletion fails during sign-out, an old queued command may remain available to replay on a later sign-in. This was recorded in `deferred-work.md` and has not been fixed by this change.

## Before deploying

1. Confirm the VM architecture, domain, active binary version, service health and the intended non-SSH transfer/access mechanism. The local candidate built by this work targets Linux x86-64.
2. Stop writes, retain a copy of the existing binary, and create a backup set using the existing binary. Keep an independent protected copy. Verify its manifest and perform a restore check in a separate empty data directory before relying on it. Follow the backup and restore guidance in the repository README; the set contains private keys and application data.
3. Retain the new candidate and checksum, then install it with the VM's existing service configuration. Start the service and check its reported version, logs, HTTPS health endpoint, sign-in and representative page/issue reads and writes. This step has not been performed.

## Rollback

The older binary rejects schema 10 databases; replacing only the binary is insufficient. If rollback is necessary, stop the service, preserve the upgraded data directory for investigation, restore the verified **pre-upgrade** backup into a separate empty data directory using the previous binary, reinstate that binary, and start the service against the restored data. Verify health, authentication and representative records before resuming writes.

Restoring the pre-upgrade set discards application writes made after the backup. Preserve the upgraded data directory and agree on handling those writes before restoring. Do not remove either the old data or backups until recovery has been verified and the owner no longer needs them.
