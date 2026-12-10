# Xray Node

[English](README.md)

سرویس مستقل لینوکس برای راه‌اندازی، مشاهده و توقف یک فرایند Xray با تنظیمات
مشخص. رابط مدیریتی از Unix socket خصوصی استفاده می‌کند. سرویس به نود اصلی
وابسته نیست و در مسیر عبور ترافیک پراکسی قرار نمی‌گیرد.

برای ساخت از Go 1.27.4 یا جدیدتر استفاده کنید. باینری مستقل و مورداعتماد
Xray v26.11.9 و فایل تنظیمات بومی آن را مشخص کنید. مسیرهای زیر باید مطلق
باشند. دایرکتوری سوکت باید متعلق به کاربر سرویس و دارای مجوز 0700 باشد.

```sh
go build -o bin/xray-node ./cmd/xray-node
mkdir -m 700 /path/to/private-runtime
bin/xray-node -id example -xray /path/to/xray -config /path/to/xray.json \
  -socket /path/to/private-runtime/api.sock
```

از ترمینال دیگری با همان حساب، فرایند را راه‌اندازی و وضعیتش را مشاهده کنید.
Start شناسهٔ اجرا را برمی‌گرداند و تضمین آمادگی عبور ترافیک نمی‌دهد.

```sh
curl --unix-socket /path/to/private-runtime/api.sock -X POST \
  http://localhost/v1/instances/example/executions
curl --unix-socket /path/to/private-runtime/api.sock \
  http://localhost/v1/instances/example
```

برای بررسی فایل‌های محلی کانفیگ بدون اعمال آن‌ها از
[check-config](docs/check-config.md) استفاده کنید.

در صورت نیاز، [آمار بومی اجرای Xray](docs/backend-stats.md) را از سوکت
خصوصی API آن بخوانید.

از [آمار ترافیک](docs/traffic-stats.md) برای خواندن یا reset شمارنده‌های
نام‌دار و گروهی کاربران، inboundها و outboundها استفاده کنید.

برای توقف، خطاها و بررسی محلی [قرارداد چرخهٔ اجرا](docs/lifecycle.md) را ببینید.
Bridge نوشته‌شده با Go در پروژهٔ `xray-node-bridge`
مستقل توسعه پیدا می‌کند. در این برش هیچ‌یک منتشر نشده‌اند.

[مجوز عمومی همگانی گنو نسخهٔ ۳](LICENSE)
