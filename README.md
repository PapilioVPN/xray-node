# Xray Node

[فارسی](README.fa.md)

An independent Linux daemon for starting, observing and stopping one configured
Xray process. The management API uses a private Unix socket. It does not need
the main Node and does not carry proxy traffic.

Build with Go 1.27.4 or newer. Supply a trusted standalone Xray v26.11.9
binary and its native configuration. Set the three paths below to absolute
paths. The socket directory must be owned by the daemon user and have mode 0700.

```sh
go build -o bin/xray-node ./cmd/xray-node
mkdir -m 700 /path/to/private-runtime
bin/xray-node -id example -xray /path/to/xray -config /path/to/xray.json \
  -socket /path/to/private-runtime/api.sock
```

In another terminal under the same account, start the process and observe its
state. Start returns an execution ID and does not promise traffic readiness.

```sh
curl --unix-socket /path/to/private-runtime/api.sock -X POST \
  http://localhost/v1/instances/example/executions
curl --unix-socket /path/to/private-runtime/api.sock \
  http://localhost/v1/instances/example
```

Use [check-config](docs/check-config.md) to check one or more local native
configuration files without applying them.

Optionally [read native backend statistics](docs/backend-stats.md) from the
managed Xray process over its private API socket.

Use [traffic stats](docs/traffic-stats.md) to read or reset named and group
counters for users, inbounds and outbounds.

See the [lifecycle contract](docs/lifecycle.md) for Stop, error handling and
local verification. The `xray-node-bridge` Go client
is developed independently. Neither project is published in this increment.

[GNU General Public License version 3](LICENSE)
