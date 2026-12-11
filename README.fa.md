<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="fa" dir="rtl">مدیریت Xray Core از طریق رابط محلی و خصوصی.</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <strong lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</strong> ·
    <a href="README.ru.md" lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</a> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

<div dir="rtl" lang="fa">

## مستندات

[راهنمای نصب](docs/install.md) و مستندات [چرخهٔ اجرا و لاگ](docs/lifecycle.md)، [آمار](docs/statistics.md)، [حساب‌ها](docs/accounts.md) و [مسیریابی](docs/routing.md) را ببینید.
برای سوکت gRPC مدیریتی و قرارداد نسخه‌دارش، [راهنمای gRPC](docs/grpc.md) را ببینید.
برای اعتبارسنجی config و خواندن tagها و وضعیت عضویت حساب‌ها، [راهنمای inventory](docs/inventory.md) را ببینید.

## نصب یک‌خطی

در Linux amd64، نصب‌کنندهٔ همین نسخه را اجرا کنید. نصب‌کننده Docker Compose را آماده می‌کند، بسته را بررسی می‌کند و رابط مدیریت را بالا می‌آورد. بسته شامل Xray Core و داده‌های GeoIP و GeoSite است.

```bash
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/PapilioVPN/xray-node/releases/download/v0.1.0-alpha.3/xray-node-0.1.0-alpha.3-linux-amd64-install.sh -o "$f" && sudo bash "$f" --yes)
```

برای ساخت بستهٔ محلی یا اجرا بدون Docker، [راهنمای نصب](docs/install.md) را ببینید.

## مشارکت

برای مشارکت در Xray Node، [راهنمای مشارکت](CONTRIBUTING.md) را بخوانید.

## مجوز

[GNU General Public License version 3](LICENSE)

</div>
