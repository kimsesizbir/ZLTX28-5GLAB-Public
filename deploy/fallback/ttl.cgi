#!/bin/sh
# TTL yonetimi CGI (iptables mangle)
printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"

TTL_FILE="/data/xray/ttl_value"

# Tum TTL/HL kurallarini (hangi degerde olursa olsun) kaldir
clear_ttl(){
    iptables -t mangle -S POSTROUTING 2>/dev/null | grep -- '-j TTL' | sed 's/^-A /-D /' | while read -r R; do
        eval iptables -t mangle $R 2>/dev/null
    done
    ip6tables -t mangle -S POSTROUTING 2>/dev/null | grep -- '-j HL' | sed 's/^-A /-D /' | while read -r R; do
        eval ip6tables -t mangle $R 2>/dev/null
    done
}

case "$QUERY_STRING" in
    *a=set*)
        V=$(echo "$QUERY_STRING" | sed -n 's/.*v=\([0-9]*\).*/\1/p')
        if [ -n "$V" ] && [ "$V" -ge 1 ] 2>/dev/null && [ "$V" -le 255 ]; then
            clear_ttl
            iptables -t mangle -A POSTROUTING -o ccmni1 -j TTL --ttl-set "$V" 2>/dev/null
            ip6tables -t mangle -A POSTROUTING -o ccmni1 -j HL --hl-set "$V" 2>/dev/null
            echo "$V" > "$TTL_FILE"
            printf '{"ok":true,"ttl":%s,"active":true}' "$V"
        else
            printf '{"ok":false,"msg":"Gecersiz TTL: 1-255"}'
        fi
        ;;
    *a=off*)
        rm -f "$TTL_FILE"
        clear_ttl
        printf '{"ok":true,"active":false}'
        ;;
    *a=status*)
        if [ -f "$TTL_FILE" ]; then
            printf '{"ok":true,"active":true,"ttl":"%s"}' "$(cat "$TTL_FILE")"
        else
            printf '{"ok":true,"active":false,"ttl":"off"}'
        fi
        ;;
    *)
        printf '{"ok":false,"msg":"Bilinmeyen komut"}'
        ;;
esac
