<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="en">Manage Xray Core through a private local API.</p>
  <p align="center">
    <strong lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</strong> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

## Documentation

Read the [installation guide](docs/install.md) and the APIs for [lifecycle and logs](docs/lifecycle.md), [statistics](docs/statistics.md), [accounts](docs/accounts.md), and [routing](docs/routing.md).
For the management gRPC socket and its versioned contract, see [gRPC](docs/grpc.md).
For safe configuration validation and native tags and account inventory, see [inventory](docs/inventory.md).

## One-Click Installation

On Linux amd64, run the versioned release installer. It sets up Docker Compose, verifies the archive, and starts the management API. The package includes Xray Core and its GeoIP and GeoSite data.

```bash
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/PapilioVPN/xray-node/releases/download/v0.1.0-alpha.3/xray-node-0.1.0-alpha.3-linux-amd64-install.sh -o "$f" && sudo bash "$f" --yes)
```

See the [installation guide](docs/install.md) for building the local package or running without Docker.

## Contributors

Read the [contributing guide](CONTRIBUTING.md) to work on Xray Node.

## License

[GNU General Public License version 3](LICENSE)
