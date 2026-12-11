#!/bin/sh
# ZLT X28 Stats CGI
printf "Content-Type: application/json\r\nAccess-Control-Allow-Origin: *\r\nCache-Control: no-cache\r\n\r\n"

PREV="/tmp/xf_stats_prev"
TEMP=$(awk '{printf "%d",$1/1000}' /sys/class/thermal/thermal_zone0/temp 2>/dev/null || echo 0)
MEM_TOTAL=$(awk '/MemTotal/{print int($2/1024)}' /proc/meminfo)
MEM_FREE=$(awk '/^(MemFree|Buffers|Cached):/{s+=$2} END{print int(s/1024)}' /proc/meminfo)
MEM_USED=$((MEM_TOTAL - MEM_FREE))
UPTIME=$(awk '{print int($1)}' /proc/uptime)

read U1 N1 S1 I1 W1 ign < /proc/stat
CPU_PCT=0
if [ -f "$PREV" ]; then
    OLD=$(sed -n '4p' "$PREV")
    set -- $OLD
    OU=$1; ON=$2; OS=$3; OI=$4; OW=$5
    CPU_PCT=$(awk -v u1=$U1 -v n1=$N1 -v s1=$S1 -v i1=$I1 -v w1=$W1 \
        -v ou=$OU -v on=$ON -v os=$OS -v oi=$OI -v ow=$OW 'BEGIN{
        dt=(u1+n1+s1+i1+w1)-(ou+on+os+oi+ow)
        di=(i1-oi)+(w1-ow)
        if(dt>0) v=int((dt-di)*100/dt); else v=0
        if(v<0)v=0; if(v>100)v=100; print v}' /dev/null)
fi

RX=$(cat /sys/class/net/ccmni1/statistics/rx_bytes 2>/dev/null); TX=$(cat /sys/class/net/ccmni1/statistics/tx_bytes 2>/dev/null)
[ -z "$RX" ] && RX=0; [ -z "$TX" ] && TX=0
NOW_MS=$(awk '{printf "%d",$1*1000}' /proc/uptime)
DL_BPS=0; UL_BPS=0
if [ -f "$PREV" ]; then
    PRX=$(sed -n '1p' "$PREV"); PTX=$(sed -n '2p' "$PREV"); PT=$(sed -n '3p' "$PREV")
    [ -z "$PRX" ] && PRX=0; [ -z "$PTX" ] && PTX=0; [ -z "$PT" ] && PT=$NOW_MS
    DT=$((NOW_MS - PT))
    if [ $DT -gt 100 ]; then
        DL_BPS=$(( (RX - PRX) * 1000 / DT ))
        UL_BPS=$(( (TX - PTX) * 1000 / DT ))
        [ $DL_BPS -lt 0 ] && DL_BPS=0; [ $UL_BPS -lt 0 ] && UL_BPS=0
    fi
fi
printf "%s\n%s\n%s\n%s %s %s %s %s\n" "$RX" "$TX" "$NOW_MS" "$U1" "$N1" "$S1" "$I1" "$W1" > "$PREV"

eval "$(sh /data/www/getsig.sh 2>/dev/null)"

printf '{"temp":%s,"mem_total":%s,"mem_used":%s,"uptime":%s,"cpu_pct":%s,"dl_bps":%s,"ul_bps":%s,"operator":"%s","net_type":"%s","rsrp":%s,"sinr":%s,"rsrq":%s,"plmn":"%s","mcc":"%s","mnc":"%s","band_4g":"%s","band_5g":"%s","bw5":"%s","bw5_total":%s,"nr_ca":%s,"lte_ca":%s,"nr_rank":%s,"lte_rank":%s,"pci5":"%s","pci4":"%s","module":"%s","dl_mcs":"%s","ul_mcs":"%s","day_dl_mb":%s,"day_ul_mb":%s,"mon_dl_mb":%s,"mon_ul_mb":%s}' \
    "$TEMP" "$MEM_TOTAL" "$MEM_USED" "$UPTIME" "$CPU_PCT" "$DL_BPS" "$UL_BPS" \
    "${operator:-?}" "${net_type:-?}" "${rsrp:--999}" "${sinr:-0}" "${rsrq:--999}" \
    "${mcc_mnc:-}" "${mcc:-?}" "${mnc:-?}" "${band_4g:-}" "${band_5g:-}" \
    "${bw5:-}" "${bw5_total:-0}" "${nr_ca:-0}" "${lte_ca:-0}" \
    "${nr_rank:-0}" "${lte_rank:-0}" "${pci5:-}" "${pci4:-}" "${module:-}" \
    "${dl_mcs:-}" "${ul_mcs:-}" "${day_dl:-0}" "${day_ul:-0}" "${mon_dl:-0}" "${mon_ul:-0}"
