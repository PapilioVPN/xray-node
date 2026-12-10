# Local lifecycle API v1

The daemon manages one named instance for its own lifetime. Start the daemon
before using the socket. It checks the configured native binary version once,
then waits for an explicit Start. Management is allowed to processes that can
access the same-user private socket directory. No TCP listener is opened for
management. Only the operator's configured executable and configuration are
used. No engine configuration or shell arguments are accepted on this API.

| Operation | Method and path |
| --- | --- |
| Status | GET /v1/instances/{id} |
| Start | POST /v1/instances/{id}/executions |
| Stop | DELETE /v1/instances/{id}/executions/{execution_id} |

Requests have no body or query parameters. The instance ID uses 1–63
lowercase letters, digits and hyphens, beginning with a letter or digit.
A successful request returns HTTP 200 and a JSON object.

```json
{
  "instance_id": "example",
  "engine_version": "26.11.9",
  "state": "running",
  "execution_id": "NP3DCNAX2YZUTLBVSY3DFYRO2M",
  "pid": 1234,
  "started_at": "2026-12-10T12:00:00Z"
}
```

- Status reports `stopped`, `running`, `stopping` or `exited`. The initial
  state has no execution. A PID is only returned for an owned live or
  stopping execution. Times use UTC RFC 3339. A finished execution reports
  `finished_at` and an exit code or signal when available.
- Start acknowledges creation of the child process. Repeat Start while it
  runs returns the same execution. Nothing automatically restarts a child
  that exits. New executions have new opaque IDs. A native config error can
  be reported as a subsequent exit, rather than a failure to spawn.
- Stop refers to a particular execution, so a delayed Stop cannot stop a
  replacement. It sends SIGTERM and falls back to SIGKILL after two seconds.
  Success waits for child reaping. A repeated Stop on the last execution
  returns its observed terminal status without another effect. A caller
  cancellation or lost transport reply is not proof of no effect. Read
  Status to reconcile before sending another mutation.
- Structured error responses use a JSON object with `code`. Unknown instance
  is 404 `instance_not_found`. A stale Stop or Start during shutdown of the
  previous child is 409 `execution_changed` or `stopping`. Other codes
  include `unexpected_request_data`, `start_failed`, `closed` and
  `outcome_unconfirmed`. Unknown routes and unsupported methods use standard
  net/http responses.
- The daemon reaps its child and removes its socket on normal SIGINT/SIGTERM
  shutdown. Abrupt termination recovery and adoption, logs, remote access,
  multiple instances per daemon, and package installation are not part of this
  increment. Process state does not establish protocol readiness or connectivity.

This is not wire-compatible with PasarGuard. Its Start can upload config and
perform user synchronization and lease work. This API manages a preconfigured
process and provides no benchmark claim against that larger operation.

Verify the daemon independently with `GOWORK=off go test -race ./...` and
`GOWORK=off go vet ./...`. The Bridge repository's native test accepts the
built daemon and the official engine as explicit fixture inputs and exercises
the full lifecycle and actual traffic.
