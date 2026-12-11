package modem

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// Status represents the response payload for `/band.cgi?a=status`.
type Status struct {
	OK      bool   `json:"ok"`
	NetType string `json:"net_type"`
	ActBand string `json:"act_band"`
	NRBand  string `json:"nr_band"`
	LTEPCI  string `json:"lte_pci"`
	NetSel  string `json:"net_sel"`
}

// MapZLTModeToPanel converts a ZLT firmware hex networkMode value into the
// panel radio button value expected by index.html.
func MapZLTModeToPanel(zmode string) string {
	switch strings.ToUpper(strings.TrimSpace(zmode)) {
	case "1C", "F", "1F":
		return "auto_select"
	case "4", "20", "40":
		return "LTE_ONLY"
	case "C", "E":
		return "WL_AND_NSA"
	case "10", "1E":
		return "NR5G_SA_ONLY"
	case "2", "3":
		return "GW_ONLY"
	default:
		return "auto_select"
	}
}

// MapPanelModeToZLT converts a panel network mode name into the ZLT cmd 256 hex value.
func MapPanelModeToZLT(mode string) string {
	switch strings.TrimSpace(mode) {
	case "auto_select":
		return "1C"
	case "GW_ONLY":
		return "2"
	case "LTE_ONLY":
		return "4"
	case "WL_AND_NSA":
		return "C"
	case "NR5G_SA_ONLY":
		return "10"
	default:
		return "1C"
	}
}

// GetStatus combines cellular telemetry from /tmp/.devinfo_module_data with
// the active network mode from ZLT cmd 256 GET.
func (s *Service) GetStatus(ctx context.Context) (Status, error) {
	d, _ := platform.ReadDevInfo(s.paths.DevInfoFile)

	nt := d["network_type_str"]
	if nt == "" {
		nt = "-"
	}
	b4 := "-"
	if cur4 := d["CURRENTBAND"]; cur4 != "" {
		b4 = "B" + cur4
	}
	b5 := ""
	if cur5 := d["CURRENTBAND_5G"]; cur5 != "" {
		b5 = "n" + cur5
	}
	pci := d["PCI"]
	if pci == "" {
		pci = "-"
	}

	var zmode string
	if sid, err := s.zlt.Login(ctx); err == nil {
		req := struct {
			Cmd       int    `json:"cmd"`
			Method    string `json:"method"`
			SessionID string `json:"sessionId"`
		}{
			Cmd:       256,
			Method:    "GET",
			SessionID: sid,
		}
		if raw, err := s.zlt.Call(ctx, req); err == nil {
			var mresp struct {
				NetworkMode flexString `json:"networkMode"`
			}
			if json.Unmarshal(raw, &mresp) == nil {
				zmode = string(mresp.NetworkMode)
			}
		}
	}

	return Status{
		OK:      true,
		NetType: nt,
		ActBand: b4,
		NRBand:  b5,
		LTEPCI:  pci,
		NetSel:  MapZLTModeToPanel(zmode),
	}, nil
}

// SetMode changes the modem's preferred network mode via ZLT cmd 256 POST.
// When switching to auto_select (1C), it also clears all 4G/5G band locks via
// cmd 161 GET+POST so the modem can freely select the best available band.
func (s *Service) SetMode(ctx context.Context, mode string) (string, error) {
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	zmode := MapPanelModeToZLT(mode)
	sid, err := s.zlt.Login(ctx)
	if err != nil {
		return "", fmt.Errorf("Mod ayarlanamadi: %s", err.Error())
	}

	req := struct {
		Cmd         int    `json:"cmd"`
		Method      string `json:"method"`
		SessionID   string `json:"sessionId"`
		NetworkMode string `json:"networkMode"`
	}{
		Cmd:         256,
		Method:      "POST",
		SessionID:   sid,
		NetworkMode: zmode,
	}

	raw, err := s.zlt.Call(ctx, req)
	if err != nil {
		return "", fmt.Errorf("Mod ayarlanamadi: %s", strings.ReplaceAll(string(raw), `"`, `'`))
	}

	var resp zltActionResp
	_ = json.Unmarshal(raw, &resp)
	if !resp.Success && string(resp.Message) != "0" {
		return "", fmt.Errorf("Mod ayarlanamadi: %s", strings.ReplaceAll(string(raw), `"`, `'`))
	}

	if zmode == "1C" {
		info, err := s.getBandInfo(ctx, sid)
		all4 := strings.TrimSpace(string(info.AllBand4G))
		all5 := strings.TrimSpace(string(info.AllBand5G))
		if err == nil && all4 != "" && all5 != "" {
			unlockReq := zltBandSetReq{
				Cmd:         161,
				Method:      "POST",
				SessionID:   sid,
				Band4GRadio: "0",
				Band5GRadio: "0",
				Lock4GBand:  all4,
				Lock5GBand:  all5,
			}
			if uRaw, uErr := s.zlt.Call(ctx, unlockReq); uErr == nil {
				var uResp zltActionResp
				if json.Unmarshal(uRaw, &uResp) == nil && uResp.Success {
					return "Ag modu otomatik, tum bantlar acik", nil
				}
			}
		}
		return "Ag modu otomatik (bant kilidi kaldirilamadi)", nil
	}

	return fmt.Sprintf("Ag modu ayarlandi: %s", mode), nil
}
