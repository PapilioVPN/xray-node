# Xray statistics

Each successful response identifies the Xray execution that produced it
through `execution_id`. Read these routes through the Xray Node Unix socket.

| Method and path | Result |
| --- | --- |
| `GET /v1/stats/runtime` | Native goroutine count, GC count, memory counters, accumulated GC pause in nanoseconds, and Xray uptime in seconds. |
| `GET /v1/stats/traffic?scope=user` | Read counters. The scope can be `user`, `inbound`, or `outbound`. Omit `name` for the whole scope or provide a user email or tag. |
| `POST /v1/stats/traffic/reset?scope=user` | Read and reset the same selection in one native operation, returning its pre-reset values. |
| `GET /v1/stats/online/count?email=client%40example.test` | Number of distinct online addresses for the email. |
| `GET /v1/stats/online/ips?email=client%40example.test` | Online addresses mapped to their native timestamps in Unix seconds. |
| `GET /v1/stats/latency` | Existing native outbound observations sorted by tag. Set `name` to select one tag. Does not launch a probe. |

For example, after starting a core with a tagged `direct` outbound:

```sh
curl --unix-socket "$runtime_dir/node.sock" \
  'http://localhost/v1/stats/traffic?scope=outbound&name=direct'
```

Level-zero user traffic and system outbound traffic counters are enabled by
default. Set the Xray policy options for inbound counters and per-level online
tracking when needed. Traffic byte counters are decimal strings. The
management Unix listener is not exposed as an inbound traffic row.

An empty traffic result means no registered counters matched. A previously
registered online map reports zero or an empty address map after all sessions
end. An unregistered online map returns `404 stat_not_found`. Address identity
follows the native transport and can be an address inside the tunnel. A failed
reset reply can be inconclusive. In particular, do not replay a reset on
`outcome_unconfirmed` or a lost transport response.

Latency requires an Xray observatory. A missing observation set produces
`502 latency_unavailable`. With observations present, an unmatched tag returns
an empty list. `delay` is the native delay in milliseconds. Timestamps are Unix
seconds when Xray provides them. The burst observer leaves them zero.
`blackhole`, `dns`, and `loopback` outbounds are excluded.

Host CPU, memory, and interface counters belong to Main Node. They are not
read from the Xray execution.
