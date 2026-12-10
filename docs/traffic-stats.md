# Xray traffic read and reset

Enable the [native stats socket](backend-stats.md) and Xray policy counters
for the traffic of interest. For instance, user traffic requires the relevant
user-level policy to enable uplink/downlink counters. Registering StatsService
alone does not enable them.

| Operation | Method and path |
| --- | --- |
| Read counters | GET /v1/instances/{id}/traffic?scope={scope} |
| Read and reset counters | POST /v1/instances/{id}/traffic/reset?scope={scope} |

`scope` is one of `user`, `inbound`, or `outbound`. Omit `name` for all
entities in that scope or add a URL-encoded `name` for one entity. The result
contains the instance and execution IDs and an array of counters. Each
counter carries `name`, `link` (normally `traffic`), `type` (for example
`uplink`) and a signed 64-bit `value` in bytes encoded as a decimal string.
The server preserves the native result order. No match returns an empty array;
a present counter may legitimately have a value of zero.

PasarGuard Node v0.5.7 uses one native `QueryStats` for **each** of the
six named/group selections. The v1 routes use the same patterns and pass
the reset flag to the same API. Xray matches a substring, not an exact key
or a prefix. A named selection can include both directions. Choose names
deliberately and do not assume that a pattern can never match elsewhere.
Counters introduced by the engine's configured routing, including its own
management inbound if counted, are not silently hidden. HTTP framing differs
from PasarGuard; the selection and native effects are retained.

A reset returns the per-counter values that Xray observed before zeroing each
counter. It is not a transaction over the entire collection. The server does
not issue a pre-read or replay the mutation. If Xray might have received the
request but the operation cannot confirm the response, the server returns
`outcome_unconfirmed`. A lost HTTP reply is similarly ambiguous. Reading
again can inspect current counters, not recover the preceding values. Do not
retry the reset blindly.

The native response is bounded at 4 MiB. Node reports an error instead of
returning a truncated sample. An oversized reset reply is not proof the
reset failed. The Go Bridge provides `ReadTraffic` and `ResetTraffic` on
the existing client.
