# External integrations handoff — PR #81

Priority 3 of 3, after [client fixes #72](https://github.com/darius-it/slopement/pull/72) and [native calls #71](https://github.com/darius-it/slopement/pull/71). Reuse [open draft #81](https://github.com/darius-it/slopement/pull/81) on `improve/17-18-external-rooms`; do not mix either provider into the other PRs. See the shared [successor workflow](https://github.com/darius-it/slopement/blob/improve/client-fixes/docs/handoff-workflow.md).

## Branch and scope

`c0cdb14c14614c011f7372ac4bacfc0a1d51c833` is the prior Jitsi/Etherpad code checkpoint, including Jitsi `8cb819e166b7ba4bde2e987ac31a9a507c897625`. Approved scope: [Jitsi #17](https://github.com/darius-it/slopement/issues/17#issuecomment-7746170356) and [Etherpad #18](https://github.com/darius-it/slopement/issues/18#issuecomment-7746176027) are explicit browser launches from read-only Matrix rooms, not embedded services or MatrixRTC. This code was previously tested on its original base. The draft is not reconciled with current `main` yet; shared room, pin, sync and changelog files need a deliberate port before a merge.

A newer Etherpad-only UI checkpoint is on [`wip/slopement-etherpad-18`](https://github.com/darius-it/slopement/tree/wip/slopement-etherpad-18) at `e305287eef35aa5160a64371513d867c4869b5a4` (based on client checkpoint `e78aba5`). Compare or replay only its Etherpad delta; do not merge that whole branch. UI and preview tests passed there, but it lacks completed server pin/permission validation and independent acceptance. The older integrations branch remains the starting point for the shared server-side logic.

## Priority within integrations

Start with the shared pin/browser behavior, then finish both approved manual requests (#17 Jitsi and #18 Etherpad). The newer Etherpad UI checkpoint is reusable, not independently accepted. Do not let optional Link rooms or new provider ideas block those two requests.

After the first two PRs land, port onto current `main` in a separate checkout. Confirm explicit user action opens only the exact validated HTTPS pin, no automatic previews expose access links, stale or ambiguous pin state hides the action, and ordinary pins still work. State clearly that Matrix does not encrypt provider content or grant/revoke provider access. Run the standard `-tags goolm` build/vet/full suite, focused external-room tests and desktop/compact renders; actual provider checks are still outstanding. Do not deploy a provider or use real access links in fixtures.

[#45 encrypted Link rooms](https://github.com/darius-it/slopement/issues/45) is optional additional scope, not included. It needs separate approval and proof that later joined members can open the link without granting access to pending invitees, exposing older history or overwriting another moderator's pin. Ask the maintainer for the retained Link checkpoint if that scope is approved.
