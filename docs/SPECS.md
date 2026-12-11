# Teknik Şartname (SPECS) — ZLTX28-5GLAB-v2

Bu belge `x28panel` HTTP API sözleşmesini, `x28panel` ve `x28serve` CLI alt komutlarını, dosya sistemi / durum dosyası sözleşmesini ve performans/bellek bütçelerini tanımlar.

---

## 1. HTTP API Şartnamesi

Sunucu varsayılan olarak `:5000` ve `:2017` portlarını dinler. Tüm API uç noktaları (`/stats.cgi`, `/info.cgi`, `/ttl.cgi`, `/band.cgi`, `/cmd.cgi`) aşağıdaki ortak yanıt başlıklarını döndürür:

- `Access-Control-Allow-Origin: *`
- `Cache-Control: no-cache`
- `Content-Type: application/json; charset=utf-8` (`/cmd.cgi?a=read_log` için `text/plain; charset=utf-8`)

---

### 1.1 `GET /stats.cgi`

Sistem metriklerini ve hücresel modem sinyal telemetrisini döndürür. CPU yüzdesi ve `ccmni1` anlık indirme/yükleme hızı önceki çağrı ile aradaki farktan (delta) hesaplanır; ilk çağrıda `0` döner (`dt > 100 ms` şartı aranır).

**Parametreler:** Yok (arayüz önbellek kırmak için `_=<ts>` gönderebilir, yoksayılır).

**Yanıt Alanları (33 alan):**

| Alan | Tip | Birim / Format | Açıklama |
|---|---|---|---|
| `temp` | `int64` | °C | `/sys/class/thermal/thermal_zone0/temp / 1000` |
| `mem_total` | `int64` | MiB | `MemTotal / 1024` |
| `mem_used` | `int64` | MiB | `(MemTotal - MemFree - Buffers - Cached) / 1024` (BusyBox `free` ile birebir) |
| `uptime` | `int64` | saniye | `/proc/uptime` tam sayı kısmı |
| `cpu_pct` | `int64` | `0..100` | `/proc/stat` ilk 5 alan deltasından hesaplanan CPU kullanımı |
| `dl_bps` | `int64` | bayt/sn | `ccmni1` `rx_bytes` deltası |
| `ul_bps` | `int64` | bayt/sn | `ccmni1` `tx_bytes` deltası |
| `operator` | `string` | metin | `28601`→`Turkcell`, `28602`→`Vodafone TR`, `28603`→`TurkTelekom`, diğer→PLMN veya `"-"` |
| `net_type` | `string` | metin | `devinfo[network_type_str]`, yoksa `"-"` |
| `rsrp` | `number` | dBm | `RSRP_5G` yoksa `RSRP`, varsayılan `-999` |
| `sinr` | `number` | dB | `SINR_5G` yoksa `SINR`, varsayılan `0` |
| `rsrq` | `number` | dB | `RSRQ_5G` yoksa `RSRQ`, varsayılan `-999` |
| `plmn` | `string` | 5 hane | `PLMN` (boş/`?` ise `NCGI[:5]`) |
| `mcc` | `string` | 3 hane | `plmn[:3]`, yoksa `"?"` |
| `mnc` | `string` | 2 hane | `plmn[3:5]`, yoksa `"?"` |
| `band_4g` | `string` | metin | `CURRENTBAND` (örn. `"3+7"`) |
| `band_5g` | `string` | metin | `CURRENTBAND_5G` (örn. `"78"`) |
| `bw5` | `string` | metin | `bandwidth_5G` (örn. `"100"`) |
| `bw4` | `string` | metin | `bandwidth` |
| `bw5_total` | `number` | MHz | `bw5` içindeki `+` ayrılmış değerlerin toplamı |
| `nr_ca` | `int` | adet | `band_5g` içindeki `+` ile ayrılmış taşıyıcı sayısı |
| `lte_ca` | `int` | adet | `band_4g` içindeki `+` ile ayrılmış taşıyıcı sayısı |
| `nr_rank` | `number` | tam sayı | `nr_rank`, varsayılan `0` |
| `lte_rank` | `number` | tam sayı | `lte_rank`, varsayılan `0` |
| `pci5` | `string` | metin | `PCI_5G` |
| `pci4` | `string` | metin | `PCI` |
| `module` | `string` | metin | `module_type` |
| `dl_mcs` | `string` | metin | `DL_MCS_5G` yoksa `DL_MCS` |
| `ul_mcs` | `string` | metin | `UL_MCS_5G` yoksa `UL_MCS` |
| `day_dl_mb` | `number` | MB | `download_flow` (açılıştan beri), varsayılan `0` |
| `day_ul_mb` | `number` | MB | `upload_flow` (açılıştan beri), varsayılan `0` |
| `mon_dl_mb` | `number` | MB | `mon_download_flow`, varsayılan `0` |
| `mon_ul_mb` | `number` | MB | `mon_only_upload_flow`, varsayılan `0` |

---

### 1.2 `GET /info.cgi`

"Modem Hakkında" (`⋮`) sekmesi için donanım, bellek, disk, arayüz ve süreç sağlık özetini döndürür. `xray_ver` başlangıçta/ilk çağrıda önbelleğe alınarak her istekte `xray.bin version` çatallanması önlenir.

**Parametreler:** Yok (`t=<ts>` yoksayılır).

**Yanıt Alanları (23 alan):**

| Alan | Tip | Örnek | Açıklama |
|---|---|---|---|
| `device` | `string` | `"ZLT X28 5G"` | Sabit cihaz adı |
| `kernel` | `string` | `"4.19.205"` | Çekirdek sürümü (`uname -r`) |
| `arch` | `string` | `"aarch64"` | Mimari (`uname -m`) |
| `uptime` | `string` | `"1g 4s 12dk"` | Gün > 0: `Xg Ys Zdk`; Saat > 0: `Ys Zdk`; aksi: `Zdk` |
| `temp` | `int64` | `48` | CPU sıcaklığı (°C) |
| `load` | `string` | `"0.42 0.38 0.31"` | `/proc/loadavg` ilk 3 sütun |
| `mem_total` | `int64` | `502` | Toplam RAM (MiB) |
| `mem_used` | `int64` | `274` | Kullanılan RAM (MiB, `Total - Free - Buffers - Cached`) |
| `mem_avail` | `int64` | `228` | `MemAvailable` (MiB) |
| `swap_used` | `int64` | `12` | `(SwapTotal - SwapFree) / 1024` (MiB) |
| `swap_total` | `int64` | `256` | `SwapTotal / 1024` (MiB) |
| `disk_data` | `string` | `"59.2M / 287.0M (21%)"` | `/data` disk kullanımı |
| `disk_tmp` | `string` | `"1.4M / 251.0M (1%)"` | `/tmp` tmpfs kullanımı |
| `lan_ip` | `string` | `"192.168.70.1/24"` | `br0` IPv4 CIDR, yoksa `"-"` |
| `wan_ip` | `string` | `"100.x.x.x/32"` | `ccmni1` IPv4 CIDR, yoksa `"-"` |
| `tun` | `string` | `"Aktif"` / `"Kapali"` | `tun0` arayüzünün varlık durumu |
| `xray_ver` | `string` | `"26.11.9"` | `xray.bin version` ilk satır 2. alan (önbellekli), yoksa `"-"` |
| `xray_pid` | `string` | `"1842"` / `"-"` | Çalışan `xray.bin` PID'i |
| `xray_rss` | `number` | `38.4` | `xray.bin` `VmRSS` (MiB, 1 ondalık) |
| `xray_fds` | `int` | `46` | `/proc/<pid>/fd` açık dosya tanımlayıcı sayısı |
| `xray_fd_limit` | `int64` | `32768` | `/proc/<pid>/limits` soft open files limiti |
| `panel_rss` | `number` | `11.2` | `x28panel` `VmRSS` (MiB, 1 ondalık) |
| `autostart` | `bool` | `true` | `/data/xray/autostart` dosyasının varlığı |

---

### 1.3 `GET /ttl.cgi`

WAN (`ccmni1`) çıkışında `mangle POSTROUTING` IPv4 TTL ve IPv6 Hop Limit (HL) değerini yönetir.

| `a` | Ek Parametre | Başarılı Yanıt | Hata Yanıtı | Yan Etki |
|---|---|---|---|---|
| `set` | `v=<1..255>` | `{"ok":true,"ttl":65,"active":true}` | `{"ok":false,"msg":"Gecersiz TTL: 1-255"}` | Eski TTL/HL kurallarını temizler, yeni IPv4+IPv6 kurallarını ekler, `/data/xray/ttl_value` dosyasına atomik yazar |
| `off` | — | `{"ok":true,"active":false}` | — | `/data/xray/ttl_value` dosyasını siler ve tüm TTL/HL kurallarını kaldırır |
| `status` | — | Aktif: `{"ok":true,"active":true,"ttl":"65"}`<br>Pasif: `{"ok":true,"active":false,"ttl":"off"}` | — | Sadece okur |
| *(diğer)* | — | — | `{"ok":false,"msg":"Bilinmeyen komut"}` | Yok |

---

### 1.4 `GET /band.cgi`

ZLT X28 modem radyo kontrolü (`/tzwww/cgi-bin/http.cgi` + `atcmd`).

> **Donanım Koruması (20 sn Soğuma):** `set_lte`, `set_nr`, `set_mode`, `reset`, `register`, `lock_cell`, `unlock_cell` ve `auto_op` işlemleri arasında en az 20 saniye bulunmalıdır. Süre dolmadan gelen istekler modeme ulaşmadan reddedilir:
> `{"ok":false,"msg":"Modem yeniden baglaniyor, <K> sn sonra tekrar deneyin"}`

| `a` | Parametreler | Soğuma | Başarılı Yanıt | Hata Yanıtı / Yan Etki |
|---|---|---|---|---|
| `status` | — | Hayır | `{"ok":true,"net_type":"5G SA","act_band":"B3","nr_band":"n78","lte_pci":"123","net_sel":"auto_select"}` | `devinfo` + ZLT `cmd 256 GET` (`1C/F/1F`→`auto_select`, `4/20/40`→`LTE_ONLY`, `C/E`→`WL_AND_NSA`, `10/1E`→`NR5G_SA_ONLY`, `2/3`→`GW_ONLY`) |
| `set_lte` | `bands=1,3,7,20` | Evet | `{"ok":true,"msg":"LTE bantlar kilitledi: 1,3,7,20"}` | Boşsa `"Band listesi bos"`. Mevcut 5G kilidini korur (`cmd 161 GET+POST`), `big.Int` bitmask uygular (`bit N-1 = band N`). |
| `set_nr` | `bands=78` `type=SA\|NSA` | Evet | `{"ok":true,"msg":"5G SA bantlar kilitledi: 78"}` | Boşsa `"Band listesi bos"`. `type` boşsa `"NR"`. `math/big` sayesinde n78 (`2^77`) kesin hesaplanır. |
| `reset` | — | Evet | `{"ok":true,"msg":"Tum bant kilitleri kaldirildi"}` | `cmd 161 GET` ile `all_band_4g`/`all_band_5g` okur, `band4gRadio=0`, `band5gRadio=0` ile tüm kilitleri açar. |
| `set_mode` | `mode=<auto_select\|GW_ONLY\|LTE_ONLY\|WL_AND_NSA\|NR5G_SA_ONLY>` | Evet | `auto_select`: `{"ok":true,"msg":"Ag modu otomatik, tum bantlar acik"}`<br>Diğer: `{"ok":true,"msg":"Ag modu ayarlandi: <mode>"}` | `cmd 256 POST` (`auto_select=1C`, `GW_ONLY=2`, `LTE_ONLY=4`, `WL_AND_NSA=C`, `NR5G_SA_ONLY=10`). `1C` modunda ayrıca tüm LTE/5G bant kilitlerini kaldırır. |
| `scan` | — | Hayır | `{"ok":true,"networks":[{"name":"...","mcc_mnc":"28603","rat":"..."}]}` | ZLT `cmd 116 POST` ile `plmn_list` dizisini düzgün JSON olarak döndürür; başarısızsa `AT+COPS=?` fallback ile `{"ok":false,"msg":"Tarama tamamlanamadi","raw":"..."}`. |
| `register` | `mcc_mnc=28603` (`rat` opsiyonel) | Evet | `{"ok":true,"msg":"Ag secildi: 28603"}` | Boş/geçersizse `"MCC/MNC gerekli"`. Sadece rakam kabul eder (`AT+COPS=1,2,"<mcc_mnc>"`). |
| `auto_op` | — | Evet | `{"ok":true,"msg":"Sebeke secimi otomatik"}` | `AT+COPS=0` çalıştırır (ağ modu ve bant kilitlerine dokunmaz). |
| `lock_cell` | `pci=<int>` `earfcn=<int>` | Evet | `{"ok":true,"msg":"Hucre kilitledi: PCI=<p> EARFCN=<e>"}` | `AT+QNWLOCK="common/4g",2,<earfcn>,<pci>`. Desteklenmiyorsa `{"ok":false,"msg":"Hucre kilidi desteklenmiyor"}`. |
| `unlock_cell` | — | Evet | `{"ok":true,"msg":"Hucre kilidi kaldirildi"}` | `AT+QNWLOCK="common/4g",0` (destek/kilit yoksa `"Hucre kilidi kaldirildi (veya yoktu)"`). |
| *(diğer)* | — | Hayır | — | `{"ok":false,"msg":"Bilinmeyen action: <a>"}` |

---

### 1.5 `/cmd.cgi` (22 Komut)

`a` sorgu parametresine göre 5 odaklanmış handler'a dağıtılır.

#### A. Servis ve Ağ Yönetimi (`cmd_service.go`)

| `a` | Metod | Başarılı Yanıt | Hata / Alternatif Yanıt | Yan Etki |
|---|---|---|---|---|
| `start` | `GET` | `{"ok":true,"msg":"Xray baslatildi"}` | `{"ok":true,"msg":"Xray baslatiliyor..."}` | `/tmp/xray_stopped` siler; çalışmıyorsa arka planda `StartSync` başlatır ve en fazla 3 sn bekler. |
| `stop` | `GET` | `{"ok":true,"msg":"Xray durduruldu"}` | — | `/tmp/xray_stopped` oluşturur, tüm XRAY/UDPTUN/XRAYOUT/XRAYDNS kurallarını temizler, `xray.bin` + `hev-socks5-tunnel` durdurur, `tun0` siler. |
| `restart` | `GET` | `{"ok":true,"msg":"Xray yeniden baslatildi"}` | `{"ok":true,"msg":"Xray baslatiliyor..."}` | `/tmp/xray_stopped` siler; kilit yoksa kuralları ve süreçleri temizleyip arka planda başlatır (3 sn bekleme). |
| `status` | `GET` | `{"ok":true,"xray":true,"tun":true,"tproxy":true,"autostart":true}` | — | Süreç (`xray.bin`, `hev-socks5-tunnel` + `tun0`), `nat PREROUTING -j XRAY` ve `/data/xray/autostart` durumunu döndürür. |
| `tun_start` | `GET` | `{"ok":true,"msg":"TUN acildi (tun0)"}` | `{"ok":false,"msg":"TUN baslamiyor"}` | Eski TUN sürecini ve `tun0`'ı temizler, `hev-socks5-tunnel` başlatır, `tun0 up` + `table 100` rotasını geri ekler. |
| `tun_stop` | `GET` | `{"ok":true,"msg":"TUN kapatildi"}` | — | `hev-socks5-tunnel` durdurur ve `tun0` arayüzünü siler. |
| `tproxy_on` | `GET` | `{"ok":true,"msg":"TProxy aktif"}` | `{"ok":false,"msg":"TProxy eklenemedi"}` | `/data/xray/tproxy_off` siler, `nat PREROUTING 1 -j XRAY` kuralını ekler. |
| `tproxy_off` | `GET` | `{"ok":true,"msg":"TProxy devre disi"}` | — | `nat PREROUTING -j XRAY` kuralını kaldırır ve `/data/xray/tproxy_off` oluşturur (watchdog geri eklemez). |
| `autostart_on` | `GET` | `{"ok":true,"msg":"Oto baslat acildi"}` | — | `/data/xray/autostart` dosyasını oluşturur. |
| `autostart_off` | `GET` | `{"ok":true,"msg":"Oto baslat kapatildi"}` | — | `/data/xray/autostart` dosyasını siler. |

#### B. Konfigürasyon ve Panel Yazma (`cmd_config.go`)

| `a` | Metod | Gövde (Body) | Başarılı Yanıt | Yan Etki |
|---|---|---|---|---|
| `save_profiles` | `POST` | JSON profil dizisi | `{"ok":true,"msg":"Profiller kaydedildi"}` | `/data/www/profiles.json` dosyasına atomik yazar. |
| `save_config` | `POST` | Geçerli Xray JSON | `{"ok":true,"msg":"Config kaydedildi"}` | JSON doğrular; `/data/xray/config.json` ve `/data/www/config.json` dosyalarına atomik yazar. Geçersiz JSON'da `{"ok":false,"msg":...}` döner. |
| `save_html` | `POST` | HTML metni | `{"ok":true,"msg":"Panel guncellendi"}` | Mevcut `/data/www/index.html` dosyasını `/data/www/index.html.bak` olarak yedekler ve yeni içeriği atomik yazar. |

#### C. Log Yönetimi (`cmd_logs.go`)

| `a` | Metod | Content-Type | Yanıt | Açıklama |
|---|---|---|---|---|
| `read_log` | `GET` | `text/plain; charset=utf-8` | Ham metin (son 150 satır) | Aktif `config.json` `log.error` (varsayılan `/tmp/xray-error.log`, yedek `/data/xray/logs/error.log`) son 150 satırı. |
| `getlog` | `GET` | `application/json; charset=utf-8` | `{"ok":true,"log":"satir1\nsatir2\n"}` | Aktif Xray hata günlüğü son 120 satırı (kontrol karakterleri ve JSON kaçışları güvenli). |
| `clearlog` | `GET` | `application/json; charset=utf-8` | `{"ok":true,"msg":"temizlendi"}` | Aktif `log.error`, `/tmp/xray-error.log`, `/data/xray/logs/error.log` ve `/tmp/xray.log` dosyalarını sıfırlar. |

#### D. Geo Veritabanı Yönetimi (`cmd_geo.go`)

| `a` | Metod | Parametreler | Başarılı Yanıt | Hata Yanıtı / Yan Etki |
|---|---|---|---|---|
| `geoinfo` | `GET` | — | `{"ok":true,"geoip":{"exists":true,"size":16475153,"date":"2026-11-08"},"geosite":{"exists":true,"size":11432220,"date":"2026-11-08"}}` | `/data/xray/bin/{geoip,geosite}.dat` boyut ve tarih (`YYYY-MM-DD`). |
| `updgeo` | `GET` | `type=geoip\|geosite` (varsayılan `geoip`) | `{"ok":true,"msg":"geoip.dat guncellendi (15.7 MB)"}` | `Loyalsoldier/v2ray-rules-dat` son sürümden indirir (`.tmp` → boş değil kontrolü → atomik rename). OpenWrt CA eksikliğini otomatik TLS fallback ile aşar. Hata: `"Bilinmeyen geo tipi"` veya `"Indirme basarisiz"`. |
| `delgeo` | `GET` | `type=geoip\|geosite` | `{"ok":true,"msg":"geoip.dat silindi"}` | Yalnızca whitelist (`geoip`, `geosite`). Hata: `"Tip belirtin"` veya `"<type>.dat bulunamadi"`. |

#### E. Sistem ve Tanılama (`cmd_system.go`)

| `a` | Metod | Parametreler | Başarılı Yanıt | Hata Yanıtı / Yan Etki |
|---|---|---|---|---|
| `tcpping` | `GET` | `host=<h[:p]>` (`port=<p>`, varsayılan `443`) | `{"ok":true,"ms":26}` | DNS önce çözümlenir (DNS süresi ölçüm dışı); 2 TCP dial (2 sn timeout) yapılır, en düşük >0 ms değeri döner. Hata: `{"ok":false,"ms":-1,"msg":"Host belirtin"}` veya `"Baglanamadi"`. |
| `reboot` | `GET` | — | `{"ok":true,"msg":"Modem yeniden basliyor"}` | Önce JSON yanıtını gönderir, ardından arka planda 2 sn bekleyip sistemi yeniden başlatır. |
| `time_sync` | `GET` | `ts=<unix_saniye>` | `{"ok":true,"msg":"Saat ayarlandi: YYYY-MM-DD HH:MM:SS"}` | Eksik/geçersizse `{"ok":false,"msg":"ts gerekli"}`. Sistem saatini günceller. |
| *(diğer)* | — | — | — | `{"ok":false,"msg":"Bilinmeyen komut"}` |

---

### 1.6 Statik Dosyalar, `go:embed` + Disk-Override, Gzip ve ETag (`GET /*`)

Tanımlı 5 `.cgi` yolu dışındaki tüm istekler `internal/server/handlers/static.go` tarafından aşağıdaki kurallarla sunulur (`filepath.Clean` ile path traversal ve `/embed.go` erişimi `404` ile engellenir):

- **Çalışma Zamanı JSON Verileri (`/config.json`, `/profiles.json`, `*.json`):** Bayrak ne olursa olsun **her zaman diskten** (`-d`, varsayılan `/data/www`) okunur; asla `web.FS` içinden sunulmaz. `Cache-Control: no-cache`, disk `ETag` (`size-modtime`) ve `If-None-Match` → `304 Not Modified` destekler.
- **Arayüz Varlıkları (`/`, `/index.html`, `/css/*`, `/js/*`):**
  - **Varsayılan Mod (`EmbedUI=false`):** **Önce disk (`docRoot`), yoksa gömülü `web.FS`** yedeklemesi çalışır. Böylece yerel geliştirme (`-d ./web`), `install.sh` kurulumu ve `save_html` değişiklikleri anında yansır; disk boş veya eksik olsa bile gömülü arayüz çalışmaya devam eder.
  - **Gömülü RAM Modu (`-embed-ui` / `EmbedUI=true`):** UI varlıklarını doğrudan RAM'deki `web.FS` içinden sunar (`*.json` yine diskten okunur). Canlı modemde `/data/www` dosyalarına dokunmadan yan portta (`:5050`) tahribatsız test yapmayı sağlar.
- **Sıfır-CPU Ön-Sıkıştırma & Önbellekleme:** Başlangıçta `web.FS` içindeki 18 varlık için SHA-256 `ETag` (`"<16hex>"`) ve `gzip.BestCompression` baytları bir kez hesaplanır (ARM Cortex-A55 üzerinde istek başına sıkıştırma maliyeti sıfırdır). `index.html` için `Cache-Control: no-cache`; `/css/*` ve `/js/*` için `Cache-Control: public, max-age=300` + `ETag` (`304 Not Modified`, `0 B`) uygulanır.
- **Dinamik Gzip Katmanı (`GzipMiddleware`):** İstemci `Accept-Encoding: gzip` gönderdiğinde tüm dinamik `.cgi` yanıtları ve disk dosyaları `sync.Pool` tabanlı `*gzip.Writer` ile sıkıştırılır (`Vary: Accept-Encoding`; önceden sıkıştırılmış `web.FS` yanıtlarında çift sıkıştırma yapılmaz).

---

## 2. CLI Alt Komut Şartnamesi

### 2.1 `x28panel` (`cmd/x28panel`)

Eski `run.sh` çağrısıyla (`x28panel -addr :5000,:2017 -d /data/www`) geriye dönük tam uyumludur.

| Kullanım | Açıklama |
|---|---|
| `x28panel [-addr :5000,:2017] [-d /data/www] [-no-daemon] [-embed-ui]` | Varsayılan `serve` modu: çoklu port HTTP sunucusu + arka plan `Supervisor` (`boot_autostart`, `watchdog`, `ram_cleaner`) çalıştırır. `-no-daemon` yalnızca HTTP sunucusunu ayağa kaldırır; `-embed-ui` arayüz varlıklarını disk yerine doğrudan gömülü `web.FS` üzerinden sunar (`*.json` yine diskten okunur). |
| `x28panel serve [bayraklar]` | Açık `serve` alt komutu (varsayılan mod ile aynı). |
| `x28panel xray start` | Xray + TUN + TProxy + OUTPUT + TTL yığınını senkron olarak başlatır. |
| `x28panel xray stop` | `/tmp/xray_stopped` oluşturur, kuralları ve Xray/TUN süreçlerini temizler. |
| `x28panel xray restart` | Yığını temizleyip yeniden başlatır. |
| `x28panel xray status` | `xray`, `tun`, `tproxy`, `autostart` durumunu JSON olarak basar. |
| `x28panel ttl set <1..255>` | WAN (`ccmni1`) TTL/HL değerini uygular ve `/data/xray/ttl_value` dosyasına kaydeder. |
| `x28panel ttl off` | TTL/HL kurallarını ve kayıt dosyasını temizler. |
| `x28panel ttl status` | Mevcut TTL durumunu JSON olarak basar. |
| `x28panel ttl ensure` | `/data/xray/ttl_value` varsa kuralların mevcut olduğunu doğrular (eski `ttl.sh` eşdeğeri). |
| `x28panel info` | `/info.cgi` ile aynı JSON sistem özetini stdout'a yazar. |
| `x28panel version` | Derleme sürüm/commit bilgisini stdout'a yazar. |

### 2.2 `x28serve` (`cmd/x28serve`)

PC'den LAN üzerinden modeme (`wget`) dosya aktarmak için kullanılan hafif HTTP dosya sunucusudur (`araclar/serve/main.go` yerine geçer).

| Kullanım | Varsayılan | Açıklama |
|---|---|---|
| `x28serve <klasor> [bind]` | `bind = 0.0.0.0:8099` | Belirtilen klasörü HTTP üzerinden sunar, her isteği (`METHOD PATH from RemoteAddr`) loglar ve `SIGINT`/`SIGTERM` ile zarif şekilde kapanır. |

---

## 3. Dosya Sistemi ve Durum Dosyası Sözleşmesi

### Kalıcı Alan (`/data` — `ubi1_2`, 287 MB NAND)

| Yol | Sahip / Amaç |
|---|---|
| `/data/x28panel/x28panel` | Derlenmiş statik Go binary (`linux/arm64`) |
| `/data/x28panel/run.sh` | Dış gözcü ve `mini_httpd` yedek betiği |
| `/data/www/index.html`, `css/*.css`, `js/*.js` | Modüler web arayüzü (18 statik dosya; `index.html.bak` önceki yedek) |
| `/data/www/config.json` | Arayüzün okuduğu Xray konfigürasyon kopyası |
| `/data/www/profiles.json` | Kayıtlı proxy profilleri dizisi |
| `/data/www/*.cgi`, `/data/www/getsig.sh` | Yalnızca `mini_httpd` acil yedek modunda kullanılan kabuk betikleri |
| `/data/xray/config.json` | Xray-core'un okuduğu aktif konfigürasyon (gizli sunucu/UUID içerir) |
| `/data/xray/tun_config.yml` | `hev-socks5-tunnel` yapılandırması (`tun0`, `10.0.0.1`, `socks5 127.0.0.1:1080`, `mark: 5`) |
| `/data/xray/bin/xray.bin` | Xray-core v26.11.9 binary |
| `/data/xray/bin/xray` | CLI uyumluluk sarmalayıcısı (`ulimit -n 32768`, `GOGC=25`, `GOMEMLIMIT=72MiB`) |
| `/data/xray/bin/hev-socks5-tunnel` | UDP TUN tünel binary'si |
| `/data/xray/bin/geoip.dat`, `geosite.dat` | Yönlendirme / reklam engelleme kural veritabanları (AdBlock kapalıyken satır içi özel CIDR/domain sayesinde yüklenmez) |
| `/data/xray/logs/error.log` | Eski Xray hata günlüğü yolu (geriye dönük kırpma/okuma için desteklenir; yeni varsayılan `/tmp/xray-error.log`) |
| `/data/xray/autostart` | Bayrak dosyası: varsa açılışta Xray/TProxy otomatik başlar |
| `/data/xray/tproxy_off` | Bayrak dosyası: varsa watchdog `PREROUTING -j XRAY` kuralını geri eklemez |
| `/data/xray/ttl_value` | Aktif WAN TTL/HL tam sayı değeri (`1..255`) |
| `/data/backup_install_<TS>/` | `install.sh` tarafından her kurulumda otomatik alınan geri dönüş yedeği |

### Geçici Alan (`/tmp` — `tmpfs`, RAM üzerinde)

| Yol | Amaç |
|---|---|
| `/tmp/xray_stopped` | Xray kasten durduruldu (veya `autostart` kapalı) işareti; watchdog yeniden başlatmaz |
| `/tmp/xray_start.lock/pid` | Başlatma kilit dizini ve sahip PID (kabuk uyumlu) |
| `/tmp/xray_out_ip` | Aktif proxy sunucusunun çözümlenmiş IPv4 adresi |
| `/tmp/band_cgi.last` | Son radyo sıfırlama işleminin `/proc/uptime` tam saniye değeri |
| `/tmp/.devinfo_module_data` | ZLT stok modem daemon'u tarafından güncellenen sinyal/kota dosyası (salt okunur) |
| `/tmp/x28panel.run.pid` | `run.sh` tekil çalışma (singleton) PID dosyası |
| `/tmp/x28panel.log` | `x28panel` ve `run.sh` çıktısı (`run.sh` > 64 KB kırpar; `ram_cleaner` > 200 KB kırpar) |
| `/tmp/xray-error.log`, `/tmp/watchdog.log`, `/tmp/hev.log`, `/tmp/xray.log`, `/tmp/tun.log` | Çalışma zamanı logları (`tmpfs` üzerinde NAND aşınmasız; `ram_cleaner` 200 KB → 100 KB kırpar) |

### Sistem Alanı (`/etc`)

| Yol | Amaç |
|---|---|
| `/etc/init.d/boot` | `boot.hook` bloğunun eklendiği OpenWrt açılış betiği |
| `/etc/sysctl.d/99-x28-mem.conf` | Kalıcı kernel VM & conntrack ayarları |
| `/etc/hosts` | Proxy sunucusu IP sabitlemesi (`<ip> <host>`) |
| `/etc/TZ` | `UTC0` zaman dilimi |

---

## 4. Performans ve Bellek Bütçeleri

| Kaynak / Metrik | Hedef / Limit | Uygulama Mekanizması |
|---|---|---|
| **Cihaz Toplam Boşta RAM** | Hedef: ~230+ MB `MemAvailable` (628.5 MB Linux `MemTotal` / 896 MB fiziksel) | `99-x28-mem.conf` + `uci log_size=256` (`logd` ~14–29 MB kazanç) + `ram_cleaner` (< 64 MB `drop_caches=1`) |
| **`x28panel` RAM Bütçesi** | `GOMEMLIMIT=24MiB`, `GOGC=25` (canlı ZLT X28 `VmRSS`: **11.36 MiB**, `VmHWM`: **12.41 MiB**, `11 FD`) | `run.sh` env + `internal/config/runtime.go` varsayılanı |
| **`x28panel` FD Limiti** | `ulimit -n 4096` | `run.sh` |
| **`xray.bin` RAM Bütçesi** | `GOMEMLIMIT=72MiB`, `GOGC=25` (tipik RSS: ~35–58 MiB; AdBlock kapalıyken `.dat` yüklenmez) | `internal/xray/manager.go` + `deploy/modem/data/xray/bin/xray` + THP `madvise` + satır içi özel CIDR/domain |
| **`xray.bin` FD Limiti** | `RLIMIT_NOFILE=32768` | `internal/platform/process.go` (`setrlimit`) + `bin/xray` sarmalayıcı (`too many open files` çözümü) |
| **Xray Bağlantı Zaman Aşımı** | `handshake=4s`, `connIdle=60s`, `uplinkOnly=1s`, `downlinkOnly=2s` | `config.json.example` `policy.levels.0` |
| **Conntrack Zaman Aşımı** | TCP established `600s`, UDP stream `90s` | `/etc/sysctl.d/99-x28-mem.conf` |
| **HTTP Sunucu Zaman Aşımı** | `ReadHeaderTimeout=10s`, `IdleTimeout=60s` | `internal/server/server.go` |
| **Arayüz Polling Zaman Aşımı** | 3.5 sn `AbortController` + tek-uçuş (`_busy*`) + `document.hidden` duraklatma | `web/js/{core,boot}.js` |
| **Binary Boyutu (`x28panel`)** | **7.38 MiB** (`7,733,408 B` — `go1.27.4`, gömülü `web.FS` dahil, `-trimpath -ldflags "-s -w"`, `CGO_ENABLED=0`) | `scripts/build.ps1` (`/data` toplam paket ~66.3 MB / 287 MB) |
| **Web UI Kablo Boyutu (18 dosya)** | **41.1 KiB (`42,078 B` gzip)** / `156,834 B` ham — paralel yükleme **52.3 ms** (`304 Not Modified`: `0 B`) | `web.FS` ön-sıkıştırılmış gzip + SHA-256 `ETag` (eski `184.5 KiB` tek dosyaya göre **%77.7 küçülme / 4.5x**) |
| **Canlı ZLT X28 API Yanıt Süresi** | `tcpping` **5.1 ms**, `getlog` **8.0 ms** (`1.6 KiB` gzip — 10x küçük), `geoinfo` **8.7 ms** (547x hızlı), `band.cgi` **138.2 ms** (2.8x hızlı), `cmd.cgi?a=status` **140.6 ms**, `stats.cgi` **141.5 ms**, `info.cgi` **234.2 ms** (6.3x hızlı) | `Readdirnames` sıfır-`lstat` tek-geçişli `FindPIDsMulti` + `GzipMiddleware` |
