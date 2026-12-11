package telemetry

import (
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// SignalMetrics holds parsed ZLT X28 cellular radio metrics from /tmp/.devinfo_module_data.
// JSON tags match legacy /stats.cgi and index.html expectations 100%.
type SignalMetrics struct {
	Operator string  `json:"operator"`
	NetType  string  `json:"net_type"`
	RSRP     float64 `json:"rsrp"`
	SINR     float64 `json:"sinr"`
	RSRQ     float64 `json:"rsrq"`
	PLMN     string  `json:"plmn"`
	MCC      string  `json:"mcc"`
	MNC      string  `json:"mnc"`
	Band4G   string  `json:"band_4g"`
	Band5G   string  `json:"band_5g"`
	BW5      string  `json:"bw5"`
	BW4      string  `json:"bw4"`
	BW5Total float64 `json:"bw5_total"`
	NRCA     int     `json:"nr_ca"`
	LTECA    int     `json:"lte_ca"`
	NRRank   int     `json:"nr_rank"`
	LTERank  int     `json:"lte_rank"`
	PCI5     string  `json:"pci5"`
	PCI4     string  `json:"pci4"`
	Module   string  `json:"module"`
	DLMCS    string  `json:"dl_mcs"`
	ULMCS    string  `json:"ul_mcs"`
	DayDLMB  float64 `json:"day_dl_mb"`
	DayULMB  float64 `json:"day_ul_mb"`
	MonDLMB  float64 `json:"mon_dl_mb"`
	MonULMB  float64 `json:"mon_ul_mb"`
}

// ReadSignal reads devInfoPath (defaulting to /tmp/.devinfo_module_data) and
// parses it into SignalMetrics. Missing or unreadable files safely return defaults.
func ReadSignal(devInfoPath string) SignalMetrics {
	d, _ := platform.ReadDevInfo(devInfoPath)
	return ParseSignal(d)
}

// ParseSignal converts a parsed devinfo key-value map into SignalMetrics,
// mirroring legacy getsig.sh and src/x28panel/main.go 100%.
func ParseSignal(d map[string]string) SignalMetrics {
	plmn := d["PLMN"]
	if plmn == "" || plmn == "?" {
		if ncgi := d["NCGI"]; ncgi != "" {
			if len(ncgi) > 5 {
				ncgi = ncgi[:5]
			}
			plmn = ncgi
		}
	}

	pp := firstNonEmpty(plmn, "?????")
	mcc, mnc := pp, ""
	if len(pp) > 3 {
		mcc, mnc = pp[:3], pp[3:]
		if len(mnc) > 2 {
			mnc = mnc[:2]
		}
	}

	var op string
	switch plmn {
	case "28601":
		op = "Turkcell"
	case "28602":
		op = "Vodafone TR"
	case "28603":
		op = "TurkTelekom"
	default:
		op = firstNonEmpty(plmn, "-")
	}

	b4 := d["CURRENTBAND"]
	b5 := d["CURRENTBAND_5G"]
	bw5 := d["bandwidth_5G"]
	bw4 := d["bandwidth"]

	return SignalMetrics{
		Operator: firstNonEmpty(op, "?"),
		NetType:  firstNonEmpty(d["network_type_str"], "-"),
		RSRP:     parseFloatOr(firstNonEmpty(d["RSRP_5G"], d["RSRP"]), -999),
		SINR:     parseFloatOr(firstNonEmpty(d["SINR_5G"], d["SINR"]), 0),
		RSRQ:     parseFloatOr(firstNonEmpty(d["RSRQ_5G"], d["RSRQ"]), -999),
		PLMN:     plmn,
		MCC:      firstNonEmpty(mcc, "?"),
		MNC:      firstNonEmpty(mnc, "?"),
		Band4G:   b4,
		Band5G:   b5,
		BW5:      bw5,
		BW4:      bw4,
		BW5Total: plusSum(bw5),
		NRCA:     plusCount(b5),
		LTECA:    plusCount(b4),
		NRRank:   parseIntOr(d["nr_rank"], 0),
		LTERank:  parseIntOr(d["lte_rank"], 0),
		PCI5:     d["PCI_5G"],
		PCI4:     d["PCI"],
		Module:   d["module_type"],
		DLMCS:    firstNonEmpty(d["DL_MCS_5G"], d["DL_MCS"]),
		ULMCS:    firstNonEmpty(d["UL_MCS_5G"], d["UL_MCS"]),
		DayDLMB:  parseFloatOr(d["download_flow"], 0),
		DayULMB:  parseFloatOr(d["upload_flow"], 0),
		MonDLMB:  parseFloatOr(d["mon_download_flow"], 0),
		MonULMB:  parseFloatOr(d["mon_only_upload_flow"], 0),
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func parseFloatOr(s string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return def
	}
	return v
}

func parseIntOr(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int(f)
	}
	return def
}

func plusCount(s string) int {
	if s == "" {
		return 0
	}
	return len(strings.Split(s, "+"))
}

func plusSum(s string) float64 {
	if s == "" {
		return 0
	}
	var total float64
	for _, part := range strings.Split(s, "+") {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err == nil {
			total += v
		}
	}
	return total
}
