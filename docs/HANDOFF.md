# Devir Teslim Kılavuzu (HANDOFF) — ZLTX28-5GLAB-v2

Bu belge, projeyi devralacak mühendisin derleme, test, yeni özellik ekleme, modeme dağıtım, geri alma (rollback) ve bilinen donanım/firmware tuzaklarını hızla kavraması için hazırlanmıştır.

---

## 1. Hızlı Kontrol Listesi (Onboarding)

1. **Önkoşullar (PC):**
   - Go 1.24+ (dış bağımlılık yok, internet gerekmez; `scripts/build.ps1` ve `scripts/test.ps1` `PATH` dışındaki taşınabilir `GoPortable` kurulumunu da otomatik algılar).
   - GitHub CLI (`gh`) yalnızca `kur.ps1` ile doğrudan GitHub'dan indirme yaparken gerekir.
   - Modem erişimi: ZLT X28 LAN ağına bağlı (varsayılan `192.168.70.1`, telnet port `23`).
2. **Temel Belgeleri Okuyun:**
   - Mimari ve trafik akışı: [`ARCHITECTURE.md`](ARCHITECTURE.md)
   - Tam API ve CLI sözleşmesi: [`SPECS.md`](SPECS.md)
   - Günlük operasyon ve arıza giderme: [`RUNBOOK.md`](RUNBOOK.md)
   - Tarihçe ve kök neden analizleri: [`../NOTLAR.md`](../NOTLAR.md)
3. **Kod Tabanını Doğrulayın:**
   - Testleri çalıştırın: `.\scripts\test.ps1`
   - Çapraz derlemeyi çalıştırın: `.\scripts\build.ps1`

---

## 2. Derleme ve Test Prosedürü

### Testler (Windows veya Linux Host)

```powershell
.\scripts\test.ps1
```

Arka planda sırasıyla şunu çalıştırır:
```powershell
go vet ./...
go test -v ./...
```

Tüm birim testleri (`internal/config`, `internal/platform`, `internal/firewall`, `internal/xray`, `internal/modem`, `internal/telemetry`, `internal/geo`, `internal/diag`, `internal/daemon`, `internal/server/handlers`) `platform.CmdRunner` mock/stub'ları ve geçici dizinler kullandığı için modem donanımı olmadan Windows'ta saniyeler içinde tamamlanır.

### Çapraz Derleme (`linux/arm64` + Host `x28serve`)

```powershell
.\scripts\build.ps1
```

Bu betik şunları üretir:
- `deploy/bin/x28panel`: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o deploy/bin/x28panel ./cmd/x28panel`
- `dist/x28serve.exe`: Host üzerinde çalışan LAN dosya aktarım sunucusu (`./cmd/x28serve`)
- `deploy/bin/x28panel` ve `third_party/*` dosyalarının MD5 özetlerini ekrana basar (`MANIFEST.md` ile karşılaştırın).

---

## 3. Yeni Özellik Ekleme Kuralı ("1 Özellik = 1 Dosya")

Projede yeni bir API aksiyonu, sistem komutu veya arka plan görevi eklerken şu adımları izleyin:

1. **Doğru Domain Paketini Seçin:**
   - Ağ/iptables kuralı → `internal/firewall/<ozellik>.go`
   - Xray/TUN süreci → `internal/xray/<ozellik>.go`
   - Modem radyo/AT/ZLT API → `internal/modem/<ozellik>.go`
   - Sistem/sinyal ölçümü → `internal/telemetry/<ozellik>.go`
   - Periyodik arka plan görevi → `internal/daemon/<ozellik>.go`
2. **Yeni Dosya Açın, Mevcutları Şişirmeyin:** Her yeni mantıksal özellik kendi dosyasında ve mümkünse kendi birim testiyle yaşar.
3. **OS Çağrılarını Soyutlayın:** Doğrudan `exec.Command` çağırmak yerine `platform.CmdRunner` kullanın. Linux'a özgü syscall gerekiyorsa `<ad>_linux.go` ve `<ad>_other.go` çiftini oluşturun.
4. **Donanım Koruma Kurallarını İhlal Etmeyin:**
   - Her `iptables`/`ip6tables` çağrısı `internal/firewall` üzerinden (`-w 5`) gitmelidir.
   - Radyo sıfırlayan her yeni `modem` işlemi `Cooldown` (20 sn) kilidinden geçmelidir.
   - Kalıcı dosya yazımları `config.AtomicFileWrite` kullanmalıdır.
5. **İnce Handler + Wiring + Modüler Web UI (`web/`):**
   - `internal/server/handlers/` altında ilgili gruba (veya yeni dosyaya) ince HTTP adaptörünü ekleyin; `internal/server/router.go` ve `cmd/x28panel/wire.go` bağlantısını yapın; `handlers_test.go` içine `httptest` vakasını ekleyin.
   - Arayüz değişikliklerinde `web/css/{tokens,layout,components,pages}.css` kaskad sırasını ve `web/js/*.js` klasik global `<script>` yükleme sırasını koruyun (npm/bundler yoktur; satır içi `onclick=` işleyicileri global fonksiyon bekler). `install.sh` içindeki `copy_web_tree`, `web/embed.go` (`*.go`) dosyasını dışarıda bırakarak `index.html`, `css/*`, `js/*` dosyalarını `/data/www` altına atomik kopyalar.
6. **Sıfır Dış Bağımlılık:** `go.mod` dosyasına üçüncü parti modül eklemeyin.

---

## 4. Modem Dağıtım Prosedürü

### Senaryo A — Taze (Sıfır) ZLT X28 Modeme Kurulum

Proxy/TProxy henüz aktif olmadığı için tek satır PC kurulumu doğrudan çalışır:

```powershell
# 1) Bir kez GitHub girişi
gh auth login

# 2) Doğrudan kurulum (yerel repo kökünden)
.\kur.ps1

# Farklı modem IP, yedek CGI'ları atlama veya güvenli kuru deneme (install.sh çalıştırmadan):
.\kur.ps1 -ModemIP 192.168.1.1
.\kur.ps1 -NoFallback
.\kur.ps1 -NoInstall
```

Kurulum sonrasında modemde `/data/xray/config.json` henüz şablon (`__SERVER_ADDRESS__` / `__UUID__`) ise:
- Tarayıcıdan `http://192.168.70.1:5000` paneline girip profil ekleyin ve kaydedin (ya da `vi /data/xray/config.json` ile doldurun), ardından `reboot` yapın.

### Senaryo B — Halihazırda Aktif TProxy Çalışan Modeme Yeniden Kurulum / Yükseltme

> **Kritik Uyarı:** Aktif TProxy ve `XRAYOUT` kuralları çalışırken modemin yerel LAN'daki PC'ye `wget` ile bağlanması bazen yönlendirme kurallarıyla çakışabilir. Kurulum öncesi Xray/TProxy'yi durdurun:

```powershell
# PC'den telnet yardımcısıyla güvenli durdurma:
.\deploy\tn.ps1 "/data/x28panel/x28panel xray stop 2>/dev/null || { touch /tmp/xray_stopped; pkill -f xray.bin; iptables -w 5 -t nat -F XRAY; iptables -w 5 -t nat -D PREROUTING -j XRAY; iptables -w 5 -t mangle -D OUTPUT -j XRAYOUT; iptables -w 5 -t nat -D OUTPUT -j XRAYDNS; }" 10000

# Ardından kurulum:
.\kur.ps1
```

### Senaryo C — Yalnızca `x28panel` Binary'sini Hızlı Güncelleme (Geliştirme Döngüsü)

```powershell
# 1) Derle
.\scripts\build.ps1

# 2) PC'de deploy/bin dizinini sun (ayrı terminalde)
.\dist\x28serve.exe deploy\bin 0.0.0.0:8099

# 3) Modemde indir, MD5 doğrula, atomik değiştir ve süreci yeniden başlat (run.sh yeni binary'yi kaldırır)
.\deploy\tn.ps1 "wget -q -O /data/x28panel/x28panel.new http://<PC_IP>:8099/x28panel && md5sum /data/x28panel/x28panel.new && chmod +x /data/x28panel/x28panel.new && mv /data/x28panel/x28panel.new /data/x28panel/x28panel && kill \$(pidof x28panel)" 15000
```

### Senaryo D — Canlı Modemde Tahribatsız Yan-Port Testi (`/tmp` + `-embed-ui`)

`/data` veya `/etc` altına hiçbir şey yazmadan, çalışan `:5000` paneli ve Xray'i kesmeden yeni binary ve gömülü modüler arayüzü RAM üzerinde test etmek için:

```sh
# Modemde boş bir portta (ör. :5050) arka plan gözcüleri kapalı ve gömülü UI aktif başlat:
GOGC=25 GOMEMLIMIT=24MiB /tmp/x28panel-v2 -addr :5050 -d /data/www -no-daemon -embed-ui >/tmp/x28panel-v2.log 2>&1 &
# Test bitince temizle:
kill $(pidof x28panel-v2) && rm -f /tmp/x28panel-v2 /tmp/x28panel-v2.log
```

> **Windows Güvenlik Duvarı Notu:** `kur.ps1` veya `x28serve.exe` ilk çalıştığında 8099 portu için Windows Güvenlik Duvarı izni isteyebilir; özel ağda **İzin Ver** seçilmelidir, aksi halde modem `wget` zaman aşımına uğrar.

---

## 5. Geri Alma (Rollback) Prosedürü

`install.sh` her çalıştığında üzerine yazacağı tüm mevcut dosyaların (`/data/*`, `/etc/init.d/boot`, `/etc/sysctl.d/99-x28-mem.conf`, `/etc/rc.local`) yedeğini `/data/backup_install_<YYYYMMDD_HHMMSS>/` dizinine alır, çalışan binary'lerde `ETXTBSY` hatasını önlemek için atomik temp+mv kopyalama yapar ve `/etc/init.d/boot` içindeki kancayı `# --- ZLTX28-5GLAB-BEGIN/END ---` işaretleriyle temiz şekilde yükseltir (`--no-fallback` ile yedek CGI kopyalanması atlanabilir).

Hatalı bir dağıtımı geri almak için (telnet ile modemde):

```sh
# 1) Mevcut yedek klasörünü bul
ls -ld /data/backup_install_*

# 2) Örnek: BK=/data/backup_install_20261210_213000
BK=/data/backup_install_<ZAMAN_DAMGASI>

# 3) Panel ve xray'i durdur
touch /tmp/xray_stopped
killall x28panel xray.bin hev-socks5-tunnel 2>/dev/null

# 4) Yedeklenen dosyaları geri yükle
[ -f "$BK/etc/init.d/boot.orig" ] && cp -p "$BK/etc/init.d/boot.orig" /etc/init.d/boot
[ -f "$BK/etc/rc.local.orig" ] && cp -p "$BK/etc/rc.local.orig" /etc/rc.local
[ -f "$BK/etc/sysctl.d/99-x28-mem.conf" ] && cp -p "$BK/etc/sysctl.d/99-x28-mem.conf" /etc/sysctl.d/99-x28-mem.conf
[ -d "$BK/data/x28panel" ] && cp -rp "$BK/data/x28panel/"* /data/x28panel/
[ -d "$BK/data/www" ] && cp -rp "$BK/data/www/"* /data/www/
[ -d "$BK/data/xray" ] && cp -rp "$BK/data/xray/"* /data/xray/

# 5) Yeniden başlat
reboot
```

Yalnızca `x28panel` çalışmaz hale gelirse `run.sh` 5 hızlı çöküşten sonra otomatik olarak `mini_httpd :5000` yedek moduna düşer; bu modda panel ve `/data/www/*.cgi` betikleri erişilebilir kalır.

---

## 6. Bilinen Donanım ve Firmware Tuzakları (Quirks)

| Konu | Detay ve Alınan Önlem |
|---|---|
| **MT6890 / OpenWrt 19.07 Hedefi** | Çekirdek Linux `4.19.205` (`aarch64_cortex-a55`), `/data` bölümü `ubi1_2` (287 MB NAND). Farklı firmware sürümlerinde `/etc/init.d/boot` ve `iptables` zincir sırası değişebilir; `install.sh` `DISTRIB_TARGET` içinde `mt6890` kontrolü yapar. |
| **`http.cgi` SIGABRT ve Modem Çip Assert** | ZLT'nin kapalı kaynak `/tzwww/cgi-bin/http.cgi` CGI'si üzerinden ardışık radyo/bant sıfırlaması yapıldığında `DIALER` durum makinesi art arda resetlenir, `http.cgi` `SIGABRT` ile çöker ve modem çipi assert vererek cihazı zorla yeniden başlatır (`NOTLAR.md` 12 Kasım 2026 analizi). Bu nedenle `carrier_guard.sh` kalıcı olarak kaldırılmış ve `internal/modem/cooldown.go` içine **20 sn sert soğuma kilidi** eklenmiştir. |
| **OpenWrt CA Sertifika Eksikliği** | Stok firmware'de güncel TLS kök sertifika paketi (CA bundle) bulunmayabilir; bu yüzden HTTPS istemcileri (`wget` veya Go `net/http`) `x509: certificate signed by unknown authority` hatası verebilir. `internal/geo/updater.go` önce sistem kök sertifikalarıyla dener, yalnızca bilinmeyen CA hatasında uyarı loglayarak TLS doğrulamasız yedek istemciye geçer. |
| **Günlük 05:00 UTC Stok Reboot Cron'u** | ZLT stok crontab'ı her gün `05:00 UTC` (`08:00 TRT`) saatinde `/tmp/.directory_for_cron_controller_inotify/reboot_immediately` oluşturarak modemi yeniden başlatır. Bu sırada `/tmp/*` temizlenir ve modem `download_flow`/`upload_flow` oturum sayaçları sıfırlanır ("Bugün" göstergesi bu davranışa dayanır). |
| **Fiziksel RAM vs Linux `MemTotal` ve `+3.00` Loadavg Sapması** | Donanımda 896 MB RAM bulunur ancak 267.3 MB'ı açılışta MT6890 5G DSP'ye ayrıldığı için Linux `MemTotal` **628.5 MB** görünür (~200 MB da `mt_wifi`/`mtk_warp`/`ccmni` çekirdek sürücülerince tutulur). Ayrıca `D` durumunda bekleyen 3 MediaTek çekirdek iş parçacığı (`ccci_poll1`, `isr_count_polli`, `wed_task0`) nedeniyle `/proc/loadavg` boştayken bile sabit **`+3.00`** ofsetle (`~3.4` = gerçek `~0.4` yük) raporlanır. |
| **Xray Geo-Protobuf Başlangıç Sıçraması & `logd` Şişmesi** | Xray her başlangıçta `geoip.dat` + `geosite.dat` (26.6 MB) dosyalarını ayrıştırırken geçici ~80–130 MB protobuf belleği ayırır; Quectel RIL debug logları ise stok `/sbin/logd -S 10240` sürecini ~30 MB RSS'e kadar şişirebilir (`uci set system.@system[0].log_size='256'` ile daraltılabilir). |
| **`/etc/rc.local` `swappiness` Hatası** | Bazı stok imajlarda `/etc/rc.local` içinde `exit 0` satırı `echo 10 > /proc/sys/vm/swappiness` satırından önce yer alır; bu nedenle `vm.swappiness=100` kalır ve `zram0` swap agresif dolar. `install.sh` hem `/etc/sysctl.d/99-x28-mem.conf` kurar hem de `/etc/rc.local` içindeki bu sırayı otomatik düzeltir. |
| **Eski `awk` 53-bit Kayan Nokta Limiti** | Eski `band.cgi` kabuk betiğinde `2^(b-1)` çift duyarlıklı kayan nokta (`double`) kullandığından 53'ün üstündeki 5G NR bantlarında (ör. `n78` → `2^77`) bitmask hassasiyeti bozuluyordu. Go sürümü `math/big.Int` ile tam kesinlik sağlar. |
| **`Xray-core v26.11.9` TLS Şeması** | `v26.11.9` sürümünde eski `allowInsecure` alanı kaldırılmıştır. `config.json.example` güncel `verifyPeerCertByName` alanını kullanır. |
| **Stok Firewall Reload'ı** | OpenWrt'nin kendi firewall betiği yeniden yüklendiğinde `nat PREROUTING -j XRAY` kuralını silebilir. `internal/daemon/watchdog.go` 10 saniyede bir bu kuralı kontrol edip (`/data/xray/tproxy_off` yoksa) geri ekler. |
