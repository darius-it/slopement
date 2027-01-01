# Client fixes handoff — PR #72

Priority 1 of 3: the big Features release starts with [client fixes #72](https://github.com/darius-it/slopement/pull/72) on `improve/client-fixes`. [Native calls #71](https://github.com/darius-it/slopement/pull/71) and [integrations #81](https://github.com/darius-it/slopement/pull/81) come later in that order. This is a draft handoff, not a merge recommendation. See the [successor workflow](handoff-workflow.md).

## Status, 2026-12-30

Everything below was built and checked by automated tests against fake servers, and by reading rendered screens. **None of it was tried with a real homeserver, a second client, Linux, Windows or a phone**: that is what is left before Ready.

| Issue | State | Still to check by hand |
| --- | --- | --- |
| #78 unread chats | Done. A chat with unseen messages always shows a dot and a bold name, also with notifications off or set to mentions only. | With Element on the same account: a new message shows at once, survives a restart, clears after reading on either side. |
| #43 Search/Find, #73 emoji in edits | Done, from the two WIP branches, with the held stale-input case (Delete, then Tab at once) fixed. | Both Back paths and an IME on real keyboards. |
| #76 delete on empty edit, #77 copy the picture | Done. | Copying on Linux and Windows. |
| #79 paste crash | **Unconfirmed.** Never reproduced; the report names no platform. The clipboard is no longer read while a frame is being built, a likely cause on Linux. | Paste a picture on Linux (X11 and Wayland); ask the reporter for a log. |
| #75 ordered sends | Done, written anew from the issue (the held checkpoint was not available): `matrix/sendqueue.go`. Not kept across a restart, which stays with #41. | Turn the network off, send, turn it on, in a plain and an encrypted room; read the order on a second client. |
| #74 captions | Done, on that queue. The words of a picture can be edited too. | How Element, FluffyChat and Element X show it, plain and encrypted. |

A choice to review: while a chat is focused, visible and at its end, messages that arrive are now marked read at once (`readAlong`, `app/readmark.go`). Before, reading along sent no receipt. This is also the receipt #35 was missing; whether it quiets Element X on a phone needs a test, and a push already sent will still arrive.

Older reports, none closed by this branch: #6 (needs FluffyChat/Sable on one account), #14 (the KWallet prompt itself remains), #28 and #30 (no way to reproduce yet), #29 (approved, not started: Historical Rooms is a feature of its own), #32 (recheck with the receipts above), #68 (the updater is built for Windows as well; needs an update tried there), #69 (two causes fixed, the original loss not confirmed). #80 waits for approval.

Found on the way, not fixed: a message that is only a direct link to a `.jpg` or `.png` shows a placeholder that never loads the picture (`content` in `app/convert.go`).

The sections below are the original handoff, kept for its reasons and checks.

## What was in this branch before

The code checkpoint is `e78aba5f1a396e562a3a3c2583959fcb622950be`. It includes #42 (private note/nickname fields), #44 (short-window composer), #51 (search accessibility), #65–#67 (reader markers, wide images, emoji input), #70 (cold-start/read intent), and the verified parts of #60 (shortcuts) and #69 (status). Reply stills and profile/switcher fixes are also included. Independent review, tagged Go build/vet/full tests and focused races passed on that code checkpoint. Native notification timing, physical keyboard/IME and the original #69 loss report remain unverified.

## Priority for the Features release

**P0 — [#78 missed unread chats](https://github.com/darius-it/slopement/issues/78), first release blocker.** The reporter found unread chats in Element that Slopement did not highlight, so do not assume this is just a color problem or already solved by #70. Reproduce on current #72 using a disposable test account and a second client. Check that a new unseen message immediately shows in Chats even with notifications off, stays visible across navigation/restart, and clears only after a valid read. Compare the unread state with its visual cue; keep navigation from acknowledging unseen messages.

- **P1 — user-reported fixes and small features.** Triage [#79](https://github.com/darius-it/slopement/issues/79) next: reproduce the image-paste crash and preserve the draft. Then take [#77](https://github.com/darius-it/slopement/issues/77) (copy the actual image, not the link) and [#76](https://github.com/darius-it/slopement/issues/76) (confirm deletion when an edit is emptied, including optional reason; cancel must not discard the edit). Continue #73 emoji editing and #75 ordered sends; verify #74 captions on the accepted #75 queue. Review #43 Search/Find in parallel; it already has a checkpoint. Preserve and verify the user-facing fixes already in #72 rather than reimplementing them.
- **P1 triage — older manual reports are not forgotten.** #6 status, #14 wallet, #28 federation, #29 Historical Rooms, #30 thread typing, #32 receipts, #35 duplicate alerts, #68 Windows updater and #69 original status loss get a specific next check. Fix confirmed in-scope problems; keep unreproduced, device-dependent or held items visibly open with what is missing. Read the latest issue threads. Jitsi #17 and Etherpad #18 stay high priority within the later integrations lane, not in #72.
- **P2 — other existing follow-ups.** Prefer actionable draft/recovery (#40/#41) and useful small approved work over speculative parity. Approval-dependent work and native QA are not permission to guess or skip evidence. [#80](https://github.com/darius-it/slopement/issues/80) is a tentative toggleable recent DM/room section in Rail, not permission to remove layouts; scope and approval first. Keep broad automatic ideas for later.

## Reuse the checkpoints

| Work | Recover from | Next check |
| --- | --- | --- |
| #43 Search/Find | [`wip/slopement-search-43`](https://github.com/darius-it/slopement/tree/wip/slopement-search-43), `e6c60247dd2f2ea8474ed88ce94ee91077e528e2` | The standalone fix passed; the port has not passed final review. Check stale query/failed refresh, thread drafts and both Back paths without sending unintended receipts. Reuse #70's navigation coordinator. |
| #73 emoji editing | [`wip/slopement-emoji-73`](https://github.com/darius-it/slopement/tree/wip/slopement-emoji-73), `c2655e628fc8f60225908b32397c7654ac6a776b` | Held: rapid Delete then Tab can use stale editor input. Verify inline and compact Save/Send, caret inside URLs, normal shortcode completion, draft isolation, and actual Matrix formatting. |
| #75 ordered sends | Held checkpoint retained locally; ask the maintainer for the restricted handoff and fixtures. | Verify per-room order, duplicate prevention and safe retries across reconnect, shutdown and account reopen. Recheck current encryption policy and recipient state at dispatch. No plaintext fallback. |
| #74 image captions | Separate caption delta retained locally; ask the maintainer for the checkpoint. | Apply only to an accepted #75 queue. Verify a single captioned image, text above it, and text-first ordered fallback for multiple images. Do not use the old combined outbox tree. |
| Remaining #39 follow-ups | [Issue board](https://github.com/users/darius-it/projects/2/views/2) | #29 Historical Rooms needs a safe read-only/archive split and review; #6/#14/#32/#35 need cross-client, native or rendering checks; #40 needs an isolated crash/reopen test that reaches persistence assertions. #22/#36 already closed. #28/#30 lack a repro. Keep approval-dependent #41/#46/#49 and native QA open; do not infer closure from a narrower fix. |

Fetch the existing draft and WIP refs into a clean checkout. Review the two WIP changes separately before applying either; they share app files and neither is approved for merging. Keep #75/#74 and other held work distinct from delivered fixes. Verify the final native build, UI and package as described in the [successor workflow](handoff-workflow.md); then update the changelist and board and mark the draft Ready only when its agreed scope is verified. The unused web typecheck had identical baseline errors and did not verify the native app.
