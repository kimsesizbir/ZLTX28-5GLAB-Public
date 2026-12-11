# Bağımlılık Politikası ve Envanteri

Bu repo **sıfır dış bağımlılık** ilkesiyle çalışır: Go modülü yalnızca stdlib
kullanır, web arayüzü npm/bundler olmadan gömülür, modem tarafında ihtiyaç
duyulan binary/veri dosyaları sürüm + MD5 ile sabitlenerek repoda taşınır.
Runtime'da "latest" indirme yapılmaz (bkz. aşağıdaki bilinçli farklar).

## Go bağımlılıkları

| Bağımlılık | Sürüm | Not |
|---|---|---|
| Dış Go modülü | **yok** | `go.mod` yalnızca `go 1.24` bildirir; `go.sum` gerekmez, `vendor/` yok |
| Go toolchain | `go 1.24+` (geliştirme: `1.27.x`) | `scripts/build.ps1` GoPortable'ı da bulur; CI `1.24` ile derler |

Linux'a özgü syscall gereksinimleri (fwmark `SO_MARK`, `RLIMIT_NOFILE`)
stdlib `syscall` paketiyle karşılanır (`internal/diag/tcpping_linux.go`).

## Web arayüzü bağımlılıkları

| Bağımlılık | Durum |
|---|---|
| npm paketleri / bundler | **yok** — `web/` altındaki 19 dosya kaynak hâliyle `//go:embed` edilir, ön-sıkıştırılmış gzip ile servis edilir |

## Modem tarafı sistem bağımlılıkları (OpenWrt stok)

`iptables`/`ip6tables`, `ip`, BusyBox araçları (`sh`, `wget`, `md5sum`, ...),
`mini_httpd` (acil yedek), telnetd. Bunlar firmware ile gelir, repoda taşınmaz.

## Repoda taşınan üçüncü parti binary/veri bağımlılıkları (`third_party/`)

| Dosya | Kaynak (sabitlenmiş sürüm) | Boyut (B) | MD5 |
|---|---|---|---|
| `xray.bin` | XTLS Xray-core **v26.11.9**, `Xray-linux-arm64-v8a.zip` içindeki `xray` | 32964732 | `9563da4f627e2a569601b3ff21646d5b` |
| `hev-socks5-tunnel` | heiher hev-socks5-tunnel **2.14.4**, `hev-socks5-tunnel-linux-arm64` | 395344 | `d2173a73862860a9ade032806a411ebe` |
| `geoip.dat` | Loyalsoldier v2ray-rules-dat **202611112204**, `geoip.dat` | 16475153 | `c00bf33827b975b3bc3752c7e2466985` |
| `geosite.dat` | Loyalsoldier v2ray-rules-dat **202611072203**, `geosite.dat` (geoip'ten bağımsız sabitlenir) | 11432220 | `d3369d1a2403a1b119ab0f474ae4e7ed` |
| `deploy/bin/x28panel` | Bu repo (`./cmd/x28panel`, linux/arm64) | bkz. `MANIFEST.md` | bkz. `MANIFEST.md` |

Doğrulama / yeniden çekme:

```powershell
.\scripts\fetch-deps.ps1            # indir + MD5 kontrol (kurmaz)
.\scripts\fetch-deps.ps1 -Install   # MD5 tutanları third_party/ altına kur
md5sum third_party/* deploy/bin/x28panel
```

MD5 uyumsuzluğu, bilinçli bir bağımlılık güncellemesidir: önce
`scripts/fetch-deps.ps1` sabitlerini ve bu tabloyu + `MANIFEST.md`'yi
yenileyin, sonra cihazda doğrulayın (bkz. `docs/RUNBOOK.md`).

## Lisans sunucusu (runtime bağımlılığı, online zorunlu)

| Bileşen | Adres | Not |
|---|---|---|
| Lisans API | `https://license.ddgn.shop` (`POST /activate`, `POST /refresh`) | Cloudflare (Pages + D1 + KV), Ed25519 imzalı `ffd1.<payload>.<sig>` token |
| Doğrulama | Her açılışta + saatlik refresh | Sunucuya ulaşılamasa veya `ok:true` gelmese panel lisans modunda kalır; Xray/API/supervisor çalışmaz |
| Token doğrulama | Gömülü Ed25519 public key ring (`internal/license`) | Sahte sunucu/MITM `ok:true` dönse bile imzası tutmayan token kabul edilmez; `-ldflags -X ...LicensePublicKeys` ile key rotasyonu |

Bu, ürünün tek runtime dış bağımlılığıdır ve tasarım gereği **offline çalışmaya izin verilmez**.

## Bilinçli farklar (FF.DEV x28-xray-manager ile karşılaştırma)

- **"Latest" yerine pinned:** FF.DEV paneli, Xray ve geo verilerini çalışma
  anında release "latest"ten çeker; biz sürüm+MD5 sabiti kullanırız —
  kurulum tekrarlanabilir ve çevrimdışı yapılabilir.
- **Tek Go bağımlılığı yok:** FF.DEV'in `golang.org/x/sys` bağımlılığına karşılık
  bizdeki syscall işleri stdlib ile çözülür.
- **npm yok:** React/Vite zinciri yerine gömülü, build adımı olmayan `web/`.
- Panel kimlik doğrulama deseninde (ayrı `internal/auth`, `/data/xray/auth.json`
  0600, Basic Auth) FF.DEV ile aynı yaklaşımı izleriz.
