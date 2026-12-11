#!/bin/sh
# ZLT X28 5G LAB - Go panel + xray/tproxy kurulumu (monorepo)
# Modemde calistir:  sh install.sh [--no-fallback]
# Hedef: OpenWrt 19.07, MT6890, aarch64 (ZLT X28). Telnet/SSH root gerekir.
set -e

SRC="$(cd "$(dirname "$0")" && pwd)"
TP="$SRC/third_party"
WEB="$SRC/web"
MODEM="$SRC/deploy/modem"
FALLBACK="$SRC/deploy/fallback"
TS="$(date +%Y%m%d_%H%M%S)"
BK="/data/backup_install_$TS"
INSTALL_FALLBACK=1
NEEDCFG=0

for arg in "$@"; do
  case "$arg" in
    --no-fallback) INSTALL_FALLBACK=0 ;;
    -h|--help)
      echo "Kullanim: sh install.sh [--no-fallback]"
      exit 0
      ;;
  esac
done

say() { echo "[*] $*"; }
die() { echo "[HATA] $*" >&2; exit 1; }

# --- kaynak dogrulamasi ---
[ -d "$TP" ]             || die "third_party/ klasoru bulunamadi ($TP). Repoyu tam kopyala."
[ -d "$WEB" ]            || die "web/ klasoru bulunamadi ($WEB). Repoyu tam kopyala."
[ -f "$WEB/index.html" ] || die "web/index.html bulunamadi ($WEB/index.html). Repoyu tam kopyala."
[ -d "$MODEM" ]          || die "deploy/modem/ klasoru bulunamadi ($MODEM). Repoyu tam kopyala."

X28BIN=""
if [ -f "$SRC/deploy/bin/x28panel" ]; then
  X28BIN="$SRC/deploy/bin/x28panel"
elif [ -f "$SRC/dist/x28panel" ]; then
  X28BIN="$SRC/dist/x28panel"
else
  die "x28panel binary bulunamadi (deploy/bin/x28panel veya dist/x28panel). Once PC'de scripts/build.ps1 calistirin."
fi

# --- cihaz dogrulamasi ---
if [ -f /etc/openwrt_release ]; then
  . /etc/openwrt_release 2>/dev/null || true
  echo "$DISTRIB_TARGET" | grep -q "mt6890" || say "UYARI: hedef mt6890 degil ($DISTRIB_TARGET) - yine de devam."
fi
[ -d /data ] || die "/data yok - bu bir ZLT X28 degil gibi."

say "Yedek: $BK"
mkdir -p "$BK"

# --- atomik dosya kurulumu (calisan binary'lerde ETXTBSY'yi onler) ---
install_file() {
  src="$1"
  dst="$2"
  mkdir -p "$(dirname "$dst")"
  if [ -f "$dst" ]; then
    relbk="${dst#/}"
    mkdir -p "$BK/$(dirname "$relbk")"
    cp -p "$dst" "$BK/$relbk" 2>/dev/null || true
  fi
  cp -p "$src" "$dst.tmp.$$"
  mv -f "$dst.tmp.$$" "$dst"
}

copy_tree() {
  # $1 kaynak dizin, $2 hedef kok
  root_src="$1"
  root_dst="$2"
  (cd "$root_src" && find . -type f) | while read -r rel; do
    rel="${rel#./}"
    install_file "$root_src/$rel" "$root_dst/$rel"
  done
}

copy_web_tree() {
  # $1 kaynak web dizini, $2 hedef www dizini (embed.go/*.go ve canli config/profiles JSON korunur)
  root_src="$1"
  root_dst="$2"
  (cd "$root_src" && find . -type f) | while read -r rel; do
    rel="${rel#./}"
    case "$rel" in
      *.go|config.json|profiles.json) continue ;;
    esac
    install_file "$root_src/$rel" "$root_dst/$rel"
  done
}

# --- 1) dosyalari kopyala ---
say "Modem yapilandirma ve sarmalayicilar kopyalaniyor -> /data"
copy_tree "$MODEM/data" /data

say "Ucuncu parti binary ve geo verileri kopyalaniyor -> /data/xray/bin"
for f in xray.bin hev-socks5-tunnel geoip.dat geosite.dat; do
  [ -f "$TP/$f" ] || die "Eksik third_party dosyasi: $TP/$f"
  install_file "$TP/$f" "/data/xray/bin/$f"
done

say "Moduler web arayuzu (index.html, css/*, js/*) kopyalaniyor -> /data/www"
copy_web_tree "$WEB" /data/www

say "x28panel binary kuruluyor -> /data/x28panel/x28panel"
install_file "$X28BIN" /data/x28panel/x28panel

if [ "$INSTALL_FALLBACK" = "1" ] && [ -d "$FALLBACK" ]; then
  say "Acil durum mini_httpd fallback CGI scriptleri kopyalaniyor -> /data/www"
  copy_tree "$FALLBACK" /data/www
fi

# --- 2) calistirma izinleri ---
say "Izinler ayarlaniyor"
chmod +x /data/x28panel/x28panel /data/x28panel/run.sh 2>/dev/null || true
chmod +x /data/xray/bin/xray /data/xray/bin/xray.bin /data/xray/bin/hev-socks5-tunnel 2>/dev/null || true
chmod +x /data/www/*.cgi /data/www/*.sh 2>/dev/null || true
chmod 644 /data/www/index.html /data/www/css/*.css /data/www/js/*.js 2>/dev/null || true
mkdir -p /data/xray/logs

# --- 3) config: gercek anahtar yoksa ornekten uret ---
if [ ! -f /data/xray/config.json ]; then
  cp /data/xray/config.json.example /data/xray/config.json
  [ -f /data/www/config.json ] || cp /data/www/config.json.example /data/www/config.json 2>/dev/null || true
  NEEDCFG=1
fi
if [ ! -f /data/www/profiles.json ]; then
  cp /data/www/profiles.json.example /data/www/profiles.json 2>/dev/null || true
fi

# Mevcut config.json dosyalarinda NAND yipranmasini onlemek icin error.log -> /tmp/xray-error.log gecisi
for cfg in /data/xray/config.json /data/www/config.json; do
  if [ -f "$cfg" ] && grep -q '/data/xray/logs/error\.log' "$cfg" 2>/dev/null; then
    relbk="${cfg#/}"
    mkdir -p "$BK/$(dirname "$relbk")"
    cp -p "$cfg" "$BK/$relbk" 2>/dev/null || true
    sed 's|/data/xray/logs/error\.log|/tmp/xray-error.log|g' "$cfg" > "$cfg.tmp.$$" && mv -f "$cfg.tmp.$$" "$cfg"
    say "Xray hata log yolu tmpfs'e tasindi ($cfg -> /tmp/xray-error.log)"
  fi
done

# --- 4) VM/conntrack sysctl + rc.local duzeltmesi ---
if [ -f "$MODEM/etc/sysctl.d/99-x28-mem.conf" ]; then
  install_file "$MODEM/etc/sysctl.d/99-x28-mem.conf" /etc/sysctl.d/99-x28-mem.conf
  sysctl -p /etc/sysctl.d/99-x28-mem.conf 2>/dev/null || true
fi
if [ -f /etc/rc.local ] && grep -q '^exit 0' /etc/rc.local && grep -A5 '^exit 0' /etc/rc.local | grep -q 'swappiness'; then
  mkdir -p "$BK/etc"
  cp -p /etc/rc.local "$BK/etc/rc.local.orig" 2>/dev/null || true
  awk '/^exit 0/{print "[ -w /proc/sys/vm/swappiness ] && echo 10 > /proc/sys/vm/swappiness"; print "[ -w /proc/sys/vm/vfs_cache_pressure ] && echo 150 > /proc/sys/vm/vfs_cache_pressure"; print "[ -w /proc/sys/net/netfilter/nf_conntrack_tcp_timeout_established ] && echo 600 > /proc/sys/net/netfilter/nf_conntrack_tcp_timeout_established"; print; next} /echo 10 > \/proc\/sys\/vm\/swappiness/{next} {print}' /etc/rc.local > /tmp/rc.local.new.$$ && mv /tmp/rc.local.new.$$ /etc/rc.local && chmod +x /etc/rc.local
  say "rc.local swappiness sirasi duzeltildi"
fi

# OpenWrt logd halka tamponunu 256 KB ile sinirla (Quectel RIL debug selinin 30 MB RAM yemesini onler)
if command -v uci >/dev/null 2>&1; then
  CUR_LOGSZ="$(uci -q get system.@system[0].log_size 2>/dev/null || true)"
  NEED_LOGSZ=0
  case "$CUR_LOGSZ" in
    ''|*[!0-9]*) NEED_LOGSZ=1 ;;
    *) [ "$CUR_LOGSZ" -gt 256 ] && NEED_LOGSZ=1 ;;
  esac
  if [ "$NEED_LOGSZ" = "1" ]; then
    if uci set system.@system[0].log_size='256' 2>/dev/null && uci commit system 2>/dev/null; then
      /etc/init.d/log reload 2>/dev/null || true
      say "logd halka tamponu 256 KB olarak sinirlandi (onceki: ${CUR_LOGSZ:-varsayilan})"
    fi
  fi
fi

# --- 5) acilis kancasini /etc/init.d/boot'a ekle / guncelle ---
BOOT=/etc/init.d/boot
HOOK="$MODEM/etc/init.d/boot.hook"
if [ -f "$BOOT" ] && [ -f "$HOOK" ]; then
  mkdir -p "$BK/etc/init.d"
  cp -p "$BOOT" "$BK/etc/init.d/boot.orig" 2>/dev/null || true

  if grep -q '^# --- ZLTX28-5GLAB-BEGIN ---' "$BOOT" 2>/dev/null; then
    awk '
      /^# --- ZLTX28-5GLAB-BEGIN ---/{skip=1; next}
      /^# --- ZLTX28-5GLAB-END ---/{skip=0; next}
      !skip {print}
    ' "$BOOT" > /tmp/boot.clean.$$
    printf '\n' >> /tmp/boot.clean.$$
    cat "$HOOK" >> /tmp/boot.clean.$$
    mv -f /tmp/boot.clean.$$ "$BOOT"
    chmod +x "$BOOT"
    say "boot.hook guncellendi (mevcut blok yenilendi)"
  elif grep -qE 'x28panel/run\.sh|autostart_xray\.sh|watchdog\.sh|ram_clean\.sh|^make_sysupgrade\(\)' "$BOOT" 2>/dev/null; then
    START_LN="$(grep -n '^make_sysupgrade()' "$BOOT" | head -n 1 | cut -d: -f1)"
    END_LN="$(grep -nE 'ram_clean\.sh|x28panel/run\.sh|watchdog\.sh|autostart_xray\.sh|start_panel &' "$BOOT" | tail -n 1 | cut -d: -f1)"
    if [ -n "$START_LN" ] && [ -n "$END_LN" ] && [ "$END_LN" -ge "$START_LN" ]; then
      awk -v s="$START_LN" -v e="$END_LN" 'NR < s || NR > e {print}' "$BOOT" > /tmp/boot.clean.$$
    else
      grep -vE 'x28panel/run\.sh|autostart_xray\.sh|watchdog\.sh|ram_clean\.sh' "$BOOT" > /tmp/boot.clean.$$
    fi
    printf '\n' >> /tmp/boot.clean.$$
    cat "$HOOK" >> /tmp/boot.clean.$$
    mv -f /tmp/boot.clean.$$ "$BOOT"
    chmod +x "$BOOT"
    say "eski boot.hook temizlenip yeni Go boot.hook ile degistirildi (yedek: $BK/etc/init.d/boot.orig)"
  else
    printf '\n' >> "$BOOT"
    cat "$HOOK" >> "$BOOT"
    say "boot.hook eklendi (yedek: $BK/etc/init.d/boot.orig)"
  fi
fi

# --- 6) tproxy/proxy'yi acilista aktiflestiren bayrak ---
touch /data/xray/autostart

say "KURULUM BITTI."
echo "----------------------------------------------------------"
if [ "$NEEDCFG" = "1" ]; then
  echo "!! config.json SABLON olarak kuruldu. Sunucu bilgini gir:"
  echo "   /data/xray/config.json  ->  __SERVER_ADDRESS__ ve __UUID__ doldur"
  echo "   (ayni sekilde /data/www/config.json ve /data/www/profiles.json)"
  echo "   Ya da panelden (http://192.168.70.1:5000) profil ekle."
  echo "----------------------------------------------------------"
fi
echo "Simdi: reboot   (veya elle)  sh /data/x28panel/run.sh &"
echo "Panel: http://192.168.70.1:5000"
