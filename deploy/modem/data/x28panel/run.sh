#!/bin/sh
# x28panel gozcu: Go paneli :5000 ve :2017'de tutar; 5 hizli cokuste mini_httpd'ye duser
BIN=/data/x28panel/x28panel
DOCROOT=/data/www
LOCK=/tmp/x28panel.run.pid
LOG=/tmp/x28panel.log

[ -f "$LOCK" ] && kill -0 "$(cat "$LOCK")" 2>/dev/null && exit 0
echo $$ > "$LOCK"
trap '' HUP

up() { cut -d. -f1 /proc/uptime; }
log() { echo "$(date '+%F %T') $*" >> "$LOG"; }
trim() { [ -f "$LOG" ] && [ "$(wc -c < "$LOG")" -gt 65536 ] && tail -c 32768 "$LOG" > "$LOG.t" && mv "$LOG.t" "$LOG"; }

fails=0
while true; do
    trim
    if [ -x "$BIN" ] && [ "$fails" -lt 5 ]; then
        for p in $(pgrep -f "mini_httpd -p 5000") $(pgrep -f "mini_httpd -p 2017"); do kill "$p" 2>/dev/null; done
        sleep 1
        t0=$(up)
        log "x28panel basliyor (hata sayaci=$fails)"
        ulimit -n 4096 2>/dev/null
        export GOGC=25 GOMEMLIMIT=24MiB
        "$BIN" -addr :5000,:2017 -d "$DOCROOT" >> "$LOG" 2>&1
        if [ $(( $(up) - t0 )) -lt 60 ]; then fails=$((fails + 1)); else fails=0; fi
        log "x28panel kapandi (hata sayaci=$fails)"
        sleep 2
    else
        log "YEDEK: mini_httpd :5000"
        /usr/bin/mini_httpd -p 5000 -d "$DOCROOT" -c "**.cgi" -u root -D >> "$LOG" 2>&1
        sleep 5
    fi
done
