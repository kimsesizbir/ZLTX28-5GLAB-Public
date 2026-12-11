#!/bin/sh
# band.cgi - ZLT X28 band lock / status / scan / cell lock
# Panel icin: ?a=status|set_lte|set_nr|set_mode|scan|register|lock_cell|unlock_cell|reset

# ---- ZLT API helper ----
zcall() {
  local b="$1"; local l=${#b}
  printf '%s' "$b" | env -i REQUEST_METHOD=POST CONTENT_TYPE=application/json CONTENT_LENGTH=$l /tzwww/cgi-bin/http.cgi 2>/dev/null | tail -1
}
zlogin() {
  local tr tok h sid lb lr
  tr=$(zcall '{"cmd":232,"method":"GET","sessionId":""}')
  tok=$(echo "$tr" | grep -o '"token":"[^"]*"' | cut -d'"' -f4)
  h=$(printf '%s' "${tok}admin" | openssl dgst -sha256 | awk '{print $2}')
  sid=$(printf '%s%s' "$RANDOM$RANDOM" "$RANDOM" | md5sum | awk '{print $1}')
  lb=$(printf '{"cmd":100,"method":"POST","sessionId":"%s","username":"admin","passwd":"%s","isAutoUpgrade":"0","subcmd":0}' "$sid" "$h")
  lr=$(zcall "$lb")
  echo "$lr" | grep -o '"sessionId":"[^"]*"' | cut -d'"' -f4
}
# bands "1,3,7,20" -> hex bitmask (bit N-1 = band N)
bands_to_hex() {
  local bands="$1"
  echo "$bands" | awk '{
    n=split($0,a,","); hex=0
    for(i=1;i<=n;i++){b=a[i]+0; if(b>0) hex+=2^(b-1)}
    printf "%x\n", hex
  }'
}

# ---- Parse query ----
QS="${QUERY_STRING}"
ACTION=$(echo "$QS" | grep -o 'a=[^&]*' | cut -d= -f2)
BANDS=$(echo "$QS" | grep -o 'bands=[^&]*' | cut -d= -f2 | sed 's/%2C/,/g')
TYPE=$(echo "$QS" | grep -o 'type=[^&]*' | cut -d= -f2)
MODE=$(echo "$QS" | grep -o 'mode=[^&]*' | cut -d= -f2- | sed 's/+/ /g;s/%20/ /g;s/%2B/+/g')
MCC_MNC=$(echo "$QS" | grep -o 'mcc_mnc=[^&]*' | cut -d= -f2)
RAT=$(echo "$QS" | grep -o 'rat=[^&]*' | cut -d= -f2)
PCI=$(echo "$QS" | grep -o 'pci=[^&]*' | cut -d= -f2)
EARFCN=$(echo "$QS" | grep -o 'earfcn=[^&]*' | cut -d= -f2)

printf 'Content-type: application/json\r\n\r\n'

# Art arda radyo sifirlamasi modem cipini cokertiyor (assert -> reboot); aralarinda en az 20 sn olsun
case "$ACTION" in
  set_lte|set_nr|set_mode|reset|register|lock_cell|unlock_cell|auto_op)
    LASTF=/tmp/band_cgi.last
    now=$(cut -d. -f1 /proc/uptime)
    last=$(cat "$LASTF" 2>/dev/null); last=${last:-0}
    if [ $((now - last)) -lt 20 ]; then
      printf '{"ok":false,"msg":"Modem yeniden baglaniyor, %s sn sonra tekrar deneyin"}' $((20 - now + last))
      exit 0
    fi
    echo "$now" > "$LASTF"
    ;;
esac

D=/tmp/.devinfo_module_data
g() { grep "^$1:" "$D" 2>/dev/null | head -1 | cut -d: -f2- | tr -d ' \015'; }

case "$ACTION" in

status)
  nt=$(g network_type_str); [ -z "$nt" ] && nt="-"
  b4=$(g CURRENTBAND); [ -n "$b4" ] && b4="B$b4" || b4="-"
  b5=$(g CURRENTBAND_5G); [ -n "$b5" ] && b5="n$b5" || b5=""
  pci=$(g PCI); [ -z "$pci" ] && pci="-"
  # Get network mode from ZLT API
  SID=$(zlogin)
  mdata=$(zcall $(printf '{"cmd":256,"method":"GET","sessionId":"%s"}' "$SID"))
  zmode=$(echo "$mdata" | grep -o '"networkMode":"[^"]*"' | cut -d'"' -f4)
  case "$zmode" in
    1C|F|1F) net_sel="auto_select" ;;
    4|20|40) net_sel="LTE_ONLY" ;;
    C|E)     net_sel="WL_AND_NSA" ;;
    10|1E)   net_sel="NR5G_SA_ONLY" ;;
    2|3)     net_sel="GW_ONLY" ;;
    *)       net_sel="auto_select" ;;
  esac
  printf '{"ok":true,"net_type":"%s","act_band":"%s","nr_band":"%s","lte_pci":"%s","net_sel":"%s"}' \
    "$nt" "$b4" "$b5" "$pci" "$net_sel"
  ;;

set_lte)
  [ -z "$BANDS" ] && printf '{"ok":false,"msg":"Band listesi bos"}' && exit
  HEX=$(bands_to_hex "$BANDS")
  SID=$(zlogin)
  # Get current 5g info to preserve it
  bb=$(printf '{"cmd":161,"method":"GET","sessionId":"%s"}' "$SID")
  bl=${#bb}
  BDATA=$(printf '%s' "$bb" | env -i REQUEST_METHOD=POST CONTENT_TYPE=application/json CONTENT_LENGTH=$bl /tzwww/cgi-bin/http.cgi 2>/dev/null | tail -1)
  lock5=$(echo "$BDATA" | grep -o '"band_5g_mask":"[^"]*"' | cut -d'"' -f4)
  sw5=$(echo "$BDATA" | grep -o '"band_5g_switch":"[^"]*"' | cut -d'"' -f4)
  [ -z "$lock5" ] && lock5=0
  [ -z "$sw5" ] && sw5=0
  setb=$(printf '{"cmd":161,"method":"POST","sessionId":"%s","band4gRadio":"1","band5gRadio":"%s","lock4gBand":"%s","lock5gBand":"%s"}' "$SID" "$sw5" "$HEX" "$lock5")
  RES=$(zcall "$setb")
  if echo "$RES" | grep -q '"success":true'; then
    printf '{"ok":true,"msg":"LTE bantlar kilitledi: %s"}' "$BANDS"
  else
    printf '{"ok":false,"msg":"ZLT API hatasi"}'
  fi
  ;;

set_nr)
  [ -z "$BANDS" ] && printf '{"ok":false,"msg":"Band listesi bos"}' && exit
  HEX=$(bands_to_hex "$BANDS")
  SID=$(zlogin)
  bb=$(printf '{"cmd":161,"method":"GET","sessionId":"%s"}' "$SID")
  bl=${#bb}
  BDATA=$(printf '%s' "$bb" | env -i REQUEST_METHOD=POST CONTENT_TYPE=application/json CONTENT_LENGTH=$bl /tzwww/cgi-bin/http.cgi 2>/dev/null | tail -1)
  lock4=$(echo "$BDATA" | grep -o '"band_4g_mask":"[^"]*"' | cut -d'"' -f4)
  sw4=$(echo "$BDATA" | grep -o '"band_4g_switch":"[^"]*"' | cut -d'"' -f4)
  [ -z "$lock4" ] && lock4=0
  [ -z "$sw4" ] && sw4=0
  setb=$(printf '{"cmd":161,"method":"POST","sessionId":"%s","band4gRadio":"%s","band5gRadio":"1","lock4gBand":"%s","lock5gBand":"%s"}' "$SID" "$sw4" "$lock4" "$HEX")
  RES=$(zcall "$setb")
  if echo "$RES" | grep -q '"success":true'; then
    printf '{"ok":true,"msg":"5G %s bantlar kilitledi: %s"}' "${TYPE:-NR}" "$BANDS"
  else
    printf '{"ok":false,"msg":"ZLT API hatasi"}'
  fi
  ;;

reset)
  SID=$(zlogin)
  # Get all supported bands to use as unlock (switch=0)
  bb=$(printf '{"cmd":161,"method":"GET","sessionId":"%s"}' "$SID")
  bl=${#bb}
  BDATA=$(printf '%s' "$bb" | env -i REQUEST_METHOD=POST CONTENT_TYPE=application/json CONTENT_LENGTH=$bl /tzwww/cgi-bin/http.cgi 2>/dev/null | tail -1)
  all4=$(echo "$BDATA" | grep -o '"all_band_4g":"[^"]*"' | cut -d'"' -f4)
  all5=$(echo "$BDATA" | grep -o '"all_band_5g":"[^"]*"' | cut -d'"' -f4)
  [ -z "$all4" ] && all4=0
  [ -z "$all5" ] && all5=0
  setb=$(printf '{"cmd":161,"method":"POST","sessionId":"%s","band4gRadio":"0","band5gRadio":"0","lock4gBand":"%s","lock5gBand":"%s"}' "$SID" "$all4" "$all5")
  RES=$(zcall "$setb")
  if echo "$RES" | grep -q '"success":true'; then
    printf '{"ok":true,"msg":"Tum bant kilitleri kaldirildi"}'
  else
    printf '{"ok":false,"msg":"ZLT API hatasi"}'
  fi
  ;;

set_mode)
  # Map panel mode values to ZLT networkMode hex values
  case "$MODE" in
    auto_select)  ZMODE="1C" ;;
    GW_ONLY)      ZMODE="2"  ;;
    LTE_ONLY)     ZMODE="4"  ;;
    WL_AND_NSA)   ZMODE="C"  ;;
    NR5G_SA_ONLY) ZMODE="10" ;;
    *)            ZMODE="1C" ;;
  esac
  SID=$(zlogin)
  setm=$(printf '{"cmd":256,"method":"POST","sessionId":"%s","networkMode":"%s"}' "$SID" "$ZMODE")
  RES=$(zcall "$setm")
  if echo "$RES" | grep -q '"success":true\|"message":"0"'; then
    if [ "$ZMODE" = "1C" ]; then
      # Otomatik modda tum LTE/5G band kilitlerini kaldir, modem en iyi bandi kendisi secsin
      BDATA=$(zcall "$(printf '{"cmd":161,"method":"GET","sessionId":"%s"}' "$SID")")
      all4=$(echo "$BDATA" | grep -o '"all_band_4g":"[^"]*"' | cut -d'"' -f4)
      all5=$(echo "$BDATA" | grep -o '"all_band_5g":"[^"]*"' | cut -d'"' -f4)
      if [ -n "$all4" ] && [ -n "$all5" ]; then
        URES=$(zcall "$(printf '{"cmd":161,"method":"POST","sessionId":"%s","band4gRadio":"0","band5gRadio":"0","lock4gBand":"%s","lock5gBand":"%s"}' "$SID" "$all4" "$all5")")
        if echo "$URES" | grep -q '"success":true'; then
          printf '{"ok":true,"msg":"Ag modu otomatik, tum bantlar acik"}'
          exit
        fi
      fi
      printf '{"ok":true,"msg":"Ag modu otomatik (bant kilidi kaldirilamadi)"}'
      exit
    fi
    printf '{"ok":true,"msg":"Ag modu ayarlandi: %s"}' "$MODE"
  else
    printf '{"ok":false,"msg":"Mod ayarlanamadi: %s"}' "$(echo $RES | tr '"' "'")"
  fi
  ;;

scan)
  # Use ZLT SEARCH_PLMN (cmd 116)
  SID=$(zlogin)
  sc=$(printf '{"cmd":116,"method":"POST","sessionId":"%s"}' "$SID")
  sl=${#sc}
  SDATA=$(printf '%s' "$sc" | REQUEST_METHOD=POST CONTENT_TYPE=application/json CONTENT_LENGTH=$sl /tzwww/cgi-bin/http.cgi 2>/dev/null | tail -1)
  if echo "$SDATA" | grep -q '"success":true'; then
    # Parse network list
    NETS=$(echo "$SDATA" | grep -o '"plmn_list":\[[^]]*\]' | head -1)
    printf '{"ok":true,"networks":%s}' "${NETS:-[]}"
  else
    # Fallback: AT+COPS=?
    COPS=$(atcmd 'AT+COPS=?' 2>&1 | grep '+COPS:' | head -1)
    printf '{"ok":false,"msg":"Tarama tamamlanamadi","raw":"%s"}' "$(echo $COPS | tr '"' "'")"
  fi
  ;;

register)
  [ -z "$MCC_MNC" ] && printf '{"ok":false,"msg":"MCC/MNC gerekli"}' && exit
  RES=$(atcmd "AT+COPS=1,2,\"$MCC_MNC\"" 2>&1)
  printf '{"ok":true,"msg":"Ag secildi: %s"}' "$MCC_MNC"
  ;;

auto_op)
  atcmd 'AT+COPS=0' > /dev/null 2>&1
  printf '{"ok":true,"msg":"Sebeke secimi otomatik"}'
  ;;

lock_cell)
  [ -z "$PCI" ] && printf '{"ok":false,"msg":"PCI gerekli"}' && exit
  [ -z "$EARFCN" ] && printf '{"ok":false,"msg":"EARFCN gerekli"}' && exit
  RES=$(atcmd "AT+QNWLOCK=\"common/4g\",2,$EARFCN,$PCI" 2>&1)
  if echo "$RES" | grep -q 'OK'; then
    printf '{"ok":true,"msg":"Hucre kilitledi: PCI=%s EARFCN=%s"}' "$PCI" "$EARFCN"
  else
    printf '{"ok":false,"msg":"Hucre kilidi desteklenmiyor"}'
  fi
  ;;

unlock_cell)
  RES=$(atcmd 'AT+QNWLOCK="common/4g",0' 2>&1)
  if echo "$RES" | grep -q 'OK'; then
    printf '{"ok":true,"msg":"Hucre kilidi kaldirildi"}'
  else
    printf '{"ok":true,"msg":"Hucre kilidi kaldirildi (veya yoktu)"}'
  fi
  ;;

*)
  printf '{"ok":false,"msg":"Bilinmeyen action: %s"}' "$ACTION"
  ;;
esac
