# Slopement successor workflow

**Handoff only:** work and notifications are parked. Resume implementation only when the owner asks the successor to take over. No new PR, worker or watchdog was started for this handoff. Recheck GitHub and the active Kanban board at takeover rather than trusting old counts.

## Delivery order

1. **Features release:** [#72](https://github.com/darius-it/slopement/pull/72), `improve/client-fixes`. [Client handoff](handoff-client.md). **#78 first.** Clear actionable human-reported and existing automatic issues using verified fixes; finish small approved features and collect blockers explicitly. Calls and providers are not part of this release.
2. **Native calls:** [#71](https://github.com/darius-it/slopement/pull/71), `feat/slopement-call-security`. [Calls handoff](https://github.com/darius-it/slopement/blob/feat/slopement-call-security/docs/handoff-calls.md). One-to-one encrypted Linux voice first; leave the unverified path disabled.
3. **External integrations:** [#81](https://github.com/darius-it/slopement/pull/81), `improve/17-18-external-rooms`. [Integrations handoff](https://github.com/darius-it/slopement/blob/improve/17-18-external-rooms/docs/handoff-integrations.md). Port Jitsi/Etherpad after the earlier work; resolve the current conflicts with `main`. No Link-room scope without separate approval.

Once authorized to resume, continue to the next lane automatically after the current lane's verified handoff. Respect release/merge permissions: a worker finishing is not approval to merge, publish a tag/release, or install. Keep using the existing draft PRs.

## Resume without losing work

- Before starting, review and pull the owner's Hermes settings, memories and skills from their sync repository (identified in the local handoff), for the intended profile. Check local edits first; preserve and reconcile divergences. Do not overwrite local changes, copy credentials, or bypass approvals. Review `AGENTS.md` and the target branch's `CONTRIBUTING.md`; record required approval on feature issues.
- Use one isolated worktree and one owner per change. Pin the live PR head and fetch named WIP checkpoints; recover saved patches instead of restarting. Do not mix the dirty personal checkout, local notes, credentials or security-held work into public branches. Ask the maintainer for private checkpoints named in the handoffs. Keep exact bases, trees and completed test evidence; a finished review can still be a HOLD.
- Use the internal Hermes `slopement-pr-finish` board for agent work, discoveries and speculative ideas; **do not flood GitHub with new `automatic` issues**. Keep manually filed issues visible on [Project 2](https://github.com/users/darius-it/projects/2/views/2). Work existing high-value automatic cards too; retain their provenance and use the existing tracker instead of filing duplicates. File public follow-ups only when asked or approved.
- When authorized to restart, check Kanban **every 15 minutes**. Inspect recent outcomes and dependencies for blockers, timed-out/crashed workers, missing checkouts and stalled ready tasks. Prefer a cheap bounded check, silent when nothing changed; restore the exact checkpoint and route the smallest retry/review rather than restarting all tasks. Keep security holds until reviewed replacements pass, and ask the owner only for genuine permission/input. A parked task is intentional. Use a verified destination for one final completion notice, not a notice per worker.

## Finish and clean up

- Add a short Unreleased changelog entry per user-visible change. On the exact combined head run `go build -tags goolm ./...`, `go vet -tags goolm ./...`, `CGO_ENABLED=0 go test -tags goolm -count=1 ./...`, and the relevant UI renders, desktop builds and mock Linux package smoke. Use isolated mock/loopback test data; report device and receiving-client gaps. An empty CI list is not a pass.
- Publish only the reviewed diff to the intended PR branch. Verify the remote head, changelist, draft/Ready state, and mergeability against current `main`. Update the board based on verified delivery, not worker statuses. Keep unresolved, duplicate, out-of-scope and device/approval-dependent issues explicit; do not close them just to clear columns.
- After the work described by a lane's handoff is verified complete, carry forward any remaining notes and remove that handoff during reviewed cleanup. Retain or relocate the shared workflow until all three lanes are done. Archive long-merged unused branches under `archive/` only after verifying their exact tips are on `main` and no open PR uses them. Preserve commits, active WIP and unmerged branches. The branches for merged #39, #63 and #64 are already archived. No force-push, release tag or history rewrite as cleanup.
