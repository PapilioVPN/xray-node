# Performance evidence for the current Xray slice

## Configuration check

On Linux amd64 with official Xray v26.11.9, `strace -f -e trace=execve`
observed exactly one Xray invocation for 1 source and for 32 sources. This
includes no separate version probe. The files are read once by the compiler
after a metadata check of each path.

Twenty alternating trials per path using empty JSON source files and the
same engine binary measured these end-to-end CLI latencies in milliseconds.

| Files | Direct native p50 / p95 | Xray Node p50 / p95 |
| --- | --- | --- |
| 1 | 18.83 / 22.31 | 23.74 / 29.57 |
| 32 | 19.82 / 25.78 | 26.83 / 35.18 |

For the direct case invoke `xray convert pb -o /dev/null` followed by the
absolute file paths. For the Node case pass those same files in order using
repeated `--config` on `check-config`. Both build the configuration and discard
the output. The Node path adds CLI startup, checks and diagnostics capture.
This is not a PasarGuard comparison because it has no independent matching
validation endpoint.

## Backend runtime counters

Both Xray Node and PasarGuard Node v0.5.7 use one native `GetSysStats` request
for the full counter set. The Xray Node warm trace observed 51 successful
samples over a single native Unix connection, with no tool process per sample.
The two engine execs in the trace were the startup version check and Start.

Two local endpoint runs used the official PasarGuard v0.5.7 Linux executable
and the same standalone Xray v26.11.9 binary on each side. Each run warmed
both HTTP connections, discarded the first 20 samples per side, then
alternated 200 successful observations per side at concurrency one.
The results are end-to-end microseconds.

| Run | PasarGuard p50 / p95 | Xray Node p50 / p95 |
| --- | --- | --- |
| 1 | 848.4 / 2122.7 | 680.8 / 2668.7 |
| 2 | 839.6 / 1406.0 | 694.1 / 1281.9 |

The same counter operation is measured, not equivalent transports.
PasarGuard served HTTPS/TCP and Protobuf with API-key checks. Xray Node
served local Unix HTTP and JSON with socket-based access and execution checks.
Tail results changed direction. Do not claim a comparative speedup from these
numbers. The official SDK also increased the local trimmed executable size
from approximately 9.3 MB to 21.8 MB, separate from request latency or RSS.

For reproduction, start both implementations with the same Xray release,
reuse their HTTP connections, and alternate reads of PasarGuard's
`GET /stats/backend` and Xray Node's `GET /v1/instances/{id}/backend-stats`.
Measure the entire request and decode only after receiving the body. For
native connection counts, trace the daemon with
`strace -f -e trace=connect,getsockopt,execve` separately from timing.

## Traffic counter selection and projection

Start with PasarGuard's six named/group `QueryStats` patterns and its native
read-and-reset. On Linux amd64 with the same official Xray v26.11.9 binary on
both sides, a loopback HTTP proxy fixture accumulated positive uplink and
downlink counters for one authenticated user, inbound and outbound. Both
nodes returned supported counters when reading and resetting all six
selections. A read after reset returned zero for each fixture counter.
PasarGuard injects and counts an additional management inbound; the fixture
compared the matched data-plane counters separately without changing either
application's reported result.

After warmup, alternating 50 observations per selection and operation at
concurrency one gave 300 samples per endpoint for reads and 300 for resets.
The timed phase used quiescent counters previously reset to zero.

| Operation | PasarGuard p50 / p95 | Xray Node p50 / p95 |
| --- | --- | --- |
| Read | 935.3 / 1383.1 µs | 716.4 / 1105.7 µs |
| Reset | 897.7 / 1228.4 µs | 686.9 / 1059.9 µs |

As for backend counters, the endpoint transport and representation differ
(HTTPS/Protobuf versus Unix HTTP/JSON). Inbound group response cardinality
also differs due to PasarGuard's injected management inbound. These timings
do not isolate implementation speed. To repeat, measure
`GET /stats/` using PasarGuard's protobuf StatRequest and the two
[traffic routes](traffic-stats.md) using the same scope and name.

The projection-only benchmark uses identical input, allocation for the
output slice, and counter semantics in each implementation. Replacing
whole-name `Split` with bounded delimiter cuts removes one allocation per
row. At 4,096 rows the median across five runs changed from 0.923 to
0.439 ms, from 4,097 allocations to 1, and from about 492 KB to 229 KB.
Reproduce with
`GOWORK=off go test ./internal/stats -run '^$' -bench BenchmarkTrafficProjection -benchmem -count=5 -benchtime=100ms`.
The engine still scans on `QueryStats`. Substituting native exact-key reads
would not preserve the named pair, collection, or reset selection as shipped.
