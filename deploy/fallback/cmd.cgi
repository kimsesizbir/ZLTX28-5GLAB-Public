#!/bin/sh
# ZLT X28 CMD API
XRAY_BIN="/data/xray/bin/xray"
XRAY_CFG="/data/xray/config.json"
XRAY_LOG="/data/xray/logs/error.log"
TUN_BIN="/data/xray/bin/hev-socks5-tunnel"
TUN_CFG="/data/xray/tun_config.yml"
AUTOSTART="/data/xray/autostart"
IPT="/usr/sbin/iptables"
ipt() { "$IPT" -w 5 "$@"; }
GEO_DIR="/data/xray/bin"

xray_running() { pgrep -f "xray.*config" > /dev/null 2>&1; }
tun_running()  { pgrep -f "hev-socks5" > /dev/null 2>&1 && ip link show tun0 > /dev/null 2>&1; }
tproxy_active(){ ipt -t nat -S PREROUTING 2>/dev/null | grep -q "XRAY"; }
start_locked() {
    [ -d /tmp/xray_start.lock ] || return 1
    OLDPID=$(cat /tmp/xray_start.lock/pid 2>/dev/null)
    [ -n "$OLDPID" ] && kill -0 "$OLDPID" 2>/dev/null
}
wait_xray_up() {
    w=0
    while [ $w -lt 3 ]; do
        xray_running && return 0
        sleep 1
        w=$((w+1))
    done
    xray_running
}
clear_xray_rules() {
    while ipt -t nat -D PREROUTING -j XRAY 2>/dev/null; do :; done
    while ipt -t mangle -D PREROUTING -i br0 -p udp -j UDPTUN 2>/dev/null; do :; done
    while ipt -t mangle -D OUTPUT -j XRAYOUT 2>/dev/null; do :; done
    while ipt -t nat -D OUTPUT -j XRAYDNS 2>/dev/null; do :; done
}

case "$QUERY_STRING" in
*a=read_log*)
    printf "Content-Type: text/plain\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"
    [ -f "$XRAY_LOG" ] && tail -150 "$XRAY_LOG"
    exit 0
    ;;
*a=getlog*)
    printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"
    if [ -f "$XRAY_LOG" ]; then
        printf '{"ok":true,"log":"'
        tail -120 "$XRAY_LOG" | tr -d '\r' | tr '\t\001-\010\013-\037' ' ' | sed 's/\\/\\\\/g;s/"/\\"/g' | awk '{printf "%s\\n",$0}'
        printf '"}'
    else
        printf '{"ok":true,"log":""}'
    fi
    exit 0
    ;;
*a=clearlog*)
    printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"
    : > "$XRAY_LOG" 2>/dev/null
    : > /tmp/xray.log 2>/dev/null
    printf '{"ok":true,"msg":"temizlendi"}'
    exit 0
    ;;
*a=geoinfo*)
    printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"
    gi_f="$GEO_DIR/geoip.dat"
    gs_f="$GEO_DIR/geosite.dat"
    if [ -f "$gi_f" ]; then
        gi_sz=$(wc -c < "$gi_f" 2>/dev/null || echo 0)
        gi_dt=$(date -r "$gi_f" '+%Y-%m-%d' 2>/dev/null || echo '-')
        gi_json="{\"exists\":true,\"size\":$gi_sz,\"date\":\"$gi_dt\"}"
    else
        gi_json='{"exists":false,"size":0,"date":"-"}'
    fi
    if [ -f "$gs_f" ]; then
        gs_sz=$(wc -c < "$gs_f" 2>/dev/null || echo 0)
        gs_dt=$(date -r "$gs_f" '+%Y-%m-%d' 2>/dev/null || echo '-')
        gs_json="{\"exists\":true,\"size\":$gs_sz,\"date\":\"$gs_dt\"}"
    else
        gs_json='{"exists":false,"size":0,"date":"-"}'
    fi
    printf '{"ok":true,"geoip":%s,"geosite":%s}' "$gi_json" "$gs_json"
    exit 0
    ;;
esac

printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"

case "$QUERY_STRING" in
    *a=start*)
        rm -f /tmp/xray_stopped
        if xray_running; then
            printf '{"ok":true,"msg":"Xray baslatildi"}'
        else
            if ! start_locked; then
                (trap '' HUP; exec sh /data/xray/start.sh </dev/null >>/tmp/watchdog.log 2>&1) &
            fi
            if wait_xray_up; then
                printf '{"ok":true,"msg":"Xray baslatildi"}'
            else
                printf '{"ok":true,"msg":"Xray baslatiliyor..."}'
            fi
        fi
        ;;
    *a=stop*)
        touch /tmp/xray_stopped
        clear_xray_rules
        ipt -t nat -F XRAY 2>/dev/null
        pkill -f "xray.*config" 2>/dev/null
        # UDP tun0 -> xray socks'a gidiyordu; xray yokken UDP kopmasin diye TUN'u da kapat
        pkill -f "hev-socks5" 2>/dev/null
        ip link del tun0 2>/dev/null
        printf '{"ok":true,"msg":"Xray durduruldu"}'
        ;;
    *a=restart*)
        rm -f /tmp/xray_stopped
        if ! start_locked; then
            clear_xray_rules
            pkill -f "xray.*config" 2>/dev/null
            pkill -f "hev-socks5" 2>/dev/null
            (trap '' HUP; exec sh /data/xray/start.sh </dev/null >>/tmp/watchdog.log 2>&1) &
        fi
        if wait_xray_up; then
            printf '{"ok":true,"msg":"Xray yeniden baslatildi"}'
        else
            printf '{"ok":true,"msg":"Xray baslatiliyor..."}'
        fi
        ;;
    *a=tun_start*)
        pkill -f "hev-socks5" 2>/dev/null
        ip link del tun0 2>/dev/null
        sleep 1
        "$TUN_BIN" "$TUN_CFG" > /tmp/tun.log 2>&1 &
        sleep 2
        # tun0 silinince table 100 rotasi da gider; geri ekle
        ip link set tun0 up 2>/dev/null
        ip route replace default dev tun0 table 100 2>/dev/null
        tun_running && printf '{"ok":true,"msg":"TUN acildi (tun0)"}' \
                     || printf '{"ok":false,"msg":"TUN baslamiyor"}'
        ;;
    *a=tun_stop*)
        pkill -f "hev-socks5" 2>/dev/null
        sleep 1
        ip link del tun0 2>/dev/null
        printf '{"ok":true,"msg":"TUN kapatildi"}'
        ;;
    *a=tproxy_on*)
        rm -f /data/xray/tproxy_off; ipt -t nat -I PREROUTING 1 -j XRAY 2>/dev/null
        tproxy_active && printf '{"ok":true,"msg":"TProxy aktif"}' \
                       || printf '{"ok":false,"msg":"TProxy eklenemedi"}'
        ;;
    *a=tproxy_off*)
        ipt -t nat -D PREROUTING -j XRAY 2>/dev/null; touch /data/xray/tproxy_off
        printf '{"ok":true,"msg":"TProxy devre disi"}'
        ;;
    *a=autostart_on*)
        touch "$AUTOSTART"
        printf '{"ok":true,"msg":"Oto baslat acildi"}'
        ;;
    *a=autostart_off*)
        rm -f "$AUTOSTART"
        printf '{"ok":true,"msg":"Oto baslat kapatildi"}'
        ;;
    *a=status*)
        XR=false; TN=false; TP=false; AS=false
        xray_running   && XR=true
        tun_running    && TN=true
        tproxy_active  && TP=true
        [ -f "$AUTOSTART" ] && AS=true
        printf '{"ok":true,"xray":%s,"tun":%s,"tproxy":%s,"autostart":%s}' \
            "$XR" "$TN" "$TP" "$AS"
        ;;
    *a=save_profiles*)
        cat > /data/www/profiles.json
        printf '{"ok":true,"msg":"Profiller kaydedildi"}'
        ;;
    *a=save_html*)
        cp /data/www/index.html /data/www/index.html.bak 2>/dev/null
        cat > /data/www/index.html
        printf '{"ok":true,"msg":"Panel guncellendi"}'
        ;;
    *a=save_config*)
        cat > /tmp/xc.json
        cp /tmp/xc.json /data/xray/config.json
        cp /tmp/xc.json /data/www/config.json
        printf '{"ok":true,"msg":"Config kaydedildi"}'
        ;;
    *a=updgeo*)
        TYPE=$(echo "$QUERY_STRING" | sed 's/.*type=\([^&]*\).*/\1/' | tr -cd 'a-z')
        [ -z "$TYPE" ] && TYPE="geoip"
        F="$GEO_DIR/${TYPE}.dat"
        if [ "$TYPE" = "geoip" ]; then
            URL="https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geoip.dat"
        elif [ "$TYPE" = "geosite" ]; then
            URL="https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download/geosite.dat"
        else
            printf '{"ok":false,"msg":"Bilinmeyen geo tipi"}'; exit 0
        fi
        wget -q --no-check-certificate -O "${F}.tmp" "$URL" 2>/tmp/wget.err
        if [ $? -eq 0 ] && [ -s "${F}.tmp" ]; then
            mv "${F}.tmp" "$F"
            SZ=$(wc -c < "$F" | awk '{printf "%.1f", $1/1048576}')
            printf '{"ok":true,"msg":"%s.dat guncellendi (%s MB)"}' "$TYPE" "$SZ"
        else
            rm -f "${F}.tmp"
            printf '{"ok":false,"msg":"Indirme basarisiz"}'
        fi
        ;;
    *a=delgeo*)
        TYPE=$(echo "$QUERY_STRING" | sed 's/.*type=\([^&]*\).*/\1/' | tr -cd 'a-z')
        [ -z "$TYPE" ] && { printf '{"ok":false,"msg":"Tip belirtin"}'; exit 0; }
        F="$GEO_DIR/${TYPE}.dat"
        if [ -f "$F" ]; then
            rm -f "$F"
            printf '{"ok":true,"msg":"%s.dat silindi"}' "$TYPE"
        else
            printf '{"ok":false,"msg":"%s.dat bulunamadi"}' "$TYPE"
        fi
        ;;
    *a=tcpping*)
        HOST=$(echo "$QUERY_STRING" | sed 's/.*host=\([^&]*\).*/\1/' | sed 's/%3A/:/g;s/%2E/./g' | tr -cd 'a-zA-Z0-9.:-')
        PORT=$(echo "$QUERY_STRING" | sed -n 's/.*[?&]port=\([0-9]*\).*/\1/p')
        case "$HOST" in *:*)
            PORT=${HOST##*:}; HOST=${HOST%:*}
            ;;
        esac
        [ -z "$PORT" ] && PORT=443
        [ -z "$HOST" ] && { printf '{"ok":false,"ms":-1,"msg":"Host belirtin"}'; exit 0; }
        BEST=-1
        i=0
        while [ $i -lt 2 ]; do
            # time_connect - time_namelookup = saf TCP handshake (DNS suresi haric)
            # max-time kisa: TCP connect olcumu icin yeter, sunucu yanit beklemeyiz
            CT=$(curl -s --max-time 2 --connect-timeout 2 \
                -o /dev/null -w "%{time_connect} %{time_namelookup}" \
                "http://$HOST:$PORT" 2>/dev/null)
            M=$(echo "$CT" | awk '{ms=int(($1-$2)*1000); if(ms>0)print ms; else if($1>0)print int($1*1000); else print -1}')
            if [ "$M" -gt 0 ]; then
                if [ "$BEST" -lt 0 ] || [ "$M" -lt "$BEST" ]; then BEST=$M; fi
            fi
            i=$((i+1))
        done
        if [ "$BEST" -gt 0 ]; then
            printf '{"ok":true,"ms":%d}' "$BEST"
        else
            printf '{"ok":false,"ms":-1,"msg":"Baglanamadi"}'
        fi
        ;;
    *a=reboot*)
        printf '{"ok":true,"msg":"Modem yeniden basliyor"}'
        (sleep 2 && reboot) &
        ;;
    *a=time_sync*)
        TS=$(echo "$QUERY_STRING" | grep -o 'ts=[0-9]*' | cut -d= -f2 | tr -cd '0-9')
        [ -z "$TS" ] && { printf '{"ok":false,"msg":"ts gerekli"}'; exit 0; }
        date -s "@$TS" > /dev/null 2>&1
        NEWDATE=$(date '+%Y-%m-%d %H:%M:%S')
        printf '{"ok":true,"msg":"Saat ayarlandi: %s"}' "$NEWDATE"
        ;;
    *)
        printf '{"ok":false,"msg":"Bilinmeyen komut"}'
        ;;
esac
exit 0
