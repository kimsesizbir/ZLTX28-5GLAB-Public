package geo

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrUnknownGeoType is returned when the requested geo type is not in the whitelist.
	ErrUnknownGeoType = errors.New("Bilinmeyen geo tipi")
	// ErrDownloadFailed is returned when downloading or verifying a geo file fails.
	ErrDownloadFailed = errors.New("Indirme basarisiz")
)

// Update downloads geoip.dat or geosite.dat atomically into m.Dir and returns the
// file size formatted in MB ("%.1f"). Empty geoType defaults to "geoip".
func (m *Manager) Update(ctx context.Context, geoType string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	geoType = strings.TrimSpace(strings.ToLower(geoType))
	if geoType == "" {
		geoType = "geoip"
	}
	if !IsValidType(geoType) {
		return "", ErrUnknownGeoType
	}

	url := strings.TrimRight(m.baseURL(), "/") + "/" + geoType + ".dat"
	resp, err := m.fetchWithTLSFallback(ctx, url)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: HTTP %d", ErrDownloadFailed, resp.StatusCode)
	}

	if err := os.MkdirAll(m.Dir, 0o755); err != nil {
		return "", fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	finalPath := filepath.Join(m.Dir, geoType+".dat")
	tmpPath := finalPath + ".tmp"

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	written, copyErr := io.Copy(f, resp.Body)
	syncErr := f.Sync()
	closeErr := f.Close()

	if copyErr != nil || syncErr != nil || closeErr != nil || written <= 0 {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return "", fmt.Errorf("%w: %v", ErrDownloadFailed, copyErr)
		}
		if syncErr != nil {
			return "", fmt.Errorf("%w: %v", ErrDownloadFailed, syncErr)
		}
		if closeErr != nil {
			return "", fmt.Errorf("%w: %v", ErrDownloadFailed, closeErr)
		}
		return "", fmt.Errorf("%w: empty response", ErrDownloadFailed)
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("%w: %v", ErrDownloadFailed, err)
	}

	sizeMB := fmt.Sprintf("%.1f", float64(written)/(1024*1024))
	return sizeMB, nil
}

func (m *Manager) fetchWithTLSFallback(ctx context.Context, url string) (*http.Response, error) {
	client := m.Client
	if client == nil {
		client = &http.Client{Timeout: m.timeout()}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "x28panel/1.0")

	resp, err := client.Do(req)
	if err == nil {
		return resp, nil
	}
	if !isCAError(err) {
		return nil, err
	}

	m.logf("WARNING: geo update TLS verification failed (%v); retrying with InsecureSkipVerify (OpenWrt CA fallback)", err)

	insecureTransport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // explicit OpenWrt missing-CA fallback
	}
	if base, ok := client.Transport.(*http.Transport); ok && base != nil {
		cloned := base.Clone()
		if cloned.TLSClientConfig == nil {
			cloned.TLSClientConfig = &tls.Config{}
		}
		cloned.TLSClientConfig.InsecureSkipVerify = true
		insecureTransport = cloned
	}

	fallbackClient := &http.Client{
		Timeout:   m.timeout(),
		Transport: insecureTransport,
	}
	req2, err2 := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err2 != nil {
		return nil, err2
	}
	req2.Header.Set("User-Agent", "x28panel/1.0")
	return fallbackClient.Do(req2)
}

func isCAError(err error) bool {
	if err == nil {
		return false
	}
	var unknownAuth x509.UnknownAuthorityError
	if errors.As(err, &unknownAuth) {
		return true
	}
	var sysRoots x509.SystemRootsError
	if errors.As(err, &sysRoots) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "certificate signed by unknown authority") ||
		strings.Contains(msg, "x509: failed to load system roots")
}
