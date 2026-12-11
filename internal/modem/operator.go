package modem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Network represents a single mobile network operator discovered during PLMN scanning.
type Network struct {
	Name   string `json:"name"`
	MCCMNC string `json:"mcc_mnc"`
	RAT    string `json:"rat"`
}

// ScanResult is the JSON response payload for `/band.cgi?a=scan`.
type ScanResult struct {
	OK       bool      `json:"ok"`
	Networks []Network `json:"networks,omitempty"`
	Msg      string    `json:"msg,omitempty"`
	Raw      string    `json:"raw,omitempty"`
}

type zltPLMNEntry struct {
	Name         string     `json:"name"`
	OperatorName string     `json:"operator_name"`
	MCCMNC       string     `json:"mcc_mnc"`
	PLMN         string     `json:"plmn"`
	RAT          flexString `json:"rat"`
	Act          flexString `json:"act"`
}

type zltScanResp struct {
	Success  bool           `json:"success"`
	PLMNList []zltPLMNEntry `json:"plmn_list"`
}

// copsTupleRE matches AT+COPS=? operator tuples like (2,"Turkcell","TCELL","28601",7)
var copsTupleRE = regexp.MustCompile(`\(\d+,"([^"]*)","([^"]*)","([^"]*)",(\d+)\)`)

// ScanNetworks scans visible mobile networks via ZLT SEARCH_PLMN (cmd 116 POST),
// decoding `plmn_list` cleanly into []Network (fixing legacy band.cgi's malformed
// JSON splice). Falls back to `AT+COPS=?` if ZLT scan fails.
func (s *Service) ScanNetworks(ctx context.Context) (ScanResult, error) {
	if sid, err := s.zlt.Login(ctx); err == nil {
		req := struct {
			Cmd       int    `json:"cmd"`
			Method    string `json:"method"`
			SessionID string `json:"sessionId"`
		}{
			Cmd:       116,
			Method:    "POST",
			SessionID: sid,
		}
		if raw, err := s.zlt.Call(ctx, req); err == nil {
			var resp zltScanResp
			if json.Unmarshal(raw, &resp) == nil && resp.Success {
				nets := make([]Network, 0, len(resp.PLMNList))
				for _, item := range resp.PLMNList {
					name := item.Name
					if name == "" {
						name = item.OperatorName
					}
					mccmnc := item.MCCMNC
					if mccmnc == "" {
						mccmnc = item.PLMN
					}
					rat := string(item.RAT)
					if rat == "" {
						rat = mapCOPSAct(string(item.Act))
					}
					nets = append(nets, Network{
						Name:   name,
						MCCMNC: mccmnc,
						RAT:    rat,
					})
				}
				return ScanResult{OK: true, Networks: nets}, nil
			}
		}
	}

	// Fallback: AT+COPS=?
	out, _ := s.at.Exec(ctx, "AT+COPS=?")
	copsLine := extractCOPSLine(out)
	if parsed := parseCOPSTuples(copsLine); len(parsed) > 0 {
		return ScanResult{
			OK:       true,
			Networks: parsed,
			Raw:      strings.ReplaceAll(copsLine, `"`, `'`),
		}, nil
	}
	return ScanResult{
		OK:  false,
		Msg: "Tarama tamamlanamadi",
		Raw: strings.ReplaceAll(copsLine, `"`, `'`),
	}, nil
}

// RegisterOperator manually registers the modem onto the validated numeric PLMN
// (e.g. "28601") via AT+COPS=1,2,"<mccMnc>".
func (s *Service) RegisterOperator(ctx context.Context, mccMnc string) (string, error) {
	mccMnc = strings.TrimSpace(mccMnc)
	if mccMnc == "" {
		return "", errors.New("MCC/MNC gerekli")
	}
	if err := ValidateMCCMNC(mccMnc); err != nil {
		return "", err
	}
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}
	out, err := s.at.Exec(ctx, fmt.Sprintf(`AT+COPS=1,2,"%s"`, mccMnc))
	if err != nil && out == "" {
		return "", fmt.Errorf("Ag secilemedi: %w", err)
	}
	return fmt.Sprintf("Ag secildi: %s", mccMnc), nil
}

// AutoOperator switches operator selection back to automatic via AT+COPS=0.
func (s *Service) AutoOperator(ctx context.Context) (string, error) {
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}
	_, _ = s.at.Exec(ctx, "AT+COPS=0")
	return "Sebeke secimi otomatik", nil
}

func extractCOPSLine(out string) string {
	for _, ln := range strings.Split(out, "\n") {
		if strings.Contains(ln, "+COPS:") {
			return strings.TrimSpace(ln)
		}
	}
	return ""
}

func parseCOPSTuples(copsLine string) []Network {
	matches := copsTupleRE.FindAllStringSubmatch(copsLine, -1)
	if len(matches) == 0 {
		return nil
	}
	nets := make([]Network, 0, len(matches))
	for _, m := range matches {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		if name == "" {
			name = m[3]
		}
		nets = append(nets, Network{
			Name:   name,
			MCCMNC: m[3],
			RAT:    mapCOPSAct(m[4]),
		})
	}
	return nets
}

func mapCOPSAct(act string) string {
	switch strings.TrimSpace(act) {
	case "0", "1", "3":
		return "2G"
	case "2", "4", "5", "6":
		return "3G"
	case "7":
		return "4G"
	case "11", "12", "13":
		return "5G"
	default:
		return strings.TrimSpace(act)
	}
}
