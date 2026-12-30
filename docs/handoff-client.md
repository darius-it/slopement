# Client fixes handoff — PR #72

Priority 1 of 3: [client fixes](https://github.com/darius-it/slopement/pull/72), then [native calls](https://github.com/darius-it/slopement/pull/71), then external integrations. This is a draft, not a merge recommendation. Keep provider integrations and call implementation out of `improve/client-fixes`.

## What is in this branch

The code checkpoint is `e78aba5f1a396e562a3a3c2583959fcb622950be`. It includes #42 (private note/nickname fields), #44 (short-window composer), #51 (search accessibility), #65–#67 (reader markers, wide images, emoji input), #70 (cold-start/read intent), and the verified parts of #60 (shortcuts) and #69 (status). Reply stills and profile/switcher fixes are also included. Independent review, tagged Go build/vet/full tests and focused races passed on that code checkpoint. Native notification timing, physical keyboard/IME and the original #69 loss report remain unverified.

## Continue here

| Work | Recover from | Next check |
| --- | --- | --- |
| #43 Search/Find | [`wip/slopement-search-43`](https://github.com/darius-it/slopement/tree/wip/slopement-search-43), `e6c60247dd2f2ea8474ed88ce94ee91077e528e2` | The standalone fix passed; the port has not passed final review. Check stale query/failed refresh, thread drafts and both Back paths without sending unintended receipts. Reuse #70's navigation coordinator. |
| #73 emoji editing | [`wip/slopement-emoji-73`](https://github.com/darius-it/slopement/tree/wip/slopement-emoji-73), `c2655e628fc8f60225908b32397c7654ac6a776b` | Held: rapid Delete then Tab can use stale editor input. Verify inline and compact Save/Send, caret inside URLs, normal shortcode completion, draft isolation, and actual Matrix formatting. |
| #75 ordered sends | Held checkpoint retained locally; ask the maintainer for the restricted handoff and fixtures. | Verify per-room order, duplicate prevention and safe retries across reconnect, shutdown and account reopen. Recheck current encryption policy and recipient state at dispatch. No plaintext fallback. |
| #74 image captions | Separate caption delta retained locally; ask the maintainer for the checkpoint. | Apply only to an accepted #75 queue. Verify a single captioned image, text above it, and text-first ordered fallback for multiple images. Do not use the old combined outbox tree. |
| Remaining #39 follow-ups | [Issue board](https://github.com/users/darius-it/projects/2/views/2) | #29 Historical Rooms needs a safe read-only/archive split and review; #6/#14/#32/#35 need cross-client, native or rendering checks; #40 needs an isolated crash/reopen test that reaches persistence assertions. #22/#36 already closed. #28/#30 lack a repro. Keep approval-dependent #41/#46/#49 and native QA open; do not infer closure from a narrower fix. |

Fetch the PR branch and the WIP refs into your own checkout. Review the two WIP changes separately before applying either; they share app files and neither is approved for merging. The PR branch does not contain those WIP changes. Use isolated mock data or a disposable loopback Matrix setup, never existing accounts. Run `go build -tags goolm ./...`, `go vet -tags goolm ./...`, and `CGO_ENABLED=0 go test -tags goolm -count=1 ./...`, plus targeted races, relevant renders, desktop cross-builds, and the Linux mock-package smoke on the final comparison. The unused legacy web typecheck already failed on the baseline; it is not the native build. Update the PR summary and board after exact-head verification; keep the draft until then.
