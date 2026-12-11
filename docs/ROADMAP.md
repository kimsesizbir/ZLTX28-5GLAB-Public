# Yol Haritası (ROADMAP) — ZLTX28-5GLAB-v2

Bu yol haritası, ZLT X28 5G CPE yazılım yığınının kabuk/CGI tabanlı prototipten sürdürülebilir, test edilebilir ve modüler bir Go mühendislik monoreposuna dönüşüm aşamalarını belgeler.

---

## Faz 1 — Go Monorepo Çekirdeği, Yerli CGI & Birleşik Gözcü *(Tamamlandı)*

**Hedef:** Mevcut Web UI (`index.html`) ve kurulum akışında **%100 geriye dönük uyumluluk** koruyarak tüm kabuk CGI betiklerini, Xray başlatıcıyı ve arka plan gözcülerini sıfır dış bağımlılıklı, birim testli bir Go monoreposuna taşımak.

### Teslimatlar
- [x] **Monorepo İskeleti ("1 özellik = 1 dosya"):** `cmd/{x28panel,x28serve}`, `internal/{config,platform,firewall,xray,modem,telemetry,geo,diag,daemon,server}`, `third_party/`, `web/`, `deploy/`, `scripts/`, `docs/`.
- [x] **Sıfır Dış Bağımlılık (`go.mod`):** Yalnızca Go standart kütüphanesi (`CGO_ENABLED=0`, `linux/arm64`).
- [x] **5 CGI Uç Noktasının Yerli Go İmplementasyonu:**
  - `/stats.cgi` (procfs/sysfs/devinfo delta telemetri)
  - `/info.cgi` (önbellekli `xray.bin version`, `statfs`, RSS/FD sayımı)
  - `/ttl.cgi` (`iptables`/`ip6tables -w 5` tek doğruluk kaynağı)
  - `/band.cgi` (20 sn radyo soğuma kilidi, `math/big` n78 bitmask, düzeltilmiş `scan` JSON çıktısı, enjeksiyon korumalı `atcmd`)
  - `/cmd.cgi` (tüm 22 aksiyon: servis, atomik config/profil/HTML yazma, log, TLS fallback'li geo güncelleme, native TCP ping, reboot, saat eşitleme)
- [x] **Birleşik Arka Plan Gözcüsü (`internal/daemon`):** `boot_autostart`, `watchdog` ve `ram_cleaner` tek süreç içinde; `boot.hook` sadeleştirildi; `run.sh` yalnızca `x28panel` ve `mini_httpd` acil yedek geçişini yönetir.
- [x] **Güvenlik ve Kararlılık Düzeltmeleri:** Env-duyarlı `GOGC`/`GOMEMLIMIT`, `AtomicFileWrite`, `RLIMIT_NOFILE=32768`, `xtables -w 5`, `http.cgi` 20 sn soğuma kilidi.
- [x] **Birim Testleri ve Çapraz Derleme Otomasyonu:** `scripts/test.ps1` (`go vet` + `go test -v ./...`) ve `scripts/build.ps1` (`linux/arm64` binary + MD5).
- [x] **Mühendislik Dokümantasyonu:** `docs/{ARCHITECTURE,SPECS,ROADMAP,HANDOFF,RUNBOOK}.md`.

---

## Faz 2 — Modüler Web Arayüzü, `go:embed`, Gzip/ETag & `procfs` Hızlandırma *(Tamamlandı)*

**Hedef:** 3,585 satırlık tek dosya `web/index.html` yapısını sıfır npm/bundler bağımlılığıyla "1 özellik = 1 dosya" düzenine ayırmak, `go:embed` + disk-override + ön-sıkıştırılmış gzip/ETag ile sunmak ve canlı modemdeki `/proc` tarama gecikmelerini indirmek.

### Teslimatlar
- [x] **Sıfır Bağımlılıklı Modüler `web/` Ağacı (19 dosya, %100 `XFUSE_*` yama paritesi):**
  - `web/embed.go` (`//go:embed index.html css js`) + `web/index.html` (653 satır temiz HTML kabuğu)
  - `web/css/{tokens,layout,components,pages}.css` (4 dosya, birebir kaskad sırası)
  - `web/js/{core,nav,dashboard,profiles-uri,profiles,routing,config,geo,ttl,modem,logs,about,boot}.js` (13 dosya, her biri <500 satır, sıralı klasik `<script>` global kapsamı)
- [x] **`go:embed` + Disk-Override + `-embed-ui` + Ön-Sıkıştırılmış Gzip & ETag/304:**
  - Varsayılan modda disk-override (`/data/www` → yoksa `web.FS`), `-embed-ui` modunda doğrudan RAM `web.FS` sunumu; `*.json` (`/config.json`, `/profiles.json`) her zaman diskten `no-cache` ile sunulur.
  - Başlangıçta ön-hesaplanan SHA-256 `ETag` + `gzip.BestCompression` ve dinamik API yanıtları için `sync.Pool` tabanlı `GzipMiddleware`: toplam UI transferi `184.5 KiB` → **`41.1 KiB` (%77.7 küçülme, 52.3 ms)**.
- [x] **Sıfır-`lstat` Tek-Geçişli `/proc` Tarayıcı (`FindPIDsMulti`):**
  - `Readdirnames(-1)` + yığın tamponu ile canlı ZLT X28'de `/info.cgi` `411 ms → 234.2 ms` (v1'e göre **6.3x hızlı**), `/cmd.cgi?a=status` `219 ms → 140.6 ms` (**%36 hızlı**).
- [x] **Kurulum Entegrasyonu (`install.sh`):** `copy_web_tree` ile `*.go` hariç atomik `/data/www` kurulumu (canlı `config.json`/`profiles.json` korunur).
- [x] **Canlı Modem RAM & NAND Kararlılık Düzeltmeleri:** OpenWrt `logd` tamponunun `log_size=256` KB'a indirilmesi (`install.sh`, ~14–29 MB kalıcı RAM kazancı), Xray `GOMEMLIMIT=72MiB` + `geoip:private`/`geosite:private` yerine satır içi özel CIDR/domain kuralları (AdBlock kapalıyken 26.6 MB `.dat` yüklenmesini atlar) ve Xray hata günlüğünün `/tmp/xray-error.log` (`tmpfs`) üzerine taşınması (UBIFS NAND yazma fırtınalarını sıfırlar).

---

## Faz 3 — PC Dağıtım CLI (`cmd/x28deploy`), CI/CD ve Gözlemlenebilirlik *(Planlanan)*

**Hedef:** PowerShell tabanlı dağıtım/telnet betiklerini (`kur.ps1`, `deploy/tn.ps1`) platform bağımsız Go CLI aracıyla değiştirmek ve sürüm üretimini otomatikleştirmek.

### Planlanan Teslimatlar
- **`cmd/x28deploy` (Platform Bağımsız Kurulum ve Operasyon CLI):**
  - Windows, macOS ve Linux'ta çalışan tek binary (`kur.ps1` ve `tn.ps1` yerine).
  - Dahili yerel HTTP aktarım sunucusu + yerel Go telnet istemcisi + otomatik aktif TProxy tespiti (kurulum öncesi güvenli durdurma / kurulum sonrası MD5 doğrulama).
  - Tek komutla: `x28deploy install`, `x28deploy upgrade-panel`, `x28deploy diag`, `x28deploy backup`, `x28deploy rollback`.
- **Otomatik CI Çapraz Derleme ve Release Bütünlüğü:**
  - GitHub Actions üzerinde `go vet`, `go test -race` (Linux), `linux/arm64` deterministik derleme, `MANIFEST.md` / `SHA256SUMS` üretimi ve etiketli release arşivi oluşturma.
- **Yapılandırılmış Loglama ve Metrikler:**
  - `log/slog` tabanlı JSON/metin log seviyeleri (`INFO`, `WARN`, `ERROR`), istek gecikme ölçümü ve isteğe bağlı hafif `/metrics` (Prometheus metin formatı veya JSON snapshot) uç noktası.

---

## Ertelenen Kalemler ve Açık Mühendislik Ödünleşimleri

| Konu | Mevcut Karar (Faz 2) | Neden Ertelendi / Ödünleşim |
|---|---|---|
| **Hafif (Lite) `geoip.dat` / `geosite.dat` Üretimi** | Standart `.dat` dosyaları korundu; AdBlock kapalıyken hiç yüklenmiyor | Satır içi özel CIDR/domain kuralları ve `GOMEMLIMIT=72MiB` ile normal kullanımda geo yükü sıfırlandı; AdBlock açıkken de daha düşük bellek istenirse Faz 3 CI hattında yalnızca kullanılan kategorileri içeren kırpılmış `.dat` üretilebilir. |
| **JSON API Şema Yenilemesi (`/api/v1/*`)** | Eski `/stats.cgi`, `/cmd.cgi?a=...` yolları korundu | Mevcut Web UI ve `mini_httpd` acil yedek modu bu yolları birebir bekliyor. |
| **Panel Kimlik Doğrulaması (Auth)** | Yok (LAN içi güvenilir ağ varsayımı) | ZLT X28 LAN arayüzü ve stok telnet zaten yerel ağa açık; Faz 1'de mevcut UI akışını kırmamak için eklenmedi. İhtiyaç halinde isteğe bağlı Basic/Token Auth eklenebilir. |
| **`iptables` → `nftables` Geçişi** | `iptables` / `ip6tables` (`-w 5`) | ZLT X28 çekirdeği Linux 4.19.205 / OpenWrt 19.07'dir ve stok `iptables-legacy` kararlı çalışmaktadır. |
| **Telnet Yerine SSH (Dropbear)** | Stok telnet (:23) destekleniyor | Modem stok firmware'inde telnet varsayılan olarak açık ve şifresizdir; kurulum betiklerinin ek paket gerektirmeden taze cihaza erişebilmesi gerekir. |
| **Eski Kabuk CGI Betiklerinin Tamamen Kaldırılması** | `deploy/fallback/` altında korunuyor | `x28panel` beklenmedik şekilde 5 kez üst üste çökerse `run.sh` `mini_httpd`'ye düşerek kurtarma kapısı bırakır. |
