# Internal MatrixRTC audio

One call slot, one provisioned LiveKit room, encrypted microphone Opus only.
This package uses LiveKit Go SDK v2.20.1 (including its frame cryptors and
LiveKit signaling) and opus-go v1.7.0. It is not wired to the app and opens
no audio device.

## Boundary for the Matrix caller

- Use freshly authenticated Matrix state and a provisioned SFU endpoint,
  token, exact SFU room name, and local identity. `Member` is a binding, not
  proof. `Authorize` and `InstallReceive` must come from current Matrix
  membership and device-authenticated Olm key events, never SFU participant
  metadata. The call slot, membership instance and SFU identity must agree.
  Reject or recheck key delivery before membership, after a sync gap and
  across logout. Credentials and content keys are not logged or persisted.
- Pass fresh random material to `StageTransmit`, distribute it to eligible
  devices over Olm, then `ActivateTransmit` only after distribution succeeded
  and the activation time arrived. Both directions use monotonic epochs from
  the trusted caller, **not** the wrapped eight-bit KID or arrival order. A
  new epoch must use new material. Call `Revoke` before changing membership;
  transmit stops and must be rotated before resuming. When local trust or
  consent is gone, stop capture and `PauseTransmit` or `Close` immediately.
- `SendReady` requires the exact room and local participant, a bound GCM
  sender with SRTP ready, an activated key, and at least one current remote
  membership present on the SFU. It is not capture consent. `SendPCM` accepts
  one caller-paced 20 ms mono frame at 48 kHz. `Receive` requires exact
  authorized membership, a current GCM/Opus publication, matching key and
  connected subscriber. Its synchronous callback must not block, retain PCM,
  or call back into the session. The app must enforce its own playback consent.
- Receive holds at most two cryptors per member; the previous epoch expires
  after ten seconds. It drops plaintext, SIF, unsupported trailers, malformed
  envelopes and authentication failures before decoding. Local and remote key
  bytes owned by this package are cleared and SDK cryptors dropped on
  retirement. Go and the SDK do not expose guaranteed erasure of internal
  cipher copies. Pass the whole call's context to `Join`, not a request-only
  deadline: canceling it revokes access and closes the transport even after
  `Join` returns. The pinned SDK's pre-recovery callbacks wait for the
  same idempotent disconnect even if cancellation already detached media.
  Do not retry with the old credentials or keys; use a new session on room
  move, transport loss or hangup.

Before wiring into the app: verify secure endpoint/token provenance and
expiry, SDK validation redirects/recovery/TLS/proxy policy, actual Matrix
key epoch ordering and distribution, sink/capture consent and drain, TURN,
and Element Call interoperability. Native device integration, jitter buffering,
mixing, and video/data channels are out of scope. The notices generator scans
linked application modules; rerun it after wiring this package into the app.

## Replay with a local SFU

Run from the repository root on Linux using a checksum-verified
[LiveKit v1.13.11 binary](https://github.com/livekit/livekit/releases/tag/v1.13.11),
not a deployed service. The test mints short-lived local fixture credentials.
Normal `go test` skips only the SFU test. The fixture does not need a homeserver,
mic, speaker, public route, service credentials, or inherited proxy settings.

```sh
GOWORK=off CGO_ENABLED=0 go test -mod=readonly -tags goolm -c \
  -o "$TMPDIR/rtcaudio.test" ./internal/rtcaudio
unshare --user --map-root-user --net sh -ec '
  ip link set lo up
  ip link add probe0 type dummy
  ip addr add 192.0.2.1/24 dev probe0
  ip link set probe0 up
  test -z "$(ip route show default)"
  test -z "$(ip -6 route show default)"
  exec env -i PATH="$PATH" RTCAUDIO_SFU_BINARY="$1" RTCAUDIO_SFU_CONFIG="$2" \
    "$3" -test.v -test.timeout=45s -test.count=3
' sh /absolute/path/to/livekit-server "$PWD/internal/rtcaudio/testdata/sfu.yaml" "$TMPDIR/rtcaudio.test"
```
