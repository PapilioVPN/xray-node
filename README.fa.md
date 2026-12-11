<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner.png">
    <img src="assets/banner-light.png" width="100%" alt="PapilioVPN Xray Node">
  </picture>
  <h1>Xray Node</h1>
  <p lang="fa" dir="rtl">پروژهٔ مستقل برای مدیریت هستهٔ Xray.</p>
  <p><a href="#quickstart">شروع سریع</a> · <a href="docs/lifecycle.md">قرارداد API</a> · <a href="CONTRIBUTING.md">مشارکت</a> · <a href="README.md" lang="en">English</a> · <strong lang="fa">فارسی</strong></p>
</div>

<div dir="rtl" lang="fa">

<a name="quickstart"></a>

## شروع سریع

روی لینوکس با Go 1.27.3 یا جدیدتر بسازید و مسیر مطلق Xray Core 26.10.21 را
بدهید. مسیر دایرکتوری چاپ‌شده را برای دستور بعدی نگه دارید.

```sh
go build -o bin/xray-node ./cmd/xray-node
runtime_dir="$(mktemp -d)"
printf '%s\n' "$runtime_dir"
bin/xray-node -xray /absolute/path/to/xray -socket "$runtime_dir/node.sock"
```

در ترمینالی دیگر، `runtime_dir` را روی مسیر چاپ‌شده قرار دهید و اجرا را شروع
کنید. پاسخ پس از جواب دادن API خود Xray، مقدار `"started":true` را برمی‌گرداند.

```sh
curl --unix-socket "$runtime_dir/node.sock" -H 'Content-Type: application/json' \
  --data '{"config":"{}"}' http://localhost/v1/start
```

جزئیات مشاهدهٔ وضعیت، شروع یا اتصال دوباره، توقف و خواندن جریان لاگ در
[قرارداد چرخهٔ اجرا](docs/lifecycle.md) آمده است. نسخهٔ بررسی‌شده و مرز تست‌ها
در [یادداشت اعتبارسنجی](docs/verification.md) ثبت شده‌اند.

[آمار ترافیک، وضعیت هسته، آدرس‌های آنلاین و تأخیر خروجی‌ها](docs/statistics.md) از همین سوکت در دسترس است.

برای تغییر زندهٔ کاربر، به‌روزرسانی تکه‌ای و جایگزینی کامل، [مستند همگام‌سازی کاربران](docs/accounts.md) را ببینید.

برای مدیریت زندهٔ قواعد و متعادل‌کننده‌ها، [مستند مسیریابی](docs/routing.md) را ببینید.

## مجوز

[GNU General Public License version 3](LICENSE)

</div>
