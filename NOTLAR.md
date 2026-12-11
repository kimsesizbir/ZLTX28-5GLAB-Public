# ZLT X28 modem — yapılan değişiklikler (8 Kasım 2026)

Modem: ZLT X28, OpenWrt 19.07, Quectel RG500L-EU (MediaTek), aarch64, Türk Telekom 5G SA.
Bağlantı: `192.168.70.1`, telnet port 23 (şifresiz root, bilerek açık bırakıldı).
Modemdeki yedekler: `/data/backup_20261108/`

## Klasör düzeni

| Klasör | İçerik |
|---|---|
| `src/x28panel/` | Go panel kaynak kodu (5000 portundaki panel) |
| `modem/` | Modemdeki güncel betiklerin kopyası (yollar modemdekiyle aynı) |
| `araclar/tn.ps1` | Telnet ile modemde komut çalıştırma: `.\tn.ps1 "komut" 30000` |
| `araclar/serve/` | Dosyayı modeme aktarmak için PC'de geçici HTTP sunucu (8099) |

`config.json` ve `profiles.json` bağlantı anahtarı içerdiği için kopyalanmadı.

## Yapılanlar

1. **Çift açılış düzeltildi** — `/etc/rc.d/S10boot.bak` açılışta ikinci kez çalışıyordu
   (stats.sh, watchdog.sh, eski panel ikişer kez başlıyordu). Yedek klasörüne taşındı.
2. **THP madvise** — `start.sh` başında `transparent_hugepage=madvise` (xray RAM şişmesini azaltır).
3. **Go panel (5000)** — `mini_httpd` + shell `stats.cgi` yerine `/data/x28panel/x28panel`.
   - `stats.cgi` Go içinde hesaplanıyor (eskiden her çağrıda ~100 süreç açılıyordu).
   - Diğer `.cgi` dosyaları aynen CGI olarak çalıştırılıyor.
   - RAM = `free` "used" ile aynı (Total − Free − Buffers − Cached).
   - Günlük yükleme kalıcı: `mon_only_upload_flow − gün başı değeri`, durum `/data/x28panel/day_ul.state`.
   - `run.sh` gözcüsü: çökerse yeniden başlatır, 5 kez hızlı çökerse `mini_httpd`'ye düşer.
4. **stats.sh kapatıldı** — yazdığı `stats.json`'ı kimse okumuyordu (boot'ta `#` ile kapalı).
5. **Eski Go panel (2018, kimsesizbirio) kaldırıldı** — boot'ta satırlar `#` ile kapalı,
   binary `/data/backup_20261108/kimsesizbirio`.
6. **Tproxy koruması** — sistem güvenlik duvarı açılışta nat PREROUTING'deki XRAY kuralını siliyor
   (eskiden 2018 paneli geri ekliyordu). Artık `watchdog.sh` 10 sn'de bir kontrol edip geri ekliyor.
   Panelden tproxy kapatılırsa `/data/xray/tproxy_off` işaret dosyası oluşur, bekçi dokunmaz.
7. **Xray bellek sınırı** — `/data/xray/bin/xray` artık sarmalayıcı betik:
   `GOGC=50 GOMEMLIMIT=64MiB` ile `xray.bin`'i çalıştırır. Xray ~100 MB → ~40 MB.
   Geri almak: `xray.bin` → `xray` olarak yeniden adlandır.
8. **Band: Otomatik = tüm bantlar açık** — `band.cgi` `set_mode auto_select` seçilince
   LTE/5G band kilitlerini de kaldırır (eskiden LTE B1+B20'ye kilitliydi).
9. **5G taşıyıcı bekçisi** — `/data/x28panel/carrier_guard.sh` (run.sh başlatır).
   Operatörün iki n78 taşıyıcısı var: 632640 (100 MHz) ve 631296 (20 MHz).
   Otomatik moddayken 5 dk boyunca <100 MHz'de kalırsa yeniden bağlanır;
   saatte en fazla 3 deneme, 3 başarısızlıkta 6 saat bekler.
   Kapatmak: `touch /tmp/carrier_guard.off`. Log: `/tmp/carrier_guard.log`.
   **12 Kasım 2026: KALDIRILDI.** Her denemede SA_ONLY → otomatik + bant kilidi kaldırma ile
   dialer 3 kez sıfırlanıyordu; `http.cgi` SIGABRT ile çöküyor, modem çipi assert verip
   sistem yeniden başlıyordu (19:36 olayı). Betik ve eski run.sh: `/data/backup_20261108/`.

## 12 Kasım 2026 — çökme analizi ve panel düzeltmeleri
Yedekler: `/data/backup_20261112/` (eski index.html, cgi'lar, x28panel, run.sh, config.json, xray sarmalayıcı).

**Çökmenin iki tetikleyicisi:**
1. Hızlı ağ modu/bant değişimi → `http.cgi` dialer'ı sıfırlıyor → art arda olunca `http.cgi` SIGABRT,
   modem çipi assert, sistem reboot. (carrier_guard + panel butonları.) Kanıt: `/data/log/aee_exp/db_history`,
   `/data/logs_backup/DIALER.log` ("Reset dialer state machine by (http_cgi)").
2. Xray bağlantı birikmesi: 4096 fd limitine dayanıyor ("too many open files"), GOMEMLIMIT=64MiB yüzünden GC
   sürekli çalışıp CPU'yu yakıyordu.

**Yapılanlar:**
- carrier_guard kaldırıldı.
- `band.cgi`: radyo sıfırlayan işlemler arasında en az 20 sn (yoksa hata mesajı döner). Yeni `a=auto_op` (AT+COPS=0).
- Panel "Şebeke Seçimi → Otomatik" artık sadece operatör seçimini otomatiğe alır (eskiden ağ modu + bant kilitlerini sıfırlıyordu).
- Xray: `GOMEMLIMIT=128MiB`; config'e `policy.levels.0 = {handshake:4, connIdle:180, uplinkOnly:1, downlinkOnly:2}`.
- `ram_clean.sh`: drop_caches ve killall kaldırıldı (procd servisleri 5 dk'da bir geri açıyordu), sadece log kırpar.
- `ttl.sh`: kural varsa dokunmaz (watchdog 10 sn'de bir sil/ekle yapıyordu). `ttl.cgi`: değer değişince/kapatınca eski kural gerçekten silinir.
- `cmd.cgi`: Xray durdurulunca TUN da kapanır (UDP kopmuyor); TUN açılınca table 100 rotası geri eklenir; log JSON kaçışı.
- Go panel: "Bugün" indirme/yükleme = açılıştan beri (`download_flow`/`upload_flow`); `bw4` eklendi; day_ul.state kaldırıldı.
- index.html: Modem/Log sekmeleri `.app` dışındaydı (fazla `</div>`); stats.cgi tek sorgu (3 sn), sekme
  arka plandayken sorgu yok; sahte grafik verisi; MIMO "0×0"; 5G çubuk rengi; trojan profili düzenleyince
  vless'e dönüyordu; aktif profil düzenlenince/silinince config uygulanmıyordu ("Bağlı ↺" artık yeniden uygular);
  reklam engelleme anahtarları geçersizdi (geosite:category-ads-all vb.) ve sniffing yoktu (domain kuralları hiç
  eşleşmiyordu — Uygula'ya basınca `routeOnly` sniffing eklenir); config'deki sahte TTL değeri gösterilmiyor;
  hatalar 6 sn görünür (başarılar sessiz).

**Temizlik (12 Kasım, devam):**
- Port 2017 artık eski mini_httpd değil, Go panel: `x28panel -addr :5000,:2017` (boot'taki mini_httpd 2017 satırı `#`).
- Silindi (hiçbir yerde kullanılmadığı kontrol edildi): www'deki .bak'lar, stats.json, cpustats.cgi, modem.cgi;
  xray'deki .bak/.new'ler, dns.json, active_profile, profiles/, bin/xray.bak (34 MB); /data/stats.sh, panel.log, xray.log, install/.
- `stats.cgi` + `getsig.sh` kalıyor: run.sh'nin mini_httpd yedek modu bunları kullanır.
- `/data/backup_20261108/` kullanıcı onayıyla silindi; tek yedek `/data/backup_20261112/`.

## Sonuç
- RAM: ~424 MB → ~360 MB
- Açılışta çalışan süreçler: x28panel + run.sh, carrier_guard.sh, watchdog.sh, ram_clean.sh, xray.bin, hev-socks5-tunnel
- Kalan: 2017'de kopya panel (mini_httpd, eski shell stats.cgi) hâlâ çalışıyor — zararsız, kaldırılabilir.

## Panel derleme / yükleme
Go kurulu değil; taşınabilir Go 1.24.4 kullanıldı (go.dev/dl → go1.24.4.windows-amd64.zip).

```powershell
$env:GOOS="linux"; $env:GOARCH="arm64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags "-s -w" -o x28panel .
```

Yükleme: `araclar/serve` ile PC'den sun (`serve.exe <klasör>`, 192.168.70.126:8099),
modemde `wget` ile `/data/x28panel/x28panel.new` indir → md5 kontrol → `mv` → `kill $(pidof x28panel)`
(run.sh yeni sürümü otomatik başlatır).

---

## 10 Aralık 2026 — Xray v26.11.9 yükseltmesi, RAM/panel kilitlenme fixleri ve Modem Hakkında sekmesi

1. **Xray-core v1.8.24 → v26.11.9 (`files/data/xray/bin/xray.bin`):**
   - `too many open files` (`12345`/`1080`) hatası kök nedeni bulundu: `ulimit -n` 4096 idi ve `connIdle` 180 sn idi.
   - `bin/xray` içine `ulimit -n 32768` ve `GOGC=25 GOMEMLIMIT=56MiB` eklendi; `config.json.example` içinde `connIdle: 60` yapıldı ve `v26.11.9`'da kaldırılan `allowInsecure` yerine `verifyPeerCertByName` kullanıldı.
2. **Oto başlatma kapalıyken Xray/TUN açılma hatası (`boot.hook`, `install.sh`):**
   - `boot.hook` içindeki `[ ! -f /data/xray/autostart ] && return 0` satırı yalnızca `start_panel()` fonksiyonunu kesiyordu; alttaki `autostart_xray.sh &` ve `watchdog.sh &` koşulsuz çalıştığı için Xray ve `tun0` her açılışta kalkıyordu.
   - `autostart_xray.sh` çağrısı `if [ -f /data/xray/autostart ]; then ... else touch /tmp/xray_stopped; fi` ile koşullandırıldı.
3. **RAM şişmesi ve panel kilitlenmesi kök nedenleri düzeltildi:**
   - **Kernel VM/Conntrack (`files/etc/sysctl.d/99-x28-mem.conf` + `install.sh`):** Önceki `/etc/rc.local` dosyasında `exit 0` komutu `echo 10 > /proc/sys/vm/swappiness` satırından önce geldiği için `swappiness=100` kalıyor, `zram0` swap'ı agresif dolduruyordu. `swappiness=10`, `vfs_cache_pressure=150`, `nf_conntrack_tcp_timeout_established=600`, `nf_conntrack_udp_timeout_stream=90` kalıcı hale getirildi.
   - **Panel & CGI eşzamanlılık (`run.sh`, `cmd.cgi`, `start.sh`, `watchdog.sh`, `ttl.sh`):** `x28panel` için `ulimit -n 4096`, `GOGC=25 GOMEMLIMIT=24MiB` eklendi; `iptables` çağrılarına `-w 5` (`ipt()`) eklenerek `xtables lock` yarışları giderildi; `cmd.cgi` `a=start`/`a=restart` HTTP isteğini 30sn bloklamak yerine arka planda detach edecek şekilde değiştirildi; `a=getlog` değişken şişirmesi olmadan `tail -120` stream ediyor. `start.sh` artık proxy sunucu hostunu `/data/xray/config.json` içinden dinamik okuyor.
   - **Arayüz polling koruması + Yeni Sekme (`index.html`, `info.cgi`):** `pollStatus`, `updateSig`, `loadXrayLog`, `syncTime` çağrılarına tek-uçuş kilidi, 3.5sn `AbortController` timeout ve `document.hidden` kontrolü eklendi; panel log tamponu 150 satırla sınırlandı; `Log` yanına `⋮` (`Modem Hakkında`) sekmesi ve `/info.cgi` uç noktası eklendi.
   - **`ram_clean.sh`:** 60 sn döngüde 6 log dosyasını 200 KB üstünde kırpar ve yalnızca `MemAvailable < 64 MB` olduğunda `drop_caches=1` çalıştırır.

---

## 10 Aralık 2026 (devam) — Sıfır Bağımlılıklı Go Monorepo Yeniden Yazımı ve Mühendislik Dokümantasyonu

Tüm kabuk CGI betikleri (`cmd.cgi`, `band.cgi`, `ttl.cgi`, `info.cgi`, `stats.cgi`) ve arka plan kabuk döngüleri (`start.sh`, `autostart_xray.sh`, `watchdog.sh`, `ram_clean.sh`, `ttl.sh`) tek bir statik Go monoreposunda (`github.com/kimsesizbir/ZLTX28-5GLAB-v2`, **sıfır dış bağımlılık / stdlib-only**, "1 özellik = 1 dosya") birleştirildi ve ayrı private `kimsesizbir/ZLTX28-5GLAB-v2` reposuna taşındı (eski kabuk sürümü `backup/legacy-pre-go-rewrite` dalında ve orijinal `ZLTX28-5GLAB` reposunda dokunulmadan korundu):

1. **Yeni Monorepo Yapısı:**
   - `cmd/x28panel` (`main.go`, `wire.go`) + `cmd/x28serve` (`main.go`)
   - `internal/{config,platform,firewall,xray,modem,telemetry,geo,diag,daemon,server,server/handlers}` (10 birim testli paket; Windows host'ta `go vet` ve `go test -v ./...` %100 geçer).
   - `third_party/` (4 binary MD5 byte-byte korundu), `web/index.html`, `deploy/{bin,modem,fallback,tn.ps1}`, `scripts/{build.ps1,test.ps1}`.
   - Derlenen `deploy/bin/x28panel`: **7,405,728 B** (`7.06 MiB`, `go1.27.4`, `linux/arm64`, `CGO_ENABLED=0`), MD5: `5640f5782bf5f6f4275a9a79e7837a56`.
2. **Kritik Hata Düzeltmeleri ve Güvenlik İyileştirmeleri:**
   - **Runtime bellek ayarı (`internal/config/runtime.go`):** Eski `main.go` içindeki `SetGCPercent(50)` / `SetMemoryLimit(12MiB)` çağrılarının `run.sh` ortam değişkenlerini ezme hatası giderildi; artık yalnızca `GOGC` / `GOMEMLIMIT` set edilmemişse varsayılan (`25` / `24MiB`) uygulanır.
   - **5G NR Bant Bitmask Hassasiyeti (`internal/modem/band_lock.go`):** Eski `awk` 53-bit float sınırı nedeniyle `n78` (`2^77`) bitmask'ında oluşan hassasiyet kaybı `math/big.Int` ile kesinleştirildi.
   - **`band.cgi?a=scan` JSON Düzeltmesi (`internal/modem/operator.go`):** Eski betiğin bozuk JSON dizisi üreten grep/sed çıktısı gerçek JSON çözümlemesiyle düzeltildi; `atcmd` girdilerine katı sayısal whitelist eklendi; 20 sn radyo soğuma kilidi (`sync.Mutex` + `/tmp/band_cgi.last`) korundu.
   - **Süreç Yönetimi ve Atomik Yazım:** `xray.bin` doğrudan `RLIMIT_NOFILE=32768`, `GOGC=25`, `GOMEMLIMIT=56MiB` ile başlatılır; `config.json`/`profiles.json`/`index.html`/`ttl_value` yazımları `AtomicFileWrite` kullanır; `updgeo` OpenWrt CA eksikliğinde TLS fallback ile çalışır; `info.cgi` `xray.bin version` çıktısını dosya stat anahtarıyla önbellekler.
   - **Sadeleştirilmiş Açılış & Güvenli Kurulum:** `deploy/modem/etc/init.d/boot.hook` `# --- ZLTX28-5GLAB-BEGIN/END ---` işaretleriyle yalnızca `run.sh &` başlatır (`boot_autostart`, `watchdog`, `ram_cleaner` artık `x28panel` içinde). `install.sh` çalışan binary'lerde `ETXTBSY` önlemek için atomik temp+mv kullanır ve `mini_httpd` acil yedek modu için `deploy/fallback/` betiklerini kurar (`--no-fallback` ile atlanabilir).
3. **Mühendislik Dokümantasyonu (`docs/`):**
   - `docs/ARCHITECTURE.md`, `docs/SPECS.md`, `docs/ROADMAP.md`, `docs/HANDOFF.md`, `docs/RUNBOOK.md` oluşturuldu; `README.md` ve `MANIFEST.md` güncellendi.

---

## 11 Aralık 2026 — Faz 2: Modüler Web UI (`go:embed` + Gzip/ETag), Tek-Geçişli `procfs` ve Canlı ZLT X28 Benchmark

1. **Modüler Sıfır-Bağımlılıklı Web Arayüzü (`web/`, 19 dosya):**
   - 3,585 satırlık monolitik `web/index.html`, hiçbir npm/Node derleme adımı olmadan 19 odaklanmış dosyaya bölündü: `web/embed.go` (`//go:embed index.html css js`), `web/index.html` (653 satır), `web/css/{tokens,layout,components,pages}.css` (4 dosya) ve `web/js/{core,nav,dashboard,profiles-uri,profiles,routing,config,geo,ttl,modem,logs,about,boot}.js` (13 dosya, tüm `XFUSE_*` yamalarının nihai davranışları %100 korundu).
   - `install.sh` (`copy_web_tree`): `*.go` hariç `index.html`, `css/*`, `js/*` ağacını atomik olarak `/data/www` altına kurar ve canlı `config.json`/`profiles.json` dosyalarını korur.
2. **`go:embed` + Disk-Override + `-embed-ui` + Gzip & ETag (`internal/server`):**
   - Varsayılan modda disk-override (`/data/www` → yoksa gömülü `web.FS`), `-embed-ui` bayrağında doğrudan RAM `web.FS` sunumu eklendi; `*.json` dosyaları her zaman diskten (`Cache-Control: no-cache` + `ETag`/`304`) okunur.
   - `web.FS` varlıkları için açılışta tek seferlik `gzip.BestCompression` + SHA-256 `ETag` ön-hesaplaması ve dinamik `.cgi` yanıtları için `sync.Pool` tabanlı `GzipMiddleware` (`compress.go`) eklendi.
3. **Sıfır-`lstat` Tek-Geçişli `/proc` Tarayıcı (`internal/platform/procfs.go`):**
   - `os.ReadDir` yerine `Readdirnames(-1)` + `[1024]byte` yığın tamponu ve tek geçişte çoklu süreç eşleyen `FindPIDsMulti` eklendi (`info.go` ve `xray/status.go` tek `/proc` geçişine indirildi).
4. **Canlı ZLT X28 (`192.168.70.1:5050 -no-daemon -embed-ui`) Doğrulama, Benchmark & Kök Neden Bulguları:**
   - **Yeni `deploy/bin/x28panel`:** **7,667,872 B** (`7.31 MiB`, `go1.27.4`, `linux/arm64`, `CGO_ENABLED=0`), MD5: **`4dd4ce9e2bf6f334b4f17ff928ca8a74`**. Canlı ayak izi: `VmRSS = 11.36 MiB` (`VmHWM = 12.41 MiB`), `11 FD`.
   - **Arayüz Boyutu & Hızı:** 18 dosyalık tam UI paketi kablo üzerinde `184.5 KiB → 41.1 KiB` (`42,078 B` gzip — **%77.7 küçülme / 4.5x**), paralel yükleme **52.3 ms**, ikinci yüklemede `304 Not Modified` (`0 B`).
   - **API Hızlanmaları (Canlı Cihaz):** `/info.cgi` `234.2 ms` (Faz 1 `411 ms`'den %43, eski v1 `1,483 ms`'den **6.3x hızlı**), `/cmd.cgi?a=status` `140.6 ms` (%36 hızlı), `/band.cgi?a=status` `138.2 ms` (2.8x hızlı), `/cmd.cgi?a=geoinfo` `8.7 ms` (547x hızlı), `/cmd.cgi?a=getlog` `8.0 ms` (`1.6 KiB` gzip — 10x küçük), `/cmd.cgi?a=tcpping` `5.1 ms`.
5. **Canlı RAM & NAND Kararlılık Düzeltmeleri (Uygulandı):**
   - **`logd` Halkalı Tampon Küçültmesi (`install.sh`):** Quectel RIL debug loglarıyla ~30 MB RSS'e şişen `/sbin/logd -S 10240` için `uci set system.@system[0].log_size='256'` + `log reload` eklendi (~14–29 MB kalıcı RAM kazancı).
   - **Xray `GOMEMLIMIT=72MiB` + Satır İçi Özel CIDR/Domain (`manager.go`, `bin/xray`, `config.json.example`, `web/js/{routing,config}.js`):** Başlangıç GC/swap fırtınasını önlemek için `GOMEMLIMIT` `56MiB → 72MiB` yükseltildi; `geoip:private`/`geosite:private` kuralları satır içi RFC1918/RFC4193 CIDR ve `domain:local/lan/localhost` kurallarıyla değiştirildi (AdBlock kapalıyken 26.6 MB `.dat` dosyalarının belleğe yüklenmesi tamamen atlanır).
   - **Xray Hata Günlüğü `tmpfs` Geçişi (`/tmp/xray-error.log`):** UBIFS NAND yazma fırtınalarını önlemek için varsayılan `log.error` yolu `/tmp/xray-error.log` yapıldı; `install.sh` mevcut `config.json` dosyalarını yedekli olarak taşır, `logs.go` ve `ram_cleaner` hem `/tmp/xray-error.log` hem eski `/data/xray/logs/error.log` yolunu destekler.

---

## 11 Aralık 2026 (devam) — Xray başlamama + panel ping düzeltmeleri (canlı cihazda doğrulandı)

Temiz bir X28'e kurulum sonrası profil eklenince Xray'in başlamaması ve profil ping'inin çalışmaması üzerine:

1. **TLS şeması (`web/js/profiles-uri.js`):** `xfBuildOutbound`, Xray-core **26.11.9'da kaldırılan** `allowInsecure: true` üretiyordu; `xray run -test` RC=23 veriyor, başlatma `/dev/null`'a gittiği için logda görünmüyordu. Artık şablon config ile aynı şekilde `verifyPeerCertByName: f.addr` üretiliyor.
2. **Zincir yeniden oluşturma (`internal/firewall/iptables.go`):** `recreateChain` (flush+delete+create), zincir PREROUTING/OUTPUT jump'ı ile hâlâ referanslıyken `-X`/`-N` hatası verip `XRAY`/`UDPTUN` zincirlerini boş bırakıyordu (watchdog döngüsünde kalıcı). Artık zincir varsa flush edip yeniden kullanılıyor; regresyon testi eklendi.
3. **Profil ping (`internal/diag/tcpping*.go`, `web/js/profiles.js`):** Ayrı 2 sn'lik DNS ön-çözümü ve yutulan hata mesajı kaldırıldı; DNS+dial aynı deneme süresinde (4 sn x 2), hata detayı dönüyor. Linux'ta dial socket'i `fwmark 0xff` ile işaretleniyor (`XRAYOUT` 0xff'i RETURN eder) — böylece ölçüm TUN loopback'ten sahte `1ms` yerine doğrudan WAN handshake süresi. UI tarafında host/port artık `xfParse(link)`'ten alınıyor (port yoksa 443, 80 değil), fetch'e 15 sn timeout eklendi.
4. **Modem içi ICMP (`internal/firewall/router_out.go`):** `XRAYOUT`'a `-p icmp -j RETURN` eklendi; hev ICMP taşıyamadığı için modem shell'inden `ping` %100 loss veriyordu, artık doğrudan WAN'dan gidiyor.

Yeni `deploy/bin/x28panel`: **7,733,408 B** (`7.38 MiB`, `go1.27.4`, `linux/arm64`, `CGO_ENABLED=0`), MD5: `648d3253f0fcd95a3bf9415f1c5d79a5`. Canlı doğrulama: iki profil de gerçekçi ms değerleriyle pingleniyor, modem ping'i %0 loss, trafik (HTTP 200/204) sorunsuz.

---

## 11 Aralık 2026 (devam) — FF.DEV ilhamıyla klasör/bağımlılık + gizlilik paketi

`fckfavor/modem-archive` (`archive/x28-xray-manager` dalı) yapısındaki domain paketleri, CI ve bağımlılık disiplini incelenerek uyarlandı (sıfır dış bağımlılık ilkesi korunarak):

1. **Panel auth (`internal/auth`, `internal/server/router.go`, CLI `auth`):** Opsiyonel HTTP Basic Auth; kimlik `/data/xray/auth.json` içinde **0600** saklanır, dosya yoksa panel açıktır (kilitlenme riski yok). `x28panel auth set|clear|status` ile telnetten yönetilir; middleware tüm route'ları (statik `config.json`/`profiles.json` dahil) korur, CORS preflight'a izin verir, her istekte dosyayı yeniden okur (restart'sız geçerli). Canlıda geçici kullanıcıyla 401→200→clear→200 doğrulandı, cihaz auth'suz bırakıldı.
2. **Profil depolama (`internal/profiles`):** `profiles.json` artık domain paketi üzerinden atomik+JSON doğrulamalı yazılıyor; tarayıcı tarafında `localStorage` kopyası ve koda gömülü örnek profiller (relay host/IP içeren sahte kayıtlar) kaldırıldı — modem dosyası tek otorite.
3. **Bağımlılık disiplini (`docs/DEPENDENCIES.md`, `scripts/fetch-deps.ps1`, `Makefile`, `.github/workflows/build.yml`):** Go/npm sıfır bağımlılık politikası dokümante edildi; `third_party/` binary'leri artık upstream URL + MD5 ile tekrar çekilip doğrulanabiliyor (Xray **v26.11.9**, hev **2.14.4**, geoip **202611112204**, geosite **202611072203** — dördü de script ile doğrulandı). CI: vet+test+linux/arm64 build, tag'de release asset.
4. **Klasör:** Yeni domain paketleri (`auth`, `profiles`) mevcut mimariye eklendi; dağıtım yolları (`deploy/`, `third_party/`, `web/`) `install.sh`/`kur.ps1` uyumu için bilinçli olarak değiştirilmedi.

Yeni `deploy/bin/x28panel`: **7,733,408 B** (`7.38 MiB`, `go1.27.4`, `linux/arm64`, `CGO_ENABLED=0`), MD5: `9ce33c57850076899db075f432edae77`.

---

## 11 Aralık 2026 (devam) — Sadece online lisans doğrulama (Cloudflare, fail-closed)

`https://license.ddgn.shop` (FF.DEV License Panel: Pages + D1 + KV, Ed25519) üzerine **offline'sız** lisans kapısı eklendi (`internal/license`, v2.1.0):

1. **Akış:** Her açılışta `POST /activate` (ilk) veya `POST /refresh` (sonrakilerden) ile online doğrulama; çalışırken saatlik refresh. Yanıttaki `ffd1.<payload>.<ed25519_sig>` token'ı, ürüne ("ZLT X28 5G Lab", `a8d2408ec596f6b2`) ait gömülü Ed25519 public key ring'i ile doğrulanmadan (imza + install_id bağlama + exp) aktivasyon kabul edilmiyor; sahte sunucu/MITM `ok:true` dönse bile geçemez. Key rotasyonu `-ldflags -X .../license.LicensePublicKeys` ile.
2. **Fail-closed davranış:** Doğrulama başarısız/ağ yoksa panel **lisans modunda** açılır: `/` → `/license` sayfasına yönlenir, sadece lisans ekranı + `license_status|activate|refresh` çalışır; tüm API/static 403, supervisor/Xray kapalı, `boot_autostart` ve `watchdog` lisanssız Xray başlatamaz, CLI `xray start|restart` taze online kontrol olmadan reddeder. Aktivasyon başarılı olunca supervisor+periodic ilk kez başlar; periyodik refresh düşerse Xray durdurulur ve kapı tekrar kapanır.
3. **Kimlikler:** `install_id` (kalıcı, `/data/xray/install_id`) + `hwid` (br0/eth0 MAC SHA-256) her istekte gönderilir; anahtar/token `/data/xray/license.key` + `license.json` içinde **0600**. Tersten mühendislikle tek nokta yamanın yetmemesi için kontroller açılış + istek gate'i + watchdog/boot + CLI'da dağıtık; ancak istemci tarafı kilidin mutlak aşılmaz olmadığı (ısrarlı binary yamalama) notu: asıl otorite sunucunun token'ı + uzaktan devre dışı bırakma yeteneğidir.
4. **Giriş:** Panel UI lisans sayfası veya `x28panel license set|status|refresh|clear` CLI.

Canlı doğrulama: sahte anahtar modemden sunucuya ulaşıp sunucu hatasıyla reddedildi (TLS+online yolu çalışıyor), `/license` 200 + API 403 + CLI restart RC=1 + Xray süreci yok. Gerçek aktivasyon, cihaz sahibinin kendi anahtarını lisans sayfasından girmesiyle yapılır.

Yeni `deploy/bin/x28panel`: **7,733,408 B** (`7.38 MiB`, `go1.27.4`, `linux/arm64`, `CGO_ENABLED=0`), MD5: `a8e8ba7023971c5df4e98acfd3b5a553`.
