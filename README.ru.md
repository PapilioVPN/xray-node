<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="ru">Управляйте Xray Core через закрытый локальный API.</p>
  <p align="center">
    <a href="README.md" lang="en"><img src="assets/flags/gb.svg" width="24" alt=""> English</a> ·
    <a href="README.fa.md" lang="fa"><img src="assets/flags/ir-lion-and-sun.svg" width="24" alt=""> فارسی</a> ·
    <strong lang="ru"><img src="assets/flags/ru.svg" width="24" alt=""> Русский</strong> ·
    <a href="README.zh-CN.md" lang="zh-CN"><img src="assets/flags/cn.svg" width="24" alt=""> 简体中文</a>
  </p>
</div>

## Документация

См. [установку](docs/install.md), [запуск и журналы](docs/lifecycle.md), [статистику](docs/statistics.md), [учётные записи](docs/accounts.md) и [маршрутизацию](docs/routing.md).
Сокет gRPC и его версионируемый контракт описаны в [руководстве gRPC](docs/grpc.md).
Проверка конфигурации и сведения об обработчиках и аккаунтах описаны в [руководстве](docs/inventory.md).

## Установка одной командой

На Linux amd64 запустите установщик этой версии. Установщик настраивает Docker Compose, проверяет архив и запускает API управления. Пакет включает Xray Core и данные GeoIP и GeoSite.

```bash
(f=$(mktemp) && trap 'rm -f "$f"' EXIT && curl -fsSL https://github.com/PapilioVPN/xray-node/releases/download/v0.1.0-alpha.3/xray-node-0.1.0-alpha.3-linux-amd64-install.sh -o "$f" && sudo bash "$f" --yes)
```

Сборка локального пакета и запуск без Docker описаны в [руководстве по установке](docs/install.md).

## Участие в проекте

Прочитайте [руководство для участников](CONTRIBUTING.md).

## Лицензия

[GNU General Public License version 3](LICENSE)
