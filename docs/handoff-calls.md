# Native calls handoff — PR #71

Priority 2 of 3, after the [Features release handoff in #72](https://github.com/darius-it/slopement/pull/72) and before [external integrations #81](https://github.com/darius-it/slopement/pull/81). Reuse this open draft on `feat/slopement-call-security`. See the shared [successor workflow](https://github.com/darius-it/slopement/blob/improve/client-fixes/docs/handoff-workflow.md). The code checkpoint is `809ec02dd0238d329527a08b069d65092f06fe3d`. This draft retires the old embedded calling bridge. The replacement stays disabled and is not part of the packaged app's call path. Keep Jitsi and Etherpad out of this branch.

## Evidence to carry forward

- The existing branch has MatrixRTC and LiveKit groundwork. Tagged Go gates passed on the code checkpoint; isolated relay tests exercised generated encrypted audio and cancellation. These are not packaged client or microphone tests.
- A separate Linux feasibility probe used the official LiveKit C++ client SDK v1.15.0 in a cooperative loopback SFU. Three runs checked correct-key audio, missing/wrong-key behavior, and ordinary teardown. This does not establish licensing, packaging, Matrix device binding or every disconnect case. The earlier bespoke Go connector was held; do not assume it is the path forward.
- Additional disabled-only Matrix authorization/roster work was reviewed locally but is not on this branch. Ask the maintainer for the retained checkpoint and any non-public evidence before recreating that work. Inspect `internal/rtcaudio/` and the existing exact tests first.

## Priority within calls

First prove the encrypted two-client Linux voice path, including authorization, consent and stopping capture. Then run the outstanding device and permission checks. Video, group calls and seamless reconnect are not prerequisites for this first milestone; do not count them as delivered. Do not start this lane ahead of the Features release.

One encrypted voice call between two packaged Linux Slopement clients, using standard MatrixRTC and a maintained media SDK. Only the intended devices get media keys; the relay can forward audio but not play it. Open the microphone only after explicit join, and verify it stops on hangup, cancellation, denied permission, account switch, membership loss or dropped connection. End an interrupted call and allow redial instead of adding custom reconnect for the first milestone. Preserve encrypted chat and existing device verification; never silently fall back to plaintext. Verify SDK/license/notices and package boundaries before adoption. Use synthetic identities, generated audio and a disposable loopback setup first; device tests must be explicitly scoped. Leave calls disabled until the packaged test passes. Android permission and lifecycle coverage (#48, #47 where applicable) comes with the native replacement, not the retired bridge.
