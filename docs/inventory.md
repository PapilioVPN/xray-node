# Configuration validation and native inventory

## Validate without replacing an execution

Send the same typed configuration and initial accounts accepted by **Start**
to **POST /v1/config/validate** or **ValidateConfig** over gRPC. The daemon
prepares the candidate and runs the installed Xray executable in test mode,
using the same working directory and assets as startup. A successful response
does not bind listeners, populate the active roster, change the lease, or
prove that runtime ports are available.

When a full **Start** replacement would retire an existing execution, a
rejected preflight preserves it. New starts, same-config attaches and
successful live updates do not launch an extra validator. If the candidate
passes preflight but fails to start after retirement, the daemon restores
the previously accepted config and live accounts. The restored execution
has a new ID. **rollback_failed** means restoration was not confirmed.

## Read the active execution

| HTTP | gRPC | Result |
| --- | --- | --- |
| **GET /v1/inbounds** | **ListInbounds** | Active inbound tags. |
| **GET /v1/outbounds** | **ListOutbounds** | Active outbound tags. |
| **GET /v1/inbounds/users/count?tag=service** | **CountInboundUsers** | Native registered account count. |
| **GET /v1/inbounds/users/membership?tag=service&email=alice%40example.test** | **HasInboundUser** | Whether the requested account exists. |

Results carry the execution ID. Handler tags are in unspecified order. The
inbound list uses Xray's tag-only option. The outbound RPC currently returns
native handler configurations to the daemon, which returns only their tags.
The count uses the native count operation and does not download the account
list. Some native implementations still scan their account map to count it.

Membership requires one nonblank account identifier. It is not a request for
online activity or the full account list. Unsupported native user management
and unknown inbounds are errors, not an empty set. Credentials are not part
of the public inventory response. No operation polls the runtime in the
background.
