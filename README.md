# ZLTX28-5GLAB-v2

ZLT X28 5G modem (OpenWrt 19.07, `linux/arm64`) için **sıfır dış bağımlılıklı Go monorepo tabanlı yönetim paneli, yerli CGI motoru, birleşik arka plan gözcüsü ve Xray/TProxy/TUN yığını**. Bir modemde yapılan her şey (panel, proxy, optimizasyonlar, açılış entegrasyonu) başka bir X28'e sıfırdan kurulabilsin diye hazırlandı.

> **Gizlilik:** Gerçek proxy sunucu adresi ve UUID repoda **yok**. Config'ler `__SERVER_ADDRESS__`
> / `__UUID__` placeholder'lı `.example` dosyaları olarak gelir; kurulumda doldurulur.

---

## Ne içeriyor

| Parça | Yol | Açıklama |
|---|---|---|
| **Panel & Daemon (kaynak)** | `cmd/x28panel/`, `internal/` | Sıfır dış bağımlılıklı Go monorepo ("1 özellik = 1 dosya"). Port `:5000` & `:2017`, tüm 5 `.cgi` uç noktası + `GzipMiddleware` + birleşik `boot_autostart`/`watchdog`/`ram_cleaner` + CLI (`serve`, `xray`, `ttl`, `auth`, `info`, `version`). Opsiyonel Basic Auth: `internal/auth` (`/data/xray/auth.json`, 0600; yoksa kapalı), profiller: `internal/profiles`. |
| **Panel (binary)** | `deploy/bin/x28panel` | Derlenmiş statik `linux/arm64` binary (`CGO_ENABLED=0`, **7.38 MiB**, gömülü `web.FS` dahil). |
| **Üçüncü parti binary'ler** | `third_party/` | `xray.bin` v26.11.9, `hev-socks5-tunnel` (arm64), `geoip.dat`, `geosite.dat` (MD5 doğrulamalı). |
| **Modüler Web Arayüzü** | `web/` | Sıfır npm/bundler bağımlılıklı 19 dosya (`embed.go`, `index.html`, 4 `css/*.css`, 13 `js/*.js`). Ön-sıkıştırılmış gzip ile toplam **41.1 KiB** (`52.3 ms`), disk-override + `-embed-ui` + `ETag`/`304` destekli. |
| **Modem şablon & betikler** | `deploy/modem/` | `run.sh` (çökme gözcüsü + 5 hızlı çöküşte `mini_httpd` yedeği), `bin/xray` CLI sarmalayıcı, `tun_config.yml`, `*.example` config'ler, sadeleştirilmiş `boot.hook`, `99-x28-mem.conf`. |
| **Acil yedek CGI'lar** | `deploy/fallback/` | `mini_httpd` acil yedek modu için orijinal kabuk CGI betikleri (`--no-fallback` ile atlanabilir). |
| **PC araçları** | `cmd/x28serve/`, `deploy/tn.ps1` | LAN dosya aktarım HTTP sunucusu (`x28serve`) ve telnet komut yardımcısı (`tn.ps1`). |
| **Derleme & Test** | `scripts/build.ps1`, `scripts/test.ps1`, `Makefile`, `.github/workflows/build.yml` | `linux/arm64` çapraz derleme, MD5 çıktısı, `go vet` ve birim test paketi; CI'da vet+test+cross-build, tag'de release. |
| **Bağımlılıklar** | `docs/DEPENDENCIES.md`, `scripts/fetch-deps.ps1` | Sıfır Go/npm bağımlılığı politikası; üçüncü parti binary'lerin sabitlenmiş sürüm + MD5 envanteri ve doğrulama betiği. |
| **Mühendislik Belgeleri** | `docs/` | [`ARCHITECTURE.md`](docs/ARCHITECTURE.md), [`SPECS.md`](docs/SPECS.md), [`ROADMAP.md`](docs/ROADMAP.md), [`HANDOFF.md`](docs/HANDOFF.md), [`RUNBOOK.md`](docs/RUNBOOK.md). |
| **Tarihçe** | [`NOTLAR.md`](NOTLAR.md) | Yapılan tüm değişikliklerin ve arıza kök neden analizlerinin günlüğü. |

---

## Mimari (trafik nasıl akıyor)

```text
                 ┌─────────────────────────── ZLT X28 ───────────────────────────┐
  LAN cihazları  │                                                                │
  (br0) ─────────┤  TCP ─► iptables nat PREROUTING ─► XRAY zinciri                │
                 │          └─ REDIRECT --to-ports 12345 ─► xray dokodemo-door    │
                 │                                             └─► VLESS/WS/TLS ───┼──► sunucu
                 │  UDP ─► mangle PREROUTING ─► UDPTUN ─► MARK 0x64 (100)         │
                 │          └─ ip rule fwmark 100 ─► tablo 100 ─► tun0            │
                 │              └─ hev-socks5-tunnel ─► socks :1080 ─► xray ───────┼──► sunucu
                 │                                                                │
                 │  Router OUTPUT ─► nat XRAYDNS (:53 -> 1.1.1.1:53)              │
                 │                ─► mangle XRAYOUT (MARK 100 -> tun0)            │
                 │  WAN (ccmni1)  ─► mangle POSTROUTING (isteğe bağlı TTL/HL)     │
                 │                                                                │
                 │  x28panel (:5000, :2017) ◄── tarayıcı                          │
                 │    └─ dahili Supervisor: boot_autostart + watchdog + ram_clean │
                 └────────────────────────────────────────────────────────────────┘
```

- **TCP**: `iptables nat REDIRECT` ile Xray `dokodemo-door` (`:12345`) girişine.
- **UDP**: `fwmark 100 (0x64)` → routing tablo `100` → `tun0` (`hev-socks5-tunnel`, `mark 5`) → socks `:1080` → Xray.
- **Router OUTPUT**: `XRAYDNS` (DNS `1.1.1.1:53` DNAT) + `XRAYOUT` (`PROXYIP` ve özel ağlar hariç `tun0`).
- **SNI kamuflajı**: `whatsapp.net` (config'de değiştirilebilir); TLS doğrulaması `verifyPeerCertByName`.
- **Reklam/izleyici engelleme**: Xray routing `category:ads/trackers/malware/...` → `blackhole`.

Ayrıntılı mimari, paket bağımlılık grafiği ve kilitleme tasarımı için bkz. [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md).

---

## Kurulum — TEK TIK (önerilen)

GitHub girişi **gerekmez**: tek satır, public release paketini indirir → LAN üzerinden
modeme kurar (`install-public.ps1`). Modem HTTPS yapamadığı için transfer PC→modem LAN
HTTP ile olur; Go/yönetici gerekmez.

```powershell
irm https://raw.githubusercontent.com/kimsesizbir/ZLTX28-5GLAB-Public/main/install-public.ps1 | iex
```

Farklı modem IP'si için dosyayı indirip çalıştırın: `.\install-public.ps1 -ModemIP 192.168.1.1`
Güvenli test (kurma, sadece aktar): `.\install-public.ps1 -NoInstall`

> **Lisans (online zorunlu):** Kurulumdan sonra panel `http://<modemIP>:5000` adresinde
> lisans giriş sayfasını açar. Lisans anahtarı girilip `https://license.ddgn.shop`
> üzerinden **online** doğrulanmadan hiçbir şey çalışmaz (Xray/API/supervisor kapalı).
> Anahtarınızı https://license.ddgn.shop üzerinden alın; CLI alternatifi:
> `x28panel license set <key>`.
>
> Kurulumdan sonra config şablonsa sunucu/UUID'yi girin, `reboot`.

---

## Kurulum — elle (başka bir X28'e)

Gereken: modemde root telnet (port 23) veya SSH. Modemin IP'si örnekte `192.168.70.1`.

### 1) Derle (isteğe bağlı) ve paketi modeme aktar
PC'den (bu repo kökünde):
```powershell
.\scripts\build.ps1                    # deploy/bin/x28panel ve dist/x28serve.exe üretir
.\dist\x28serve.exe . 0.0.0.0:8099     # veya: go run ./cmd/x28serve .
```
Modemde (telnet):
```sh
cd /tmp && mkdir -p zltx28 && cd zltx28
# PC IP'si ornek: 192.168.70.126
wget -r -np -nH http://192.168.70.126:8099/
```
> Alternatif: `scp -r` ya da USB. Önemli olan `install.sh`, `deploy/`, `third_party/` ve `web/` ağaçlarının modeme eksiksiz gitmesi.

### 2) Kur
```sh
cd /tmp/zltx28
sh install.sh              # yedek CGI'lar dahil (atlamak icin: sh install.sh --no-fallback)
```
`install.sh` mevcut dosyaları `/data/backup_install_<TS>` altına yedekler, `ETXTBSY`-güvenli atomik kopyalama ile `/data`'ya kurar, izinleri verir, config yoksa şablondan üretir, `99-x28-mem.conf` + `rc.local` düzeltmesini uygular, `/etc/init.d/boot` kancasını `# --- ZLTX28-5GLAB-BEGIN/END ---` işaretleriyle temiz şekilde ekler/günceller ve `autostart` bayrağını koyar.

### 3) Sunucu bilgini gir ve başlat
```sh
vi /data/xray/config.json     # __SERVER_ADDRESS__ ve __UUID__ doldur
# veya panelden (http://192.168.70.1:5000) profil ekle, sonra:
reboot
# elle başlatmak için:
sh /data/x28panel/run.sh &
```

---

## Optimizasyonlar ve Güvenlik Korumaları

- **Tek Statik Go Binary (`x28panel`) + Gömülü Modüler UI** — Tüm 5 CGI uç noktası, 3 arka plan gözcüsü ve 19 dosyalık modüler `web/` arayüzü tek binary içindedir (`VmRSS: ~11.4 MiB`, `GOMEMLIMIT=24MiB`, `GOGC=25`, `ulimit -n 4096`). Başlangıçta ön-sıkıştırılan `web.FS` + SHA-256 `ETag`/`304` + `GzipMiddleware` sayesinde tam arayüz transferi `184.5 KiB → 41.1 KiB` (%77.7 küçülme, `52.3 ms`), tek-geçişli `Readdirnames` `FindPIDsMulti` ile `/info.cgi` **6.3x** (`234 ms`), `/cmd.cgi?a=geoinfo` **547x** (`8.7 ms`), `/band.cgi?a=status` **2.8x** (`138 ms`) daha hızlıdır.
- **Xray-core v26.11.9 + RAM/NAND Koruması** — `RLIMIT_NOFILE=32768`, `GOGC=25 GOMEMLIMIT=72MiB`, THP `madvise`, `/tmp/xray-error.log` (`tmpfs`), satır içi özel CIDR/domain kuralları (AdBlock kapalıyken 26.6 MB `.dat` yüklenmez), OpenWrt `logd` `log_size=256` KB (~14–29 MB RAM kazancı), `policy.levels.0`: `connIdle 60`, `verifyPeerCertByName`.
- **Donanım & Eşzamanlılık Koruması** — `band.cgi` radyo sıfırlama işlemlerinde **20 sn soğuma kilidi** (`http.cgi` SIGABRT / modem çip assert önleme), `math/big` ile kesin 5G `n78` bant bitmask'ı, tüm `iptables`/`ip6tables` çağrılarında `-w 5`, atomik dosya yazımı (`temp + fsync + rename`), proxy host `/etc/hosts` sabitlemesi.
- **VM & Conntrack** — `deploy/modem/etc/sysctl.d/99-x28-mem.conf`: `vm.swappiness=10`, `vm.vfs_cache_pressure=150`, `vm.min_free_kbytes=16384`, `nf_conntrack_tcp_timeout_established=600`, `nf_conntrack_udp_timeout_stream=90`.
- **Arayüz Polling & Gözcü Koruması** — `index.html` tek-uçuş (`_busy*`) + 3.5 sn `AbortController` timeout + `document.hidden` duraklatma; `ram_cleaner` 60 sn'de bir 6 logu kırpar ve yalnızca `MemAvailable < 64 MB` ise `drop_caches=1` uygular; `run.sh` 5 hızlı çöküşte `mini_httpd` acil yedek moduna düşer.

---

## Bütünlük doğrulama

Binary MD5'leri için bkz. [`MANIFEST.md`](MANIFEST.md). Hızlı kontrol:
```sh
md5sum third_party/* deploy/bin/x28panel
```

---

## Dokümantasyon ve Uyarılar

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — Monorepo dizin düzeni, paket bağımlılık grafiği, ağ trafik akışı, kilitleme ve supervisor mimarisi.
- [`docs/SPECS.md`](docs/SPECS.md) — Tüm HTTP API uç noktaları (`/stats.cgi`, `/info.cgi`, `/ttl.cgi`, `/band.cgi`, `/cmd.cgi` 22 komut), `x28panel`/`x28serve` CLI, durum dosyaları ve bellek bütçeleri.
- [`docs/ROADMAP.md`](docs/ROADMAP.md) — Faz 1 (Go monorepo çekirdeği), Faz 2 (modüler Web UI), Faz 3 (`cmd/x28deploy` & CI) ve mimari ödünleşimler.
- [`docs/HANDOFF.md`](docs/HANDOFF.md) — Geliştirici devir teslim kontrol listesi, derleme/test, modeme dağıtım, geri alma (rollback) ve bilinen donanım/firmware tuzakları.
- [`docs/RUNBOOK.md`](docs/RUNBOOK.md) — 2. gün operasyon komutları, telnet tanılama, log triage, `mini_httpd` acil kurtarma ve `xray.bin`/geo güncelleme.
- [`docs/DEPENDENCIES.md`](docs/DEPENDENCIES.md) — Bağımlılık politikası (sıfır Go/npm), sabitlenmiş üçüncü parti sürüm/MD5 envanteri ve `fetch-deps.ps1` kullanımı.

### Önemli Notlar
- Hedef donanım **mt6890 / OpenWrt 19.07** varsayılır; modem her gün 05:00'te stok cron ile yeniden başlar.
- **Windows Güvenlik Duvarı:** `kur.ps1` / `x28serve` 8099 portunu açtığında özel ağda izin verin.
- **Aktif TProxy çalışan modemde yeniden kurulum:** Kurulum öncesi `/data/x28panel/x28panel xray stop` (veya eski kurulumda `pkill -f xray.bin; iptables -t nat -F XRAY`) çalıştırıp ardından `kur.ps1` başlatın.
