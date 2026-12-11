package modem

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

const maxBandNumber = 256

// BandsToHex converts a comma-separated list of band numbers (e.g. "1,3,7,20" or "78")
// into a lowercase hexadecimal bitmask where bit (N-1) corresponds to band N.
// Uses math/big so NR bands above 53 (such as n78 -> bit 77) retain full exact precision.
func BandsToHex(bands string) (string, error) {
	bands = strings.TrimSpace(bands)
	if bands == "" {
		return "", errors.New("Band listesi bos")
	}

	mask := new(big.Int)
	count := 0
	for _, part := range strings.Split(bands, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if !isASCIIAllDigits(p) {
			return "", fmt.Errorf("Gecersiz band: %s", p)
		}
		b, err := strconv.Atoi(p)
		if err != nil || b <= 0 || b > maxBandNumber {
			return "", fmt.Errorf("Gecersiz band: %s", p)
		}
		mask.SetBit(mask, b-1, 1)
		count++
	}
	if count == 0 {
		return "", errors.New("Band listesi bos")
	}
	return mask.Text(16), nil
}

type zltBandInfo struct {
	Band4GMask   flexString `json:"band_4g_mask"`
	Band4GSwitch flexString `json:"band_4g_switch"`
	Band5GMask   flexString `json:"band_5g_mask"`
	Band5GSwitch flexString `json:"band_5g_switch"`
	AllBand4G    flexString `json:"all_band_4g"`
	AllBand5G    flexString `json:"all_band_5g"`
}

type zltBandSetReq struct {
	Cmd         int    `json:"cmd"`
	Method      string `json:"method"`
	SessionID   string `json:"sessionId"`
	Band4GRadio string `json:"band4gRadio"`
	Band5GRadio string `json:"band5gRadio"`
	Lock4GBand  string `json:"lock4gBand"`
	Lock5GBand  string `json:"lock5gBand"`
}

type zltActionResp struct {
	Success bool       `json:"success"`
	Message flexString `json:"message"`
}

func (s *Service) getBandInfo(ctx context.Context, sid string) (zltBandInfo, error) {
	req := struct {
		Cmd       int    `json:"cmd"`
		Method    string `json:"method"`
		SessionID string `json:"sessionId"`
	}{
		Cmd:       161,
		Method:    "GET",
		SessionID: sid,
	}
	raw, err := s.zlt.Call(ctx, req)
	if err != nil {
		return zltBandInfo{}, err
	}
	var info zltBandInfo
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &info)
	}
	return info, nil
}

func defaultZero(v flexString) string {
	s := strings.TrimSpace(string(v))
	if s == "" {
		return "0"
	}
	return s
}

// SetLTE locks the specified comma-separated LTE bands via ZLT cmd 161 GET+POST
// while preserving the existing 5G band lock configuration.
func (s *Service) SetLTE(ctx context.Context, bands string) (string, error) {
	bands = strings.TrimSpace(bands)
	if bands == "" {
		return "", errors.New("Band listesi bos")
	}
	hexMask, err := BandsToHex(bands)
	if err != nil {
		return "", err
	}
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	sid, err := s.zlt.Login(ctx)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	info, err := s.getBandInfo(ctx, sid)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}

	req := zltBandSetReq{
		Cmd:         161,
		Method:      "POST",
		SessionID:   sid,
		Band4GRadio: "1",
		Band5GRadio: defaultZero(info.Band5GSwitch),
		Lock4GBand:  hexMask,
		Lock5GBand:  defaultZero(info.Band5GMask),
	}
	raw, err := s.zlt.Call(ctx, req)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	var resp zltActionResp
	if err := json.Unmarshal(raw, &resp); err != nil || !resp.Success {
		return "", errors.New("ZLT API hatasi")
	}
	return fmt.Sprintf("LTE bantlar kilitledi: %s", bands), nil
}

// SetNR locks the specified comma-separated 5G NR bands (NSA or SA) via ZLT cmd 161
// GET+POST while preserving the existing 4G LTE band lock configuration.
func (s *Service) SetNR(ctx context.Context, nrType, bands string) (string, error) {
	bands = strings.TrimSpace(bands)
	if bands == "" {
		return "", errors.New("Band listesi bos")
	}
	hexMask, err := BandsToHex(bands)
	if err != nil {
		return "", err
	}
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	sid, err := s.zlt.Login(ctx)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	info, err := s.getBandInfo(ctx, sid)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}

	req := zltBandSetReq{
		Cmd:         161,
		Method:      "POST",
		SessionID:   sid,
		Band4GRadio: defaultZero(info.Band4GSwitch),
		Band5GRadio: "1",
		Lock4GBand:  defaultZero(info.Band4GMask),
		Lock5GBand:  hexMask,
	}
	raw, err := s.zlt.Call(ctx, req)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	var resp zltActionResp
	if err := json.Unmarshal(raw, &resp); err != nil || !resp.Success {
		return "", errors.New("ZLT API hatasi")
	}
	nrType = strings.TrimSpace(nrType)
	if nrType == "" {
		nrType = "NR"
	}
	return fmt.Sprintf("5G %s bantlar kilitledi: %s", nrType, bands), nil
}

// ResetAllBands disables both 4G and 5G band locks using the modem's full
// supported band masks (all_band_4g, all_band_5g) via ZLT cmd 161 GET+POST.
func (s *Service) ResetAllBands(ctx context.Context) (string, error) {
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	sid, err := s.zlt.Login(ctx)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	info, err := s.getBandInfo(ctx, sid)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}

	req := zltBandSetReq{
		Cmd:         161,
		Method:      "POST",
		SessionID:   sid,
		Band4GRadio: "0",
		Band5GRadio: "0",
		Lock4GBand:  defaultZero(info.AllBand4G),
		Lock5GBand:  defaultZero(info.AllBand5G),
	}
	raw, err := s.zlt.Call(ctx, req)
	if err != nil {
		return "", errors.New("ZLT API hatasi")
	}
	var resp zltActionResp
	if err := json.Unmarshal(raw, &resp); err != nil || !resp.Success {
		return "", errors.New("ZLT API hatasi")
	}
	return "Tum bant kilitleri kaldirildi", nil
}
