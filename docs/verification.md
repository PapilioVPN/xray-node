# Verification

The milestone covers the 19 operations in
[PasarGuard Node v0.5.7](https://github.com/PasarGuard/node/blob/739eab94a9343d9f0035baf7162796844109f4c4/common/service.proto)
for Xray. This project has its own typed Unix API and Bridge. It is not a
drop-in replacement for the reference's REST or gRPC wire protocol.

| Capability | Reference operations verified |
| --- | --- |
| Lifecycle | Start, Stop, GetBaseInfo, GetLogs |
| Statistics | GetSystemStats, GetBackendStats, GetStats, GetUserOnlineStats, GetUserOnlineIpListStats, GetOutboundsLatency |
| Accounts | SyncUser, SyncUsers, SyncUsersChunked |
| Routing | ListRoutingRules, GetBalancerInfo, TestRoute, AddRoutingRule, RemoveRoutingRule, OverrideBalancerTarget |

## Lifecycle

The Go daemon and the separate Bridge test use Xray Core 26.10.21 built from
`1b1647cd9ddf` with Go 1.27.3. The Bridge test starts the executable, verifies
a VLESS initial account through a loopback data-plane connection, reads startup
and live logs, repeats Start, changes routing and outbounds without stopping
the process, and verifies Stop and stream termination. It also checks a
deliberately delayed native Start after the caller disconnects and observes
lease expiry without refreshing it through the API.

Run the daemon's `go test -race ./...` and `go vet ./...`. From the separate
Bridge checkout, set `XRAY_NODE_TEST_BINARY` and `XRAY_TEST_BINARY` to absolute
paths and run `go test -race ./...`.

## Initial accounts

The official reference release and Xray Node were started with the same
Xray executable and equivalent typed snapshots. Native `GetInboundUsers`
returned equal user protobufs for VMess, VLESS, Trojan, legacy Shadowsocks,
Shadowsocks 2022 AES-128, Hysteria 2, MASQUE, and native WireGuard. The manual
inbound was also equal on both sides. The fixture included duplicate emails,
invalid UUIDs after a valid record, unknown tags, an excluded inbound,
Shadowsocks password conversion, and WireGuard address filtering.

Separate public Bridge fixtures sent real traffic to a local test origin
through VLESS, VMess, Trojan, both Shadowsocks test accounts, Hysteria 2,
MASQUE, and native WireGuard. The hosts, credentials and TLS pins belonged
only to the test.

The account algorithm indexes inbounds by tag, then visits user assignments
instead of scanning all users once per inbound. `BenchmarkSnapshotAssignment`
checks identical output and runs both paths with 16,384 users, 128 inbounds and
two assignments per user. Across five runs, median planning and serialization
time was 103.6 ms for the scan versus 56.6 ms for the index, with 21.3 MB
versus 20.9 MB per operation. This is a package benchmark without I/O, not an
end-to-end PasarGuard comparison.

## Recovery and files

The official reference and Xray Node were each tested with an already-open
log stream and a filesystem-backed inbound. After the owned Xray child was
killed, both started a different process, delivered its startup log through
the existing stream, and accepted a connection on the original inbound
socket. The daemon test also checks that the installed account is restored
and that Stop ends the stream and removes the owned socket. A socket at the
same path with a different inode is left alone.

The Bridge lifecycle fixture requests access and error files as well as a
live stream. It verifies that the traffic record appears both on the stream
and in the configured access file, and that startup reaches the core log.

The full native test suite also pauses the owned child. A single stall must
not replace it, while repeated failed health checks must reap and replace it.
The Bridge verifies Stop racing an admitted Start, a replacement after a
non-live configuration change, and a valid Start after native rejection.

## Readiness algorithm

In the first implementation, startup probed the native gRPC socket before
Xray was listening. The connection typically waited about a second to retry.
PasarGuard v0.5.7 probes on a one-second ticker. The revised path registers a
filesystem watcher before launching Xray. Socket creation triggers the same
native readiness RPC. It does not report readiness based on socket creation
alone.

Compare alternated Start, same-config Start, Info and Stop requests for a
small configuration with one freedom outbound and no accounts. Both nodes
run the same Xray executable. The reference is the official v0.5.7 Linux
amd64 release. Its HTTPS/Protobuf API is measured separately from Xray Node's
Unix HTTP/JSON API, so attach latency includes different transports. This
workload does not establish throughput, memory use, or performance with a
large initial account set.

| Implementation | Start p50 / p95 | Same-config Start p50 / p95 |
| --- | ---: | ---: |
| PasarGuard v0.5.7, final comparison run | 1,031 / 1,043 ms | 1.275 / 1.842 ms |
| Xray Node before socket-event readiness | 1,004 / 1,008 ms | 0.899 / 1.238 ms |
| Xray Node with socket-event readiness | 21 / 25 ms | 0.700 / 0.969 ms |

Each row contains 15 samples. Start p95 is the nearest-rank value (the
maximum for 15 samples). The two Xray Node rows use the same local transport.
The Start result explains the difference between timer-driven and
event-driven readiness in this fixture. The smaller attach difference is
not attributed to readiness.

## Statistics

The independent Bridge verifies real traffic counters and online addresses
with VMess, VLESS, Trojan, legacy Shadowsocks, Shadowsocks 2022, Hysteria 2,
MASQUE, and native WireGuard. VLESS additionally runs over XHTTP and Vision over
TLS. For each fixture it reads and resets all three scopes both by group and
by name and checks that online addresses disappear after streams close.
The standard and burst observers are checked against local probe targets.

To include the host composition test, also set `HOST_NODE_TEST_BINARY` to
the absolute path of a built Main Node binary when running the Bridge suite.
The host fixture exercises the independent sampler before and after the
Xray execution starts and stops.

The PasarGuard v0.5.7 comparison also covered the eight account cases using
the same Xray version. User and outbound byte totals agreed across both
nodes. Each application's reported inbound counters agreed with its own
native Xray. Raw inbound byte counts can vary with protocol padding and
framing. Management and probe traffic were isolated from the application
counter comparisons.

For outbound latency, 31 paired reads per fixture returned the same native
observation on both the expvar and direct RPC paths. Across eight fixtures,
the expvar HTTP body was at least 4,676 bytes and the native protobuf was at
most 27 bytes, excluding transport framing. Native RPC p50 ranged from
0.357 to 0.549 ms. The expvar fetch and decode ranged from 0.747 to 1.056 ms.
This is a measurement of the internal native read path.

## Account synchronization

All three operations were compared to the official PasarGuard v0.5.7
release with the same Xray executable. The fixture checks native users and
child identity after credential rotation across every account family,
WireGuard PSK clearing, a malformed WireGuard update, missing final chunks,
out-of-order and repeated chunk indices, targeted removal, and an
authoritative or empty replacement. The manually configured inbound survives.
The random Shadowsocks 2022 placeholder is not an application account.

With actual VLESS traffic, the Bridge also verifies unrelated and excluded
accounts, a rejected snapshot, restoration after live edits, disconnect
before chunk completion, and disconnect after a replacement was admitted.
The native recovery fixture verifies that a live credential change is
restored after the owned Xray process crashes.

`BenchmarkLiveAssignmentPlan` compares identical native plans for 16,384
users across 128 inbounds. Across five runs, an inbound-by-inbound scan
took a median of 177.3 ms and the indexed plan took 41.6 ms, both allocating
about 14.1 MB per operation. This compares local planning, not network or
execution time.

## Routing

The routing fixture exercises all six PasarGuard v0.5.7 operations with the
same pinned native binary on both sides. It checks ordered and unnamed
rules, balancer candidates and override clearing, TCP and UDP test context,
field selectors, missing matches, duplicate rejection, reset atomicity,
attachment, and crash recovery. Real loopback traffic verifies override,
append, removal, reset, and a rule backed by an external GeoSite asset.

The comparison excludes only PasarGuard's own synthetic API transport rule,
which the Xray Node private listener does not use. Unordered native balancer
candidates are compared as sets. The versioned HTTP error codes need not
equal the reference transport status to report the same native rejection.

For one asset-free rule, the native file converter, the pipe converter, and
the official in-process Xray builder emitted equal protobufs. In five
local runs, the median compile time was 15.62 ms with the file converter,
15.95 ms with the pipe converter, and 24.9 µs with the in-process builder.
This isolates compilation, not a comparison of complete remote requests.
The pipe path avoids temporary config files but did not make the subprocess
faster in this fixture. It preserves the installed executable's asset
resolution for asset-backed rules and full native reloads.

## Management gRPC

The [PasarGuard v0.5.7 service contract](https://github.com/PasarGuard/node/blob/739eab94a9343d9f0035baf7162796844109f4c4/common/service.proto)
is the operation reference. All 19 Xray management operations share their
existing owners with HTTP. The independent Main Node owns host statistics.
The contract preserves the execution ID, read/reset distinction and the
presence of an account snapshot. The packaged smoke test starts real Xray
over gRPC, reads its execution over HTTP and stops it. The Bridge integration
suite exercises the same public operations against both transports.

For indexed live updates, the
[reference batch algorithm](https://github.com/PasarGuard/node/blob/739eab94a9343d9f0035baf7162796844109f4c4/controller/users_chunk.go)
buffers chunks, orders them by index and validates the complete sequence
before applying any changes. Both transports retain that behavior, including
the order of duplicate indices. The Node version takes ownership of decoded
slices instead of copying each first chunk, reuses the buffer for one chunk,
and allocates the assembled list once for larger batches.

The assembly-only benchmark on Linux amd64 used 256 accounts per chunk,
comparing the reference append pattern ported to identical Node account
values against the selected implementation. With 64 chunks it measured
about 10.16 MB versus 1.58 MB allocated per operation, and 87 versus 10
allocations. This excludes wire decoding, Xray calls and network latency.
It is not a claim that the gRPC transport itself is faster than HTTP.

    go test ./internal/accounts -run '^TestChunk' -bench '^BenchmarkChunks$' -benchmem -count=3

## Safe replacement and native inventory

The official PasarGuard v0.5.7 binary with Xray 26.10.21 was checked first.
An invalid static replacement returned HTTP 503 and left its old runtime
stopped. An outbound-only route query reported **unknown** for the unselected
network. These results also appeared in the previous PapilioVPN release,
with its own error mapping.

The new native fixture exercises HTTP and gRPC with the same core. It verifies
that an unsupported protocol fails preflight while the previous execution
ID and actual account traffic survive. A separate occupied-port fixture
passes configuration validation but fails runtime Start. Restoration must
return a new execution with the previous live account and working traffic.

A wrapper counts launches of Xray's native test mode. There are no additional
validation processes on cold Start, same-config attach or successful live
update. A full replacement of an existing execution checks the prepared bytes
one time before retirement. The same test distinguishes unselected network
from a selected unknown value and queries the native handler inventory without
exporting credentials. Inventory unit checks verify a single native count
call and a targeted lookup with no unscoped account fetch.

## Release closure

The official PasarGuard v0.5.7 binary on Xray 26.10.21 returned HTTP 503
for a static replacement with an unknown outbound protocol and no longer
reported a running execution. Its outbound-only route projection also
returned **unknown** for the unselected network. These reference behaviors
were verified with a private loopback fixture before the fixes.

A paired HTTP loopback comparison used Node v0.1.0-alpha.2 and this
candidate, the same native binary and assets, one reused connection per
side, four warmup iterations and 20 alternating samples per side.
Median request times in milliseconds were:

| Start path | Previous | Candidate |
| --- | ---: | ---: |
| Cold | 19.36 | 19.50 |
| Same-config attach | 0.88 | 0.78 |
| Live route replacement | 19.50 | 19.39 |
| Static replacement | 22.59 | 39.66 |

The first three paths launch no additional native validator, as verified
with a native executable wrapper. A static replacement pays for one
validation pass before the old execution stops. Those are request times,
not downtime measurements or general throughput claims.
