# Xray routing

The routing API reads or changes the running Xray execution. It does not
rewrite the config supplied to [Start](lifecycle.md). Each read identifies
its native execution with `execution_id`.

| Method and path | Behavior |
| --- | --- |
| `GET /v1/routing/rules` | Read rule and outbound tags in native order. Unnamed rules appear with an empty tag. |
| `GET /v1/routing/balancer?tag=group` | Read a balancer's override and native principal targets, if available. |
| `POST /v1/routing/test` | Evaluate a route context through Xray without opening a data connection. |
| `POST /v1/routing/rules` | Append one native rule from `routing.rules`. Set `should_reset` to replace the live rules and balancers. |
| `DELETE /v1/routing/rules?tag=office` | Remove a named rule. Removing the same tag again is a no-op. |
| `PUT /v1/routing/balancer` | Set a live override using `balancer_tag` and `target`. An empty target clears the override. |

After starting a config with a tagged `direct` outbound, append a rule:

```sh
curl --unix-socket "$runtime_dir/node.sock" -H 'Content-Type: application/json' \
  --data '{"rule":{"ruleTag":"office","domain":["full:office.example.test"],"outboundTag":"direct"}}' \
  http://localhost/v1/routing/rules
```

A route test accepts `inbound_tag`, `network`, `target_ip`, `target_domain`,
`target_port`, `protocol`, `user`, and `attributes`. It returns the selected
outbound and group tags, the inbound tag, the network, and the target domain.
Omit `field_selectors` or send an empty list to request all available fields.
The selectors and optional `publish_result` flag are forwarded to native
Xray. The pinned core's routing command does not create a subscription
channel. An unmatched test returns `no_route`; this is not the same thing
as actual traffic taking Xray's default outbound.

A same-config Start keeps live rule changes. A config-driven routing reload
replaces them from the new config. Automatic recovery restores the configured
rules and balancers, not live routing changes. The private control listener
does not depend on a routing rule and stays reachable after a successful
reset. Its management route is not included in the live rule list.

Successful writes return HTTP 204. A duplicate named rule or a rejected
reset leaves the previous table intact. Do not retry an interrupted write
blindly. Read the current rules or balancer first if the outcome is
unconfirmed.

When selectors exclude the network, the result omits it. A selected network
that Xray does not know is reported as **unknown**. An empty selector list
uses the native default projection.
