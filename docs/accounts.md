# Account synchronization

All three calls use the Xray Node Unix socket. They use the typed account
objects accepted by [Start](lifecycle.md). Each successful response gives the
active execution ID and versions.

| Method and path | Request | Effect |
| --- | --- | --- |
| `PUT /v1/user` | One user | Apply the supplied account and remove its departed assignments. Omitted users are unchanged. |
| `PUT /v1/users` | `{"users":[...]}` | Replace all managed accounts. The new execution must answer before success. An explicit `[]` clears the set. |
| `PUT /v1/users/chunks` | One JSON chunk per line | Apply a non-authoritative live delta after the complete sequence is validated. |

Every live account has a nonempty email. A user with no inbound assignments
is a targeted removal. Excluded inbounds are left alone in all three modes.
Live changes use Xray's native handler RPCs and do not restart the engine.
An existing stream may remain alive under the native protocol even after
the account is removed. New traffic is subject to the updated account.

Each chunk contains `index`, `users`, and `last`. Include every index from
zero through the final index. The final marker ends the sequence. Earlier
chunks may arrive out of order. When an index repeats, its user rows are
appended in arrival order. A sequence with a missing index, no final marker,
or no users is rejected without applying live updates. The request size
limit is 64 MiB.

An admitted replacement continues independently of the caller. If the
candidate fails, Xray Node restores the previous account configuration and
reports `snapshot_failed`. If restoration fails it reports
`rollback_failed`. A live call is not a transaction across inbounds.
If a native mutation fails or its reply is lost, some changes may already
have applied. Native calls are not automatically replayed.

Live assignments with acknowledged native effects survive automatic Xray
recovery while the daemon stays running. The daemon does not write account
snapshots to disk.
