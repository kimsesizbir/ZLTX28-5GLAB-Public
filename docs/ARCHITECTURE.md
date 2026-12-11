# Mimari — ZLTX28-5GLAB-v2

ZLT X28 5G CPE (MediaTek MT6890 / Quectel RG500L-EU, OpenWrt 19.07, `linux/arm64`) üzerinde çalışan, sıfır dış bağımlılıklı (yalnızca Go standart kütüphanesi, `CGO_ENABLED=0`) yönetim paneli, ağ yönlendirme (TProxy/TUN) ve servis gözcüsü monoreposunun sistem mimarisi.

---

## 1. Tasarım İlkeleri

- **Tek Binary, Çok Görev (`x28panel`):** Eski yapıda `x28panel` yalnızca `/stats.cgi` uç noktasını yerli olarak sunuyor, geri kalan 4 CGI betiği (`cmd.cgi`, `band.cgi`, `ttl.cgi`, `info.cgi`) ve 4 arka plan kabuk betiği (`autostart_xray.sh`, `watchdog.sh`, `ram_clean.sh`, `start.sh`) her istekte/döngüde onlarca BusyBox alt süreci (`awk`, `sed`, `grep`, `pgrep`, `curl`, `openssl`) çatallıyordu. Yeni mimaride tüm HTTP API, servis yaşam döngüsü ve arka plan gözcüleri tek bir statik Go binary'sinde birleştirilmiştir.
- **"1 Özellik = 1 Dosya" İlkesi:** Monolitik "god file" yapısından kaçınılır. Her paket yalnızca tek bir sorumluluk alanını kapsar; paket içindeki her `.go` dosyası tek bir alt özelliği uygular (örn. `internal/firewall/ttl.go`, `internal/modem/cooldown.go`, `internal/server/handlers/cmd_geo.go`).
- **İnce HTTP Adaptörleri:** `internal/server/handlers/` altındaki handler'lar yalnızca HTTP parametrelerini okur, ilgili domain servisini çağırır ve JSON/metin yanıtını yazar; iş mantığı içermez.
- **Sıfır Dış Bağımlılık (`go.mod`):** Üçüncü parti Go paketi kullanılmaz (`stdlib-only`). Bu sayede çapraz derleme deterministik kalır, binary boyutu düşük tutulur ve tedarik zinciri riski sıfırlanır.
- **Çapraz Platform Test Edilebilirlik:** Tüm sistem çağrıları (`iptables`, `ip`, `atcmd`, `http.cgi`) `platform.CmdRunner` arayüzü üzerinden soyutlanır; Linux'a özgü syscall'lar (`Statfs`, `Rlimit`, `Setsid`, `Uname`) `_linux.go` / `_other.go` build tag'leri ile ayrılır. Böylece birim testleri Windows geliştirme makinesinde doğrudan `go test ./...` ile çalışır.

---

## 2. Monorepo Dizin Yapısı

```text
ZLTX28-5GLAB-v2/
├── go.mod                          # module github.com/kimsesizbir/ZLTX28-5GLAB-v2 (go 1.24, 0 dış bağımlılık)
├── install.sh                      # Modem kurulum ve yükseltme betiği (repo kökünde)
├── kur.ps1                         # PC tek-satır LAN kurulum betiği (gh + yerel HTTP + telnet)
├── README.md                       # Genel bakış ve hızlı kurulum
├── MANIFEST.md                     # Hedef cihaz bilgileri ve binary MD5 bütünlük tablosu
├── NOTLAR.md                       # Kronolojik değişiklik ve arıza analizi günlüğü
│
├── cmd/
│   ├── x28panel/
│   │   ├── main.go                 # CLI alt komut dağıtıcısı (serve, xray, ttl, info, version)
│   │   └── wire.go                 # Bağımlılık enjeksiyonu (config -> platform -> servisler -> server/daemon)
│   └── x28serve/
│       └── main.go                 # PC dosya aktarım HTTP sunucusu (0.0.0.0:8099, graceful shutdown)
│
├── internal/
│   ├── config/                     # Merkezi yollar, çalışma zamanı bütçeleri ve atomik dosya yazımı
│   │   ├── paths.go                # Tüm /data/*, /tmp/*, /etc/* yol tanımları
│   │   ├── runtime.go              # Dinleme adresleri, docRoot, env-duyarlı GOGC/GOMEMLIMIT
│   │   ├── store.go                # AtomicFileWrite (temp + fsync + chmod + rename)
│   │   └── store_test.go
│   ├── platform/                   # İşletim sistemi soyutlama katmanı (OS / procfs / sysfs)
│   │   ├── runner.go               # CmdRunner arayüzü (Run, CombinedOutput, RunWithInput, StartDetached)
│   │   ├── procfs.go               # /proc/meminfo, /proc/stat, /proc/uptime, /proc/loadavg, /proc/<pid>/*
│   │   ├── sysfs.go                # thermal_zone0, net stats, THP madvise, drop_caches
│   │   ├── devinfo.go              # /tmp/.devinfo_module_data ayrıştırıcı
│   │   ├── netiface.go             # br0/ccmni1 IPv4 CIDR, tun0 varlık, default route bekleme
│   │   ├── process.go              # SIGHUP bağışık detach, RLIMIT_NOFILE, env enjeksiyonu, PID eşleme
│   │   ├── system.go               # DiskUsage, SetSystemTime, Reboot, UnloadModules, KernelInfo
│   │   ├── *_linux.go / *_other.go # Build-tag ile ayrılmış Linux syscall yardımcıları
│   │   └── platform_test.go
│   ├── firewall/                   # Ağ kuralları (iptables/ip6tables -w 5, ip rule/route)
│   │   ├── iptables.go             # -w 5 sarmalayıcı ve ortak özel/ayrılmış CIDR listeleri
│   │   ├── tproxy.go               # nat XRAY zinciri ve PREROUTING bağlantısı
│   │   ├── udptun.go               # mangle UDPTUN, fwmark 100 (0x64), tablo 100 rotası
│   │   ├── router_out.go           # mangle XRAYOUT ve nat XRAYDNS (1.1.1.1:53 DNAT)
│   │   ├── ttl.go                  # mangle POSTROUTING IPv4 TTL / IPv6 HL (tek doğruluk kaynağı)
│   │   └── firewall_test.go
│   ├── xray/                       # Xray-core + hev-socks5-tunnel yaşam döngüsü
│   │   ├── manager.go              # StartAsync/StartSync/Stop/Restart, mutex + lockfile
│   │   ├── status.go               # xray/tun/tproxy/autostart durum sorgusu
│   │   ├── hosts.go                # config.json'dan proxy host okuma ve /etc/hosts sabitleme
│   │   ├── tun.go                  # hev-socks5-tunnel başlatma/durdurma ve tun0 + tablo 100 yönetimi
│   │   ├── autostart.go            # /data/xray/autostart bayrak yönetimi
│   │   ├── logs.go                 # error.log son N satır okuma ve log temizleme
│   │   └── xray_test.go
│   ├── modem/                      # ZLT X28 radyo, bant, şebeke ve hücre kilidi kontrolü
│   │   ├── cooldown.go             # 20 sn radyo sıfırlama soğuma kilidi (mutex + /tmp/band_cgi.last)
│   │   ├── zlt_client.go           # /tzwww/cgi-bin/http.cgi CGI istemcisi + SHA-256 oturum açma
│   │   ├── atcmd.go                # Girdi doğrulamalı atcmd sarmalayıcı (enjekte korumalı)
│   │   ├── band_lock.go            # math/big bitmask (n78 dahil) ile LTE/NR bant kilitleme ve sıfırlama
│   │   ├── network_mode.go         # cmd 256 ağ modu okuma/yazma (auto_select'te bant kilit açma)
│   │   ├── operator.go             # cmd 116 PLMN tarama (düzeltilmiş JSON) + AT+COPS kayıt/otomatik
│   │   ├── cell_lock.go            # AT+QNWLOCK 4G hücre kilitleme/kaldırma
│   │   └── modem_test.go
│   ├── telemetry/                  # Gerçek zamanlı sistem ve hücresel telemetri
│   │   ├── signal.go               # devinfo -> SignalMetrics (PLMN/operatör/CA/MIMO/MCS/kota)
│   │   ├── stats.go                # Thread-safe CPU% ve ccmni1 dl/ul delta hesaplayıcı (/stats.cgi)
│   │   ├── info.go                 # Sistem özeti ve önbellekli xray.bin sürüm bilgisi (/info.cgi)
│   │   └── telemetry_test.go
│   ├── geo/                        # geoip.dat / geosite.dat yönetimi
│   │   ├── info.go                 # Dosya boyutu ve tarih (YYYY-MM-DD) sorgusu
│   │   ├── updater.go              # Native net/http indirme, CA-fallback TLS, atomik değişim
│   │   ├── deleter.go              # Whitelist doğrulamalı (geoip|geosite) silme
│   │   └── geo_test.go
│   ├── diag/                       # Ağ tanılama
│   │   ├── tcpping.go              # DNS hariç saf TCP handshake gecikme ölçümü (2 deneme, en iyi ms)
│   │   └── tcpping_test.go
│   ├── daemon/                     # Birleşik arka plan gözcüleri
│   │   ├── supervisor.go           # Context iptalli ve panic-kurtarmalı işçi yöneticisi
│   │   ├── boot_autostart.go       # Açılışta 25 sn bekleme + autostart bayrağına göre Xray başlatma
│   │   ├── watchdog.go             # Uptime >= 35 sn sonrası 10 sn döngü (Xray/TProxy/XRAYOUT/XRAYDNS/TTL)
│   │   ├── ram_cleaner.go          # Çekirdek modül boşaltma + 60 sn log kırpma + koşullu drop_caches
│   │   └── daemon_test.go
│   └── server/                     # HTTP sunucu, sıkıştırma ve yönlendirici
│       ├── server.go               # Çoklu port dinleme (:5000,:2017), timeout, panic recovery, graceful shutdown
│       ├── compress.go             # sync.Pool tabanlı GzipMiddleware (çift sıkıştırma/304 korumalı)
│       ├── router.go               # Eski CGI yollarının (/stats.cgi, /info.cgi, /ttl.cgi, /band.cgi, /cmd.cgi) dağıtımı
│       ├── respond.go              # WriteJSON, WriteOK, WriteErr, WriteText + CORS/no-cache başlıkları
│       └── handlers/
│           ├── stats.go            # /stats.cgi
│           ├── info.go             # /info.cgi
│           ├── ttl.go              # /ttl.cgi
│           ├── band.go             # /band.cgi
│           ├── cmd_service.go      # /cmd.cgi (start, stop, restart, status, tun_*, tproxy_*, autostart_*)
│           ├── cmd_config.go       # /cmd.cgi (save_profiles, save_config, save_html)
│           ├── cmd_logs.go         # /cmd.cgi (read_log, getlog, clearlog)
│           ├── cmd_geo.go          # /cmd.cgi (geoinfo, updgeo, delgeo)
│           ├── cmd_system.go       # /cmd.cgi (tcpping, reboot, time_sync)
│           ├── static.go           # Disk-override + go:embed web.FS, ön-sıkıştırılmış gzip ve SHA-256 ETag/304
│           └── handlers_test.go
│
├── web/                            # Modüler sıfır-bağımlılıklı Web UI (19 dosya, bundler/npm yok)
│   ├── embed.go                    # //go:embed index.html css js -> var FS embed.FS
│   ├── index.html                  # Temiz HTML kabuğu (653 satır, sıralı klasik <script> yükleme)
│   ├── css/                        # tokens.css, layout.css, components.css, pages.css (4 dosya)
│   └── js/                         # core, nav, dashboard, profiles-uri, profiles, routing, config,
│                                   # geo, ttl, modem, logs, about, boot (13 dosya, her biri <500 satır)
├── third_party/                    # Değiştirilmemiş dış binary ve veri dosyaları (birebir MD5)
│   ├── xray.bin                    # Xray-core v26.11.9 (linux/arm64)
│   ├── hev-socks5-tunnel           # UDP TUN tüneli (linux/arm64)
│   ├── geoip.dat                   # GeoIP kural veritabanı
│   └── geosite.dat                 # GeoSite kural veritabanı
├── deploy/
│   ├── bin/                        # Çapraz derlenmiş x28panel (linux/arm64) çıktısı
│   ├── modem/                      # Modem dosya sistemine kopyalanan şablon ve betikler
│   │   ├── data/x28panel/run.sh
│   │   ├── data/xray/bin/xray
│   │   ├── data/xray/{tun_config.yml, config.json.example}
│   │   ├── data/www/{config.json.example, profiles.json.example}
│   │   └── etc/{init.d/boot.hook, sysctl.d/99-x28-mem.conf}
│   ├── fallback/                   # mini_httpd acil yedek modu için orijinal kabuk CGI betikleri
│   └── tn.ps1                      # PC telnet komut yardımcısı
├── scripts/
│   ├── build.ps1                   # linux/arm64 x28panel + host x28serve derleme ve MD5 çıktısı
│   └── test.ps1                    # go vet ./... ve go test -v ./...
└── docs/                           # Mühendislik dokümantasyonu
    ├── ARCHITECTURE.md
    ├── SPECS.md
    ├── ROADMAP.md
    ├── HANDOFF.md
    └── RUNBOOK.md
```

---

## 3. Paket Bağımlılık Grafiği

Bağımlılıklar kesinlikle tek yönlü ve çevrimsizdir (DAG). Üst katmanlar yalnızca kendi alt katmanlarını içe aktarır; domain paketleri HTTP katmanından (`internal/server`) habersizdir.

```mermaid
flowchart TD
    CMD["cmd/x28panel (main.go, wire.go)"]
    SRV["internal/server (server, router, respond)"]
    HDL["internal/server/handlers (10 ince handler)"]

    DMN["internal/daemon (supervisor, boot_autostart, watchdog, ram_cleaner)"]
    XRY["internal/xray (manager, status, hosts, tun, autostart, logs)"]
    MDM["internal/modem (cooldown, zlt_client, atcmd, band_lock, network_mode, operator, cell_lock)"]
    TEL["internal/telemetry (signal, stats, info)"]
    GEO["internal/geo (info, updater, deleter)"]
    DIA["internal/diag (tcpping)"]

    FW["internal/firewall (iptables, tproxy, udptun, router_out, ttl)"]
    PLT["internal/platform (runner, procfs, sysfs, devinfo, netiface, process, system)"]
    CFG["internal/config (paths, runtime, store)"]

    CMD --> SRV
    CMD --> HDL
    CMD --> DMN
    CMD --> XRY
    CMD --> MDM
    CMD --> TEL
    CMD --> GEO
    CMD --> DIA
    CMD --> FW
    CMD --> PLT
    CMD --> CFG

    SRV --> HDL
    HDL --> XRY
    HDL --> MDM
    HDL --> TEL
    HDL --> GEO
    HDL --> DIA
    HDL --> FW
    HDL --> PLT
    HDL --> CFG

    DMN --> XRY
    DMN --> FW
    DMN --> PLT
    DMN --> CFG

    XRY --> FW
    XRY --> PLT
    XRY --> CFG

    MDM --> PLT
    MDM --> CFG
    TEL --> PLT
    TEL --> CFG
    GEO --> CFG
    FW --> PLT
    FW --> CFG
```

```text
Katman 4 (Giriş)   : cmd/x28panel, cmd/x28serve
Katman 3 (HTTP)    : internal/server -> internal/server/handlers
Katman 2 (Domain)  : internal/daemon, internal/xray, internal/modem,
                     internal/telemetry, internal/geo, internal/diag
Katman 1 (Altyapı) : internal/firewall -> internal/platform -> internal/config
```

---

## 4. Ağ Trafik Akışı (TProxy + UDP TUN + Router OUTPUT)

ZLT X28 üzerinde üç ayrı trafik yolu yönetilir:
1. **LAN TCP (`br0`):** `iptables nat PREROUTING` → `XRAY` zinciri → özel ağlar, `192.168.70.1:443` ve `mark 0xff` hariç tüm TCP trafiği `REDIRECT --to-ports 12345` ile Xray `dokodemo-door` girişine yönlendirilir.
2. **LAN UDP (`br0`):** `iptables mangle PREROUTING -i br0 -p udp` → `UDPTUN` zinciri → `mark 5` (`hev-socks5-tunnel` çıkış işareti), `mark 0xff` ve özel ağlar hariç paketlere `MARK --set-mark 100` (`0x64`) vurulur → `ip rule fwmark 100 lookup 100 pref 100` → `table 100` varsayılan rotası `dev tun0` (`10.0.0.1`, MTU 1500) → `hev-socks5-tunnel` → yerel `127.0.0.1:1080` SOCKS5 UDP → Xray.
3. **Router Kendi Trafiği (`OUTPUT`):**
   - `mangle OUTPUT` → `XRAYOUT` zinciri: `mark 5`, `mark 0xff`, özel ağlar ve çözümlenmiş uzak proxy sunucu IP'si (`PROXYIP`) `RETURN` ile geçer; kalan tüm router kaynaklı paketler `MARK 100` alarak `tun0` üzerinden tünele girer.
   - `nat OUTPUT` → `XRAYDNS` zinciri: `mark 5`, `mark 0xff` ve özel ağlar hariç router'ın dış DNS sorguları (TCP/UDP port 53, ISP DNS'leri dahil) `DNAT --to-destination 1.1.1.1:53` ile Cloudflare DNS'e zorlanır ve `XRAYOUT` sayesinde tünelden çıkar.
4. **WAN TTL/HL Manipülasyonu (`ccmni1`):** `mangle POSTROUTING -o ccmni1` üzerinde isteğe bağlı IPv4 `TTL --ttl-set <N>` ve IPv6 `HL --hl-set <N>` uygulanır.

```mermaid
flowchart LR
    subgraph LAN["LAN İstemcileri (br0)"]
        TCP_IN["LAN TCP"]
        UDP_IN["LAN UDP"]
    end

    subgraph ROUTER["ZLT X28 (OpenWrt 19.07 / Linux 4.19)"]
        subgraph NAT_PRE["nat PREROUTING -> XRAY"]
            XRAY_BYPASS["RETURN: 192.168.70.1:443,\nRFC1918/özel CIDR, mark 0xff"]
            XRAY_REDIR["REDIRECT --to-ports 12345"]
        end

        subgraph MANGLE_PRE["mangle PREROUTING -i br0 -> UDPTUN"]
            UDP_BYPASS["RETURN: mark 5, mark 0xff,\nRFC1918/özel CIDR"]
            UDP_MARK["MARK --set-mark 100 (0x64)"]
        end

        subgraph ROUTER_LOCAL["Router OUTPUT (dnsmasq, ntp, panel)"]
            NAT_OUT["nat OUTPUT -> XRAYDNS\nTCP/UDP :53 -> DNAT 1.1.1.1:53\n(mark 5/0xff & özel CIDR hariç)"]
            MANGLE_OUT["mangle OUTPUT -> XRAYOUT\nMARK 100\n(mark 5/0xff, özel CIDR, PROXYIP hariç)"]
        end

        PBR["Policy Routing\nip rule fwmark 100 -> table 100\ndefault dev tun0"]
        TUN["tun0 (10.0.0.1, MTU 1500)\nhev-socks5-tunnel (so_mark=5)"]
        XRAY_SOCKS["Xray SOCKS5 :1080 (UDP)"]
        XRAY_DOKO["Xray dokodemo-door :12345 (TCP)"]
        XRAY_CORE["Xray-core v26.11.9\nRouting: ads/trackers -> block\nprivate -> direct\nproxy -> VLESS/WS/TLS"]
        TTL["mangle POSTROUTING -o ccmni1\nTTL --ttl-set N / HL --hl-set N"]
    end

    WAN["WAN (ccmni1 / 5G SA)\n-> Uzak Proxy Sunucusu (:443)"]

    TCP_IN --> XRAY_BYPASS
    TCP_IN --> XRAY_REDIR --> XRAY_DOKO --> XRAY_CORE

    UDP_IN --> UDP_BYPASS
    UDP_IN --> UDP_MARK --> PBR

    ROUTER_LOCAL --> NAT_OUT --> MANGLE_OUT --> PBR
    PBR --> TUN --> XRAY_SOCKS --> XRAY_CORE

    XRAY_CORE --> TTL --> WAN
```

### Döngü Koruması (Loop Prevention)
- **Proxy Sunucusu IP Sabitlemesi:** `internal/xray/hosts.go`, `/data/xray/config.json` içindeki `outbounds` düğümünden aktif sunucu host adını okur (`""` ve `"__SERVER_ADDRESS__"` yoksayılır). `XRAYOUT` ve `XRAYDNS` kuralları henüz eklenmeden önce DNS çözümlemesi yapılır; sonuç `/etc/hosts` dosyasına `<ip> <host>` olarak yazılır ve `/tmp/xray_out_ip` dosyasına kaydedilir.
- **İşaret (Mark) İstisnaları:** `hev-socks5-tunnel` soketlerine `mark: 5` (`tun_config.yml`), Xray çıkış paketlerine `mark 0xff` istisnası uygulanır. `XRAYOUT` ayrıca çözümlenen `PROXYIP` hedefine `RETURN` kuralı ekler.
- **tun0 Başarısızlık Koruması (Fail-Open):** `tun0` 10 sn içinde ayağa kalkmazsa `XRAYOUT` ve `XRAYDNS` zincirleri derhal temizlenir; aksi halde router'ın kendi DNS ve HTTP/NTP trafiği kara deliğe düşer.

---

## 5. Eşzamanlılık, Kilitleme ve Donanım Güvenliği

ZLT X28 (MT6890 / 4×Cortex-A55 / 512 MB RAM + zram) sınırlı bellek ve hassas modem/radyo daemon'una sahip gömülü bir cihazdır. Mimari şu güvenlik katmanlarını zorunlu kılar:

| Mekanizma | Uygulama Yeri | Koruduğu Risk |
|---|---|---|
| **Xray Başlatma Kilidi** | `internal/xray/manager.go` (`sync.Mutex` + `/tmp/xray_start.lock/pid`) | Watchdog, boot autostart ve eşzamanlı panel `start`/`restart` tıklamalarının aynı anda iki `xray.bin` veya çakışan `iptables` akışı üretmesini engeller. Eski betiklerle çapraz uyumluluk için dizin+PID kilit dosyasını da yönetir. |
| **20 sn Radyo Soğuma Kilidi** | `internal/modem/cooldown.go` (`sync.Mutex` + `/tmp/band_cgi.last` uptime değeri) | ZLT stok `/tzwww/cgi-bin/http.cgi` ardışık radyo/dialer sıfırlamalarında `SIGABRT` vererek modem çipinde assert ve tam sistem reboot'una yol açar. Radyoyu sıfırlayan 8 işlem (`set_lte`, `set_nr`, `set_mode`, `reset`, `register`, `lock_cell`, `unlock_cell`, `auto_op`) arasında kesin en az 20 saniye zorunlu kılar. |
| **xtables Kilit Bekleme** | `internal/firewall/iptables.go` (`-w 5`) | Watchdog, OpenWrt firewall reload ve kullanıcı API çağrılarının eşzamanlı `iptables`/`ip6tables` çağrılarında `Another app is currently holding the xtables lock` hatasıyla kural düşürmesini önler. |
| **Atomik Dosya Yazımı** | `internal/config/store.go` (`AtomicFileWrite`) | `config.json`, `profiles.json`, `index.html`, `ttl_value` yazılırken ani elektrik kesintisi veya eşzamanlı okuma durumunda yarım/bozuk dosya oluşmasını önler (aynı dizinde geçici dosya → `fsync` → `chmod` → `os.Rename`). |
| **Enjeksiyon Koruması** | `internal/modem/atcmd.go`, `internal/geo/deleter.go`, `internal/diag/tcpping.go` | `atcmd` parametrelerinde (`mcc_mnc`, `pci`, `earfcn`) katı sayısal whitelist; `delgeo`/`updgeo` için yalnızca `geoip` / `geosite` whitelist; `tcpping` için host/port doğrulama uygulanır. |
| **Go Bellek ve FD Bütçesi** | `internal/config/runtime.go`, `internal/platform/process.go` | `x28panel` yalnızca ortam değişkeni set edilmemişse `GOGC=25` ve `GOMEMLIMIT=24MiB` uygular (eski `main.go`'nun `run.sh` env değerlerini ezme hatası giderilmiştir). `xray.bin` doğrudan `RLIMIT_NOFILE=32768`, `GOGC=25`, `GOMEMLIMIT=72MiB` ile başlatılır. |
| **THP `madvise`** | `internal/platform/sysfs.go` (`SetTHPMadvise`) | Her Xray başlatmasında `/sys/kernel/mm/transparent_hugepage/enabled` değerini `madvise` yaparak Go heap'inin gereksiz RSS şişmesini önler. |
| **Non-Blocking HTTP Start/Restart** | `internal/xray/manager.go` (`StartAsync`) | HTTP isteğini 20+ sn bloklamaz; başlatmayı arka plan goroutine'inde tetikler, en fazla 3 sn boyunca `xray.bin` ayağa kalkmasını bekleyip `Xray baslatildi` / `Xray baslatiliyor...` yanıtı döner. |

---

## 6. Arka Plan Gözcü (Daemon Supervisor) ve Acil Yedek Modeli

### 6.1 Dahili Go Supervisor (`internal/daemon`)

`x28panel` varsayılan `serve` modunda (ve `-no-daemon` bayrağı verilmediği sürece) HTTP sunucusuyla birlikte üç bağımsız arka plan goroutine'ini `Supervisor` altında çalıştırır. Her işçi `context.Context` iptaline duyarlıdır ve panic durumunda diğer işçileri ve HTTP sunucusunu düşürmeden kurtarılır.

```text
x28panel (PID N)
├── HTTP Server (:5000, :2017)      -> ReadHeaderTimeout=10s, IdleTimeout=60s, PanicRecovery
└── Daemon Supervisor
    ├── 1. boot_autostart (tek seferlik)
    │      • Uptime < 25 sn ise kalan süreyi bekler
    │      • /data/xray/autostart varsa (ve xray çalışmıyor & /tmp/xray_stopped yoksa) Xray'i başlatır
    │      • /data/xray/autostart yoksa /tmp/xray_stopped oluşturur (Xray/TUN açılmaz)
    ├── 2. watchdog (10 sn periyot, uptime >= 35 sn sonrası)
    │      • Başlatma kilidi aktifse 3 sn bekleyip atlar
    │      • /tmp/xray_stopped varsa XRAYOUT ve XRAYDNS kurallarını temiz tutar
    │      • Xray ölmüşse StartSync ile yeniden başlatır (/tmp/watchdog.log'a yazar)
    │      • /data/xray/ttl_value varsa TTL/HL kurallarının varlığını doğrular (EnsureTTL)
    │      • /data/xray/tproxy_off yoksa ve Xray çalışıyorsa nat PREROUTING -j XRAY kuralını korur
    │      • tun0 açıksa XRAYOUT & XRAYDNS kurallarını korur; tun0 yoksa ikisini de kaldırır
    └── 3. ram_cleaner (60 sn periyot)
           • Başlangıçta kullanılmayan çekirdek modüllerini (btmtk_uart, bluetooth, gps_drv) boşaltır
           • 6 log dosyasını 200 KB (204800 B) üstünde son 100 KB (102400 B) kalacak şekilde kırpar
           • Yalnızca MemAvailable < 64 MB (65536 KB) ise sync + /proc/sys/vm/drop_caches=1 çalıştırır
```

### 6.2 Dış Gözcü ve `mini_httpd` Acil Yedek Mekanizması (`run.sh`)

Modem açılışında `/etc/init.d/boot` (eklenen `boot.hook` bloğu) artık yalnızca ince bir POSIX kabuk gözcüsü olan `/data/x28panel/run.sh &` sürecini başlatır. Eski yapıdaki ayrı `autostart_xray.sh`, `watchdog.sh` ve `ram_clean.sh` kabuk süreçlerine gerek kalmamıştır.

`run.sh` güvenlik ağı şu şekilde çalışır:
1. `/tmp/x28panel.run.pid` üzerinden tekil çalışma (singleton) sağlar ve `SIGHUP` sinyalini yoksayar.
2. Port `:5000` ve `:2017` üzerindeki olası eski `mini_httpd` süreçlerini temizler, `ulimit -n 4096` ve `GOGC=25 GOMEMLIMIT=24MiB` ayarlayarak `/data/x28panel/x28panel -addr :5000,:2017 -d /data/www` komutunu başlatır.
3. `x28panel` 60 saniyeden kısa sürede çıkarsa `fails` sayacını 1 artırır; 60 saniyeden uzun çalışmışsa `fails=0` olarak sıfırlar.
4. `fails >= 5` olduğunda (örneğin bozuk binary güncellemesi veya beklenmeyen çökme döngüsü) otomatik olarak acil yedek moda geçer ve `mini_httpd -p 5000 -d /data/www -c "**.cgi" -u root -D` başlatır. `install.sh` tarafından `/data/www/` içine kopyalanan `deploy/fallback/*.cgi` kabuk betikleri bu modda panelin erişilebilir kalmasını garanti eder.
