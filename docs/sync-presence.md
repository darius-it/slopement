# Presence requests from this session

The optional `model.SyncPresenceControl` changes what Slopement requests on
classic `/sync`. It does not change `Me().Presence`, which is the account
presence observed from the homeserver. The selection lives in the current
source (not account data or disk); a new source defaults to Active. The next
ordinary poll carries the new setting; selecting it does not interrupt an
in-flight poll or its response processing. A healthy long poll normally waits
up to 30 seconds before the next request; slow requests or retries can take
longer.

| Suggested control: “Presence from this session” | `/sync` setting | Meaning |
| --- | --- | --- |
| Active | `online` | Ask the server to mark this device online when it syncs. |
| Idle | `unavailable` | Ask the server to mark this device idle when it syncs. |
| Don't advertise via sync | `offline` | Keep receiving messages; don't use polls to advertise presence. |

The homeserver decides what others see. Other devices may keep the account
online; after switching to passive, the server may keep reporting the last
state until it times out. Sending messages and other activity can still affect
presence. This is not an invisibility setting, a disconnect, or a notification
control. Some servers disable or rate-limit presence. In particular, a
successful sync response need not mean the presence request was applied.

Changing the selection sends no `PUT /presence` and does not send or rewrite
`status_msg`. Explicit custom status saves and clears use the Matrix
presence endpoint because there is no separate interoperable status-write
endpoint. These writes include the current session's desired presence value,
not the aggregated account presence; the endpoint can apply that value as well
as the message. An already-dispatched status write can complete after the
local choice changes.

Startup and expiry only read. Expiry hides the status locally; use Clear
status to remove it for others. Once this session confirms a blank status,
it won't infer a remote deadline by matching public text to private metadata:
those two resources don't share a status revision.

## Loopback check

Run `TestSyncPresenceSynapse` with `SLOPEMENT_TEST_SYNC_PRESENCE_SYNAPSE` set to
a disposable Synapse bound to `http://127.0.0.1:<port>` with unverified
registration enabled, tracked presence, and increased `rc_presence.per_user`
limits. Do not enable unverified registration on a real server. The test uses
two separately authenticated devices on one account and an independent account
in a shared room. The independent account reads back presence and custom status.

References: [Element's switch to `/sync` and Synapse's multi-device fix][1];
[Synapse aggregation and timeout behavior][2].

[1]: https://github.com/matrix-org/synapse/issues/16057
[2]: https://patrick.cloke.us/posts/2023/12/15/matrix-presence/
