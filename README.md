<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="en">An independent project for managing Xray Core.</p>
  <p><a href="#quickstart">Quickstart</a> · <a href="docs/lifecycle.md">API</a> · <a href="CONTRIBUTING.md">Contributing</a> · <strong lang="en">English</strong> · <a href="README.fa.md" lang="fa">فارسی</a></p>
</div>

<a name="quickstart"></a>

## Quickstart

Build on Linux with Go 1.27.3 or newer. Supply Xray Core 26.10.21 at an
absolute path. Keep the directory printed below for the next command.

```sh
go build -o bin/xray-node ./cmd/xray-node
runtime_dir="$(mktemp -d)"
printf '%s\n' "$runtime_dir"
bin/xray-node -xray /absolute/path/to/xray -socket "$runtime_dir/node.sock"
```

In a second terminal, set `runtime_dir` to the printed path and start the
configured execution. Success returns `"started":true` after Xray's API
responds.

```sh
curl --unix-socket "$runtime_dir/node.sock" -H 'Content-Type: application/json' \
  --data '{"config":"{}"}' http://localhost/v1/start
```

See the [lifecycle API](docs/lifecycle.md) for Base Info, Start or Attach,
Stop and log streaming. The [verification notes](docs/verification.md) describe
the tested engine and boundaries.

Read [traffic, runtime, online addresses and outbound latency](docs/statistics.md) through the same socket.

See [account synchronization](docs/accounts.md) for live changes, indexed batches and full snapshots.

See [live routing](docs/routing.md) for rule and balancer management.

## License

[GNU General Public License version 3](LICENSE)
