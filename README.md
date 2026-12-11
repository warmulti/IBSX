# IBS-Next — سیستم جامع اکانتینگ، AAA و مدیریت هوشمند RASها

**IBS-Next** یک جایگزین مدرن، سریع و ماژولار برای **IBSng** با هسته **Go**، دیتابیس **PostgreSQL + Redis** و پنل مدیریت **Next.js** است.

## قابلیت‌های کلیدی (فاز ۱)
- **هسته RADIUS بومی (Go):** پشتیبانی از `PAP`، `CHAP` و `MS-CHAPv2` همراه با تولید کلیدهای ۱۲۸ بیتی `MPPE` (برای **MikroTik L2TP / PPTP / SSTP**)، شمارنده‌های ۶۴ بیتی (`Gigawords`) و RFC 5176 `CoA/PoD`.
- **لایه Universal RAS + موتور دیکشنری VSA:** پشتیبانی آماده از `MikroTik` (RADIUS + CoA/PoD + RouterOS Binary API)، `Cisco`، `Huawei`، `Juniper`، `accel-ppp`، `CoovaChilli`، `pfSense`، `OpenVPN`، `Ocserv`، `WireGuard` و `Generic` + قابلیت تعریف داینامیک VSA جدید از پنل وب.
- **موتور تعرفه IBSng:** وراثت از گروه به کاربر، سقف حجم و زمان، تاریخ انقضا از اولین اتصال (`first_login`)، **ترافیک شبانه/نیم‌بها**، **FUP خودکار با CoA**، کنترل همزمانی (`Simultaneous-Use`)، IP Pool / Static IP و قفل MAC/Caller-ID.
- **Session Watcher:** قطع خودکار نشست پس از اتمام حجم/زمان و پاکسازی نشست‌های معلق (Stale).
- **پنل مدیریت وب (RTL فارسی):** داشبورد زنده با SSE، مانیتورینگ کاربران آنلاین، دکمه قطع آنی و تغییر سرعت زنده، مدیریت کاربران/تعرفه‌ها/RASها و لاگ‌های Auth/CDR.

---

## اجرای سریع روی سیستم لوکال (بدون نیاز به نصب دیتابیس)

### ۱. اجرای هسته RADIUS + API (حالت Memory با داده‌های نمونه آماده)
```bash
cd backend
go run ./cmd/server
```
- **API:** `http://localhost:8080`
- **RADIUS Auth / Acct:** `UDP :1812` / `UDP :1813`
- **ادمین پیش‌فرض:** `admin` / `admin123`
- **کاربر نمونه VPN:** `demo_vpn` / `demo1234`
- **RAS نمونه (Localhost):** `127.0.0.1` با Secret `testing123`

### ۲. تست کامل RADIUS با شبیه‌ساز داخلی `radtest`
```bash
cd backend
# تست کامل MS-CHAPv2 + Accounting Start / Interim / Stop
go run ./cmd/radtest -mode full -method mschapv2 -user demo_vpn -pass demo1234
```

### ۳. اجرای پنل مدیریت وب
```bash
cd frontend
npm install
npm run dev
```
سپس به آدرس `http://localhost:3000` بروید.

---

## نصب سریع روی سرور لینوکس اوبونتو (Ubuntu 20.04 / 22.04 / 24.04)
```bash
git clone https://github.com/warmulti/IBSX.git /opt/ibs-next
cd /opt/ibs-next
sudo bash scripts/install-ubuntu.sh
```
این اسکریپت به صورت خودکار Docker و Docker Compose را نصب می‌کند، رمزهای امن تولید می‌کند، پورت‌های لازم (`3000/tcp`, `8080/tcp`, `1812/udp`, `1813/udp`) را در فایروال UFW باز می‌کند و کل سیستم (PostgreSQL 16 + Redis 7 + Backend Go + Frontend Next.js) را بالا می‌آورد.

---

## اجرای کامل Production با Docker Compose (PostgreSQL 16 + Redis 7)
```bash
cd deploy
docker compose up -d --build
```

---

## تنظیم MikroTik برای اتصال به IBS-Next
```routeros
/radius add service=ppp,hotspot address=<IBS_SERVER_IP> secret=testing123
/radius incoming set accept=yes port=3799
/ppp aaa set use-radius=yes accounting=yes interim-update=1m
```
