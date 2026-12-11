#!/bin/sh
# getsig.sh - ZLT X28
D=/tmp/.devinfo_module_data
g() { grep "^$1:" "$D" 2>/dev/null | head -1 | cut -d: -f2- | tr -d ' \015'; }

plmn=$(g PLMN)
if [ -z "$plmn" ] || [ "$plmn" = "?" ]; then
    ncgi=$(g NCGI); [ -n "$ncgi" ] && plmn=$(printf '%s' "$ncgi" | cut -c1-5)
fi
mcc=$(printf '%s' "${plmn:-?????}" | cut -c1-3)
mnc=$(printf '%s' "${plmn:-?????}" | cut -c4-5)
case "$plmn" in
  28601) op="Turkcell" ;;
  28602) op="Vodafone TR" ;;
  28603) op="TurkTelekom" ;;
  *) op="${plmn:--}" ;;
esac

nt=$(g network_type_str); [ -z "$nt" ] && nt="-"
b4=$(g CURRENTBAND); b5=$(g CURRENTBAND_5G)
pci5=$(g PCI_5G); pci4=$(g PCI)
module=$(g module_type)
rsrp=$(g RSRP_5G); [ -z "$rsrp" ] && rsrp=$(g RSRP)
rsrq=$(g RSRQ_5G); [ -z "$rsrq" ] && rsrq=$(g RSRQ)
sinr=$(g SINR_5G); [ -z "$sinr" ] && sinr=$(g SINR)
[ -z "$rsrp" ] && rsrp=-999; [ -z "$rsrq" ] && rsrq=-999; [ -z "$sinr" ] && sinr=0
bw5=$(g bandwidth_5G); bw4=$(g bandwidth)
nr_rank=$(g nr_rank); [ -z "$nr_rank" ] && nr_rank=0
lte_rank=$(g lte_rank); [ -z "$lte_rank" ] && lte_rank=0
dl_mcs=$(g DL_MCS_5G); [ -z "$dl_mcs" ] && dl_mcs=$(g DL_MCS)
ul_mcs=$(g UL_MCS_5G); [ -z "$ul_mcs" ] && ul_mcs=$(g UL_MCS)
nr_ca=0; [ -n "$b5" ] && nr_ca=$(echo "$b5" | awk -F'+' '{print NF}')
lte_ca=0; [ -n "$b4" ] && lte_ca=$(echo "$b4" | awk -F'+' '{print NF}')
bw5_total=0; [ -n "$bw5" ] && bw5_total=$(echo "$bw5" | awk -F'+' '{s=0;for(i=1;i<=NF;i++)s+=$i;print s}')
dd=$(g download_flow); du=$(g upload_flow)
md=$(g mon_download_flow); mu=$(g mon_only_upload_flow)
[ -z "$du" ] && du=0

printf 'net_type="%s"\noperator="%s"\nmcc_mnc="%s"\nmcc="%s"\nmnc="%s"\nrsrp="%s"\nrsrq="%s"\nsinr="%s"\nband_4g="%s"\nband_5g="%s"\nbw5="%s"\nbw5_total="%s"\nnr_ca="%s"\nlte_ca="%s"\nnr_rank="%s"\nlte_rank="%s"\npci5="%s"\npci4="%s"\nmodule="%s"\ndl_mcs="%s"\nul_mcs="%s"\nday_dl="%s"\nday_ul="%s"\nmon_dl="%s"\nmon_ul="%s"\n' \
  "$nt" "$op" "$plmn" "$mcc" "$mnc" "$rsrp" "$rsrq" "$sinr" "$b4" "$b5" \
  "${bw5:-}" "${bw5_total:-0}" "${nr_ca:-0}" "${lte_ca:-0}" \
  "${nr_rank:-0}" "${lte_rank:-0}" "${pci5:-}" "${pci4:-}" "${module:-}" \
  "${dl_mcs:-}" "${ul_mcs:-}" "${dd:-0}" "${du:-0}" "${md:-0}" "${mu:-0}"
