# Operasyon ve Arıza Giderme Kılavuzu (RUNBOOK) — ZLTX28-5GLAB-v2

Bu kılavuz, üretimdeki bir ZLT X28 5G modemin 2. gün (Day-2) operasyonları, hızlı sağlık taraması, acil kurtarma ve bileşen güncelleme komutlarını içerir.

> **Modeme Komut Gönderme:**
> - Doğrudan telnet istemcisiyle: `telnet 192.168.70.1 23`
> - Windows PowerShell üzerinden tek komut: `.\deploy\tn.ps1 "<komut>" 10000`

---

## 1. Hızlı Sağlık Kontrolü (1 Dakikalık Triage)

### 1.1 Tek Komutla Panel & Sistem Özeti

```sh
# x28panel CLI üzerinden JSON sistem özeti (RAM, swap, disk, tun, xray RSS/FD)
/data/x28panel/x28panel info

# Xray, TUN, TProxy ve autostart bayrak durumu
/data/x28panel/x28panel xray status

# TTL durumu
/data/x28panel/x28panel ttl status
```

### 1.2 Çalışan Süreçler ve Portlar

```sh
# Beklenen temel süreçler: run.sh, x28panel, xray.bin, hev-socks5-tunnel
ps w | grep -E 'x28panel|xray|hev-socks5|mini_httpd' | grep -v grep

# Dinlenen portlar: 5000 (panel), 2017 (panel), 12345 (dokodemo-door), 1080 (socks5)
netstat -tulpn 2>/dev/null | grep -E ':5000|:2017|:12345|:1080'
```

### 1.3 Bellek, FD ve Conntrack Durumu

```sh
# RAM ve swap özeti (MemAvailable > 150 MB sağlıklı; < 64 MB kritik)
free -m
grep -E '^(MemTotal|MemFree|MemAvailable|Buffers|Cached|SwapTotal|SwapFree):' /proc/meminfo

# Kernel VM & conntrack parametre doğrulaması
sysctl vm.swappiness vm.vfs_cache_pressure vm.min_free_kbytes \
       net.netfilter.nf_conntrack_tcp_timeout_established \
       net.netfilter.nf_conntrack_udp_timeout_stream

# Aktif conntrack sayısı / üst sınır
cat /proc/sys/net/netfilter/nf_conntrack_count /proc/sys/net/netfilter/nf_conntrack_max 2>/dev/null

# Xray açık FD sayısı, FD limiti ve RSS belleği
XPID=$(pidof xray.bin)
[ -n "$XPID" ] && echo "PID=$XPID FDs=$(ls /proc/$XPID/fd | wc -l)" && \
  grep -E 'VmRSS|open files' /proc/$XPID/status /proc/$XPID/limits

# THP (Transparent Huge Pages) ayarı ([madvise] seçili olmalı)
cat /sys/kernel/mm/transparent_hugepage/enabled 2>/dev/null
```

### 1.4 Ağ, `tun0`, `iptables` ve `TTL` Doğrulaması

```sh
# Arayüzler (br0, ccmni1, tun0)
ip -4 addr show br0 ccmni1 tun0 2>/dev/null

# Policy routing (fwmark 0x64 -> table 100 -> tun0)
ip rule show | grep -E '100|0x64'
ip route show table 100

# NAT zincirleri (PREROUTING->XRAY, OUTPUT->XRAYDNS)
iptables -w 5 -t nat -S PREROUTING
iptables -w 5 -t nat -S XRAY
iptables -w 5 -t nat -S OUTPUT
iptables -w 5 -t nat -S XRAYDNS

# MANGLE zincirleri (PREROUTING->UDPTUN, OUTPUT->XRAYOUT, POSTROUTING->TTL)
iptables -w 5 -t mangle -S PREROUTING
iptables -w 5 -t mangle -S UDPTUN
iptables -w 5 -t mangle -S OUTPUT
iptables -w 5 -t mangle -S XRAYOUT
iptables -w 5 -t mangle -S POSTROUTING
ip6tables -w 5 -t mangle -S POSTROUTING

# Proxy host /etc/hosts sabitlemesi ve bayrak dosyaları
cat /tmp/xray_out_ip 2>/dev/null
tail -5 /etc/hosts
ls -la /data/xray/autostart /data/xray/tproxy_off /data/xray/ttl_value /tmp/xray_stopped /tmp/xray_start.lock 2>/dev/null
```

---

## 2. Log Triage

| Log Dosyası | Ne Anlatır | İnceleme Komutu |
|---|---|---|
| `/tmp/xray-error.log` *(eski: `/data/xray/logs/error.log`)* | Xray bağlantı, TLS, routing ve FD hataları (`too many open files`, `verifyPeerCertByName`, timeout) | `tail -n 80 /tmp/xray-error.log 2>/dev/null \|\| tail -n 80 /data/xray/logs/error.log` |
| `/tmp/x28panel.log` | `x28panel` HTTP/daemon logları ve `run.sh` çökme/yeniden başlatma kayıtları | `tail -n 80 /tmp/x28panel.log` |
| `/tmp/watchdog.log` | Watchdog Xray yeniden başlatmaları, TProxy/XRAYOUT/XRAYDNS geri ekleme ve `tun0` hataları | `tail -n 80 /tmp/watchdog.log` |
| `/tmp/hev.log` | `hev-socks5-tunnel` (`tun0` ↔ `:1080`) hataları | `tail -n 80 /tmp/hev.log` |
| `/data/log/aee_exp/db_history` & `/data/logs_backup/DIALER.log` | Stok modem çipi / `http.cgi` SIGABRT / ani reboot kayıtları | `tail -n 40 /data/log/aee_exp/db_history 2>/dev/null` |

---

## 3. Sık Karşılaşılan Arızalar ve Kurtarma Adımları

### 3.1 Panel Erişilemiyor (`:5000` / `:2017` Yanıt Vermiyor)

1. `x28panel` ve `run.sh` çalışıyor mu kontrol edin:
   ```sh
   ps w | grep -E 'x28panel|run.sh|mini_httpd' | grep -v grep
   tail -n 40 /tmp/x28panel.log
   ```
2. `run.sh` durmuşsa yeniden başlatın:
   ```sh
   rm -f /tmp/x28panel.run.pid
   sh /data/x28panel/run.sh &
   ```
3. **`mini_httpd` Acil Yedek Kurtarma (Manuel Tetikleme):** `x28panel` binary'si bozuksa veya acil web erişimi gerekiyorsa `x28panel`'i durdurup doğrudan `mini_httpd`'yi ayağa kaldırın:
   ```sh
   killall run.sh x28panel 2>/dev/null
   rm -f /tmp/x28panel.run.pid
   /usr/bin/mini_httpd -p 5000 -d /data/www -c "**.cgi" -u root -D &
   ```
   > Not: Normalde `run.sh`, `x28panel` 60 sn içinde 5 kez çökerse bu geçişi **otomatik** yapar. Sağlıklı binary yüklendikten sonra `mini_httpd`'yi kapatıp `sh /data/x28panel/run.sh &` çalıştırarak Go panele geri dönün.

### 3.2 İnternet / DNS Yok (TProxy veya `tun0` Takılı Kaldı)

1. Önce bayrak ve kuralları kontrol edin:
   ```sh
   /data/x28panel/x28panel xray status
   ip link show tun0
   ```
2. Acil durumda **proxy'yi tamamen devre dışı bırakıp** doğrudan WAN internetine dönmek için:
   ```sh
   /data/x28panel/x28panel xray stop
   ```
   Eğer `x28panel` çalışmıyorsa manuel temizlik:
   ```sh
   touch /tmp/xray_stopped
   while iptables -w 5 -t nat -D PREROUTING -j XRAY 2>/dev/null; do :; done
   while iptables -w 5 -t mangle -D PREROUTING -i br0 -p udp -j UDPTUN 2>/dev/null; do :; done
   while iptables -w 5 -t mangle -D OUTPUT -j XRAYOUT 2>/dev/null; do :; done
   while iptables -w 5 -t nat -D OUTPUT -j XRAYDNS 2>/dev/null; do :; done
   killall xray.bin hev-socks5-tunnel 2>/dev/null
   ip link del tun0 2>/dev/null
   ```
3. Temiz yeniden başlatma:
   ```sh
   /data/x28panel/x28panel xray restart
   ```

### 3.3 Xray `too many open files` veya Yüksek RAM Tüketimi

1. Çalışan `xray.bin` sürecinin FD limitinin `32768` olduğunu doğrulayın (`grep 'open files' /proc/$(pidof xray.bin)/limits`).
2. `config.json` içinde `policy.levels.0.connIdle` değerinin `60` olduğundan emin olun.
3. Gerekirse logları temizleyip Xray'i yeniden başlatın:
   ```sh
   : > /tmp/xray-error.log 2>/dev/null; : > /data/xray/logs/error.log 2>/dev/null
   /data/x28panel/x28panel xray restart
   ```

### 3.4 `band.cgi` İşlemi "Modem yeniden baglaniyor, X sn sonra tekrar deneyin" Diyor

Bu bir hata değil, `http.cgi` SIGABRT ve modem reboot'unu önleyen **20 sn donanım koruma kilididir**. Belirtilen süre dolduktan sonra isteği tekrarlayın. Kilit dosyasını (`/tmp/band_cgi.last`) elle silmeyin.

### 3.5 `xray_start.lock` Takılı Kaldı

Normalde eski PID ölü ise `x28panel` kilit dizinini otomatik temizler. Bir kabuk betiği kilit bırakmışsa kontrol edip kaldırın:
```sh
cat /tmp/xray_start.lock/pid 2>/dev/null
# İlgili PID artık yoksa:
rm -rf /tmp/xray_start.lock
```

---

## 4. Bileşen Güncelleme Prosedürleri

### 4.1 `geoip.dat` ve `geosite.dat` Güncelleme

**Seçenek 1 — Web Panel / HTTP API üzerinden (önerilen):**
```sh
wget -qO- "http://127.0.0.1:5000/cmd.cgi?a=updgeo&type=geoip"
wget -qO- "http://127.0.0.1:5000/cmd.cgi?a=updgeo&type=geosite"
```

**Seçenek 2 — PC üzerinden LAN aktarımla (modem dışarı çıkamıyorsa):**
1. PC'de `geoip.dat` / `geosite.dat` dosyalarını indirip `.\dist\x28serve.exe <klasor> 0.0.0.0:8099` ile sunun.
2. Modemde geçici dosyaya indirip atomik değiştirin ve Xray'i yeniden başlatın:
   ```sh
   wget -q -O /data/xray/bin/geoip.dat.tmp http://<PC_IP>:8099/geoip.dat && \
     mv /data/xray/bin/geoip.dat.tmp /data/xray/bin/geoip.dat
   wget -q -O /data/xray/bin/geosite.dat.tmp http://<PC_IP>:8099/geosite.dat && \
     mv /data/xray/bin/geosite.dat.tmp /data/xray/bin/geosite.dat
   /data/x28panel/x28panel xray restart
   ```

### 4.2 `xray.bin` Sürüm Yükseltme (`linux/arm64`)

1. Yeni Xray-core (`Xray-linux-arm64-v8a.zip`) arşivinden `xray` binary'sini PC'ye çıkarıp `xray.bin` olarak adlandırın ve `.\dist\x28serve.exe <klasor> 0.0.0.0:8099` ile sunun.
2. Modemde mevcut binary'yi yedekleyin, yenisini indirip sürüm ve `config.json` uyumluluğunu test edin:
   ```sh
   cp -p /data/xray/bin/xray.bin /data/xray/bin/xray.bin.bak
   wget -q -O /data/xray/bin/xray.bin.new http://<PC_IP>:8099/xray.bin
   chmod +x /data/xray/bin/xray.bin.new

   # Sürüm ve konfigürasyon doğrulaması (canlı süreci kesmeden)
   /data/xray/bin/xray.bin.new version
   /data/xray/bin/xray.bin.new run -test -c /data/xray/config.json
   ```
3. Test başarılıysa değiştirip yeniden başlatın:
   ```sh
   /data/x28panel/x28panel xray stop
   mv /data/xray/bin/xray.bin.new /data/xray/bin/xray.bin
   /data/x28panel/x28panel xray start
   ```
4. Sorun çıkarsa geri alın (`mv /data/xray/bin/xray.bin.bak /data/xray/bin/xray.bin && /data/x28panel/x28panel xray restart`).
5. Başarılı yükseltmeden sonra `/data/xray/bin/xray.bin.bak` dosyasını `/data` disk alanını korumak için silin, repodaki `third_party/xray.bin` ve `MANIFEST.md` MD5 özetini güncelleyin.
