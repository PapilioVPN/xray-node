# Xray Node lifecycle API v1

The Linux daemon manages one Xray Core execution. The caller must be able to
access the daemon user's private Unix socket directory. Neither the management
API nor the injected native gRPC API listens on TCP. The supplied native config
still controls its own data-plane listeners. The only verified engine build
here is Xray 26.10.21 from commit
[`1b1647cd9ddf`](https://github.com/XTLS/Xray-core/tree/1b1647cd9ddf)
on Linux amd64.

| Method and path | Result |
| --- | --- |
| `POST /v1/start` | HTTP 200 after the native API answers. Returns state and versions. |
| `GET /v1/info` | HTTP 200 with current state, no native call. |
| `POST /v1/stop` | HTTP 204 after the owned process is reaped, or if none is running. |
| `GET /v1/logs` | HTTP 200 and a newline-delimited JSON stream for the current managed core. |

Start accepts one JSON object. The `config` string is the native Xray JSON
document. A non-null `users` array provisions a snapshot on every managed
inbound. Each user has an `email`, an `inbounds` tag list, and a `proxies`
object with settings for VMess, VLESS, Trojan, Shadowsocks, Hysteria, MASQUE,
or WireGuard. An explicit empty array clears these accounts, except for the
unreachable AES-2022 placeholder needed to retain native multi-user mode.
Assignments to unknown tags are ignored and the last valid account for an
email wins within each inbound. `exclude_inbounds` leaves those settings alone.

Instead of `users`, `initial_accounts` can map selected inbound tags to arrays
of native account objects. An explicit empty list clears that inbound and an
omitted tag keeps its native configuration. The two forms are mutually
exclusive.
`keep_alive_seconds` is optional and defaults to no lease. A lease is refreshed
by management requests. Expiry includes a five-second grace and the next
health tick.

```json
{"config":"{}","keep_alive_seconds":0}
```

A successful Start waits for native `GetSysStats`, not just process creation
or a socket file. It does not attest traffic readiness on every inbound.
A repeat Start with the same config and exclusion list checks the current
API, refreshes the lease, and does not apply the initial accounts again.
Compatible routing and stateless outbound changes use the native control API
with the same execution ID and retain existing accounts. An incompatible
change starts a replacement. A known JSON shape error is rejected before the
old execution is stopped. This is not a transactional rollback guarantee for
invalid native configurations or partially applied live changes.

After admission, the daemon owns Start under one three-minute deadline,
independently of the caller's connection. Following a lost or cancelled
response, consult `GET /v1/info`.
Stop acts on the current execution and joins its exit. The native API and logs
are scoped to the process. A health loop checks the current API and can repair
an unhealthy process. Shutdown cancels pending startup and stops the owned child.

State contains `started`, `core_version`, `node_version`, and, for an observed
execution, `execution_id`. Errors contain a stable `code`. Start accepts at most
64 MiB on the wire.

Logs combine native stdout and stderr. If `log.access` or `log.error` names a
file, Node appends the corresponding records from that same feed. Native log
level and `none` settings remain in effect. Log replay retains up to 10,000
records within an 8 MiB data budget. Long lines may be fragmented.
Each event includes `sequence` and `detail`; a slow reader that falls behind
gets `{"code":"log_lag"}`. The stream follows automatic recovery. An explicit Stop or replacement through Start ends it with `{"end":true}`. Close it when no longer
needed. Reconnect after an explicit replacement.

Automatic recovery and Stop clean up filesystem sockets confirmed to have
been created by the owned execution. Pre-existing sockets and replaced
filesystem entries are not removed.

The reference is [PasarGuard Node v0.5.7](https://github.com/PasarGuard/node/tree/739eab94a9343d9f0035baf7162796844109f4c4).
This API is not the PasarGuard HTTP or gRPC wire protocol. The typed snapshot
supports the reference account conversions for the cases in
[verification](verification.md). The native account override is separate.
