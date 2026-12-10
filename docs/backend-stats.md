# Native Xray backend statistics

Use official Xray v26.11.9 and a private Unix socket in a directory with mode
0700 owned by the daemon user. Enable its native stats service in the
operator's Xray configuration:

```json
{
  "stats": {},
  "api": {
    "tag": "stats",
    "listen": "/absolute/private/native.sock",
    "services": ["StatsService"]
  }
}
```

Pass the same native socket to Xray Node with
`--api-socket /absolute/private/native.sock`. Keep it distinct from the
Xray Node management socket passed to `--socket`. The two sockets have
different protocols and lifetimes. No new TCP listener is opened by Node.
An omitted `--api-socket` leaves lifecycle management available without stats.

After Start and native readiness, call
`GET /v1/instances/{id}/backend-stats` on the Xray Node management socket.
It returns the configured `instance_id` and the observed `execution_id`
along with native Go runtime counters. These are Xray process values, not host
statistics or tunnel traffic counters.

- `goroutines`, `gc_cycles` and `uptime_seconds` are JSON integers.
- `alloc_bytes`, `total_alloc_bytes`, `sys_bytes`, `mallocs`, `frees`,
  `live_objects` and `pause_total_ns` are decimal strings, so 64-bit counters
  do not lose precision in JSON clients.
- Missing configuration gives `stats_not_configured`. An idle instance gives
  `instance_not_running`. A changed execution or unavailable native API is
  reported as an error, never a successful sample with invented zero values.

The operation uses one bounded native `GetSysStats` request, like the
PasarGuard Node v0.5.7 backend stats path. It reuses the native gRPC connection,
verifies the Linux Unix peer PID when connecting, and verifies the execution
around each observation. It does not launch a tool or read a file per sample.

The Go Bridge uses `Client.BackendStats(ctx)` and the same Unix management
connection pool as lifecycle requests.
