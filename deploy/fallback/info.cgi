#!/bin/sh
printf "Content-Type: application/json; charset=utf-8\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"

KERNEL=$(uname -r 2>/dev/null)
ARCH=$(uname -m 2>/dev/null)
UP_SEC=$(awk '{print int($1)}' /proc/uptime 2>/dev/null)
[ -z "$UP_SEC" ] && UP_SEC=0
UP_D=$((UP_SEC / 86400))
UP_H=$(( (UP_SEC % 86400) / 3600 ))
UP_M=$(( (UP_SEC % 3600) / 60 ))
if [ "$UP_D" -gt 0 ]; then
    UPTIME="${UP_D}g ${UP_H}s ${UP_M}dk"
elif [ "$UP_H" -gt 0 ]; then
    UPTIME="${UP_H}s ${UP_M}dk"
else
    UPTIME="${UP_M}dk"
fi

TEMP=$(awk '{printf "%d",$1/1000}' /sys/class/thermal/thermal_zone0/temp 2>/dev/null || echo 0)
LOAD=$(awk '{print $1" "$2" "$3}' /proc/loadavg 2>/dev/null)

MEM_TOTAL=$(awk '/^MemTotal:/{print int($2/1024)}' /proc/meminfo)
MEM_AVAIL=$(awk '/^MemAvailable:/{print int($2/1024)}' /proc/meminfo)
MEM_FREE=$(awk '/^(MemFree|Buffers|Cached):/{s+=$2} END{print int(s/1024)}' /proc/meminfo)
MEM_USED=$((MEM_TOTAL - MEM_FREE))
SWAP_TOTAL=$(awk '/^SwapTotal:/{print int($2/1024)}' /proc/meminfo)
SWAP_FREE=$(awk '/^SwapFree:/{print int($2/1024)}' /proc/meminfo)
SWAP_USED=$((SWAP_TOTAL - SWAP_FREE))

DISK_DATA=$(df -h /data 2>/dev/null | awk 'NR==2{print $3" / "$2" ("$5")"}')
DISK_TMP=$(df -h /tmp 2>/dev/null | awk 'NR==2{print $3" / "$2" ("$5")"}')

LAN_IP=$(ip -4 addr show br0 2>/dev/null | awk '/inet /{print $2; exit}')
WAN_IP=$(ip -4 addr show ccmni1 2>/dev/null | awk '/inet /{print $2; exit}')
[ -z "$LAN_IP" ] && LAN_IP="-"
[ -z "$WAN_IP" ] && WAN_IP="-"

TUN_ST="Kapali"
ip link show tun0 >/dev/null 2>&1 && TUN_ST="Aktif"

XRAY_VER=$(/data/xray/bin/xray.bin version 2>/dev/null | awk 'NR==1{print $2}')
[ -z "$XRAY_VER" ] && XRAY_VER="-"

XPID=$(pgrep -f "xray.bin" 2>/dev/null | head -n 1)
XRSS=0; XFDS=0; XFDLIM=0
if [ -n "$XPID" ] && [ -d "/proc/$XPID" ]; then
    XRSS=$(awk '/^VmRSS:/{printf "%.1f",$2/1024}' "/proc/$XPID/status" 2>/dev/null)
    XFDS=$(ls "/proc/$XPID/fd" 2>/dev/null | wc -l)
    XFDLIM=$(awk '/open files/{print $4}' "/proc/$XPID/limits" 2>/dev/null)
else
    XPID="-"
fi

PPID_X=$(pgrep -f "x28panel/x28panel" 2>/dev/null | head -n 1)
PRSS=0
[ -n "$PPID_X" ] && [ -d "/proc/$PPID_X" ] && PRSS=$(awk '/^VmRSS:/{printf "%.1f",$2/1024}' "/proc/$PPID_X/status" 2>/dev/null)

AUTOSTART="false"
[ -f /data/xray/autostart ] && AUTOSTART="true"

printf '{"device":"ZLT X28 5G","kernel":"%s","arch":"%s","uptime":"%s","temp":%s,"load":"%s","mem_total":%s,"mem_used":%s,"mem_avail":%s,"swap_used":%s,"swap_total":%s,"disk_data":"%s","disk_tmp":"%s","lan_ip":"%s","wan_ip":"%s","tun":"%s","xray_ver":"%s","xray_pid":"%s","xray_rss":%s,"xray_fds":%s,"xray_fd_limit":%s,"panel_rss":%s,"autostart":%s}\n' \
    "$KERNEL" "$ARCH" "$UPTIME" "${TEMP:-0}" "$LOAD" \
    "${MEM_TOTAL:-0}" "${MEM_USED:-0}" "${MEM_AVAIL:-0}" "${SWAP_USED:-0}" "${SWAP_TOTAL:-0}" \
    "$DISK_DATA" "$DISK_TMP" "$LAN_IP" "$WAN_IP" "$TUN_ST" \
    "$XRAY_VER" "$XPID" "${XRSS:-0}" "${XFDS:-0}" "${XFDLIM:-0}" "${PRSS:-0}" "$AUTOSTART"
