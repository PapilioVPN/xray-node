<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="zh-CN">通过私有的本地 API 管理 Xray Core。</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <strong lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</strong>
  </p>
</div>

## 文档

参阅[安装指南](docs/install.md)，以及[运行与日志](docs/lifecycle.md)、[统计](docs/statistics.md)、[账户](docs/accounts.md)和[路由](docs/routing.md)接口。
管理 gRPC 套接字和版本化协议见 [gRPC 指南](docs/grpc.md)。
配置验证、运行中的处理器及账户查询见[清单指南](docs/inventory.md)。

## 一键安装

在 Linux amd64 上，运行此版本的安装脚本。脚本会准备 Docker Compose、验证安装包并启动管理 API。安装包包含 Xray Core 及其 GeoIP 和 GeoSite 数据。

```bash
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/PapilioVPN/xray-node/releases/download/v0.1.0-alpha.3/xray-node-0.1.0-alpha.3-linux-amd64-install.sh -o "$f" && sudo bash "$f" --yes)
```

有关构建本地安装包或不使用 Docker 的运行方式，请参阅[安装指南](docs/install.md)。

## 参与贡献

如需参与 Xray Node 开发，请阅读[贡献指南](CONTRIBUTING.md)。

## 许可证

[GNU General Public License version 3](LICENSE)
