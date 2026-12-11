// Package license implements strict ONLINE license verification against
// the Cloudflare-hosted license server (https://license.ddgn.shop).
//
// There is deliberately no offline mode: every panel startup must activate
// (first time) or refresh (subsequent starts) over HTTPS, and a periodic
// refresh runs while the panel is up. Any failure - invalid key, server
// error, or no connectivity - leaves the manager unlicensed, in which
// state the panel serves only the license entry page and nothing else
// (no Xray, no API, no daemon workers) runs.
//
// Endpoints (see https://license.ddgn.shop):
//   POST /activate  {key, install_id, hwid, version, os} -> {ok, token?}
//   POST /refresh   {key?, token?, install_id, hwid, version, os} -> {ok, token?}
package license

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// DefaultBaseURL is the production license server.
const DefaultBaseURL = "https://license.ddgn.shop"

// RefreshInterval is how often a running panel re-verifies its license.
const RefreshInterval = time.Hour

// ProductID is this panel's license product (license.ddgn.shop).
const ProductID = "a8d2408ec596f6b2"

// ProductSlug is the human-readable product identifier.
const ProductSlug = "zlt-x28-5glab"

// defaultPublicKeyB64 is the active Ed25519 signing public key (raw
// 32-byte key, base64url) for ProductID, fetched from the license
// server's signing_keys table. It is a *public* key - safe to embed.
// Rotation is handled by rebuilding with -ldflags -X ...LicensePublicKeys.
const defaultPublicKeyB64 = "Ca2dUFiLFLTEHR6zIz8wBCY1NwAiqym2Z-9NApljcaE"

// LicensePublicKeys optionally overrides the embedded key ring at build
// time via -ldflags "-X github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license.LicensePublicKeys=<kid>:<b64>[,<kid>:<b64>...]".
// Empty means the built-in default key above. There is intentionally
// no runtime/env/flag switch to disable signature verification.
var LicensePublicKeys string

func (m *Manager) publicKeys() []ed25519.PublicKey {
	raw := strings.TrimSpace(LicensePublicKeys)
	if raw == "" {
		raw = defaultPublicKeyB64
	}
	var keys []ed25519.PublicKey
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if i := strings.Index(entry, ":"); i > 0 {
			entry = entry[i+1:]
		}
		keyBytes, err := base64.RawURLEncoding.DecodeString(entry)
		if err != nil {
			keyBytes, err = base64.URLEncoding.DecodeString(entry)
			if err != nil {
				continue
			}
		}
		if len(keyBytes) == ed25519.PublicKeySize {
			keys = append(keys, ed25519.PublicKey(keyBytes))
		}
	}
	return keys
}

func b64decode(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// verifyToken verifies an ffd1.<payload>.<ed25519_sig> token against the
// embedded key ring and checks binding/expiry claims when present.
func verifyToken(token, installID string, keys []ed25519.PublicKey) error {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "ffd1" {
		return errors.New("gecersiz token formati")
	}
	payload, err := b64decode(parts[1])
	if err != nil {
		return errors.New("gecersiz token payload")
	}
	sig, err := b64decode(parts[2])
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("gecersiz token imzasi")
	}
	candidates := [][]byte{
		[]byte(parts[0] + "." + parts[1]),
		[]byte(parts[1]),
		payload,
	}
	signed := false
	for _, pub := range keys {
		for _, msg := range candidates {
			if ed25519.Verify(pub, msg, sig) {
				signed = true
				break
			}
		}
		if signed {
			break
		}
	}
	if !signed {
		return errors.New("token imzasi dogrulanamadi")
	}
	// Binding/expiry claims (best-effort: only enforce claims that exist).
	var claims map[string]any
	if json.Unmarshal(payload, &claims) != nil {
		return nil
	}
	for _, k := range []string{"exp", "expires_at", "expire", "valid_until"} {
		if v, ok := claims[k].(float64); ok && v > 0 {
			if time.Now().Unix() > int64(v) {
				return errors.New("token suresi doldu")
			}
			break
		}
	}
	for _, k := range []string{"install_id", "installId", "device_id"} {
		if v, ok := claims[k].(string); ok && v != "" && v != installID {
			return errors.New("token bu cihaza ait degil")
		}
	}
	for _, k := range []string{"product_id", "product", "slug"} {
		if v, ok := claims[k].(string); ok && v != "" && v != ProductID && v != ProductSlug {
			return errors.New("token bu urune ait degil")
		}
	}
	return nil
}

// extractToken finds an ffd1.* token anywhere in a JSON response body.
func extractToken(data []byte) string {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return ""
	}
	var walk func(x any) string
	walk = func(x any) string {
		switch t := x.(type) {
		case string:
			if strings.HasPrefix(t, "ffd1.") {
				return t
			}
		case []any:
			for _, e := range t {
				if s := walk(e); s != "" {
					return s
				}
			}
		case map[string]any:
			for _, e := range t {
				if s := walk(e); s != "" {
					return s
				}
			}
		}
		return ""
	}
	return walk(v)
}

// ErrNoKey is returned when no license key has been entered yet.
var ErrNoKey = errors.New("lisans anahtari girilmedi")

// Client is a minimal online client for the license server.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Version string
}

// NewClient returns a Client for the production server.
func NewClient(version string) *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 15 * time.Second},
		Version: version,
	}
}

type activateRequest struct {
	Key       string `json:"key"`
	InstallID string `json:"install_id"`
	HWID      string `json:"hwid"`
	Version   string `json:"version"`
	OS        string `json:"os"`
}

type refreshRequest struct {
	Key       string `json:"key,omitempty"`
	Token     string `json:"token,omitempty"`
	InstallID string `json:"install_id"`
	HWID      string `json:"hwid"`
	Version   string `json:"version"`
	OS        string `json:"os"`
}

type serverResponse struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error"`
	Token       string `json:"token"`
	AccessToken string `json:"access_token"`
}

func (r *serverResponse) token() string {
	if r.Token != "" {
		return r.Token
	}
	return r.AccessToken
}

// state is persisted in LicenseStateFile (0600).
type state struct {
	InstallID string `json:"install_id"`
	Token     string `json:"token,omitempty"`
	Activated bool   `json:"activated"`
}

// Status is a key/token-free snapshot for UI and CLI output.
type Status struct {
	Licensed   bool      `json:"licensed"`
	HasKey     bool      `json:"has_key"`
	Activated  bool      `json:"activated"`
	InstallID  string    `json:"install_id,omitempty"`
	HWID       string    `json:"hwid,omitempty"`
	Version    string    `json:"version,omitempty"`
	Server     string    `json:"server,omitempty"`
	LastCheck  time.Time `json:"last_check,omitempty"`
	Error      string    `json:"error,omitempty"`
	Key        string    `json:"-"`
}

// Manager owns license persistence and the current validity state.
type Manager struct {
	paths  config.Paths
	client *Client

	mu        sync.Mutex
	valid     bool
	lastErr   string
	lastCheck time.Time
}

// NewManager creates a Manager with the production client.
func NewManager(paths config.Paths, version string) *Manager {
	return &Manager{paths: paths, client: NewClient(version)}
}

// Client exposes the underlying client (tests override BaseURL).
func (m *Manager) Client() *Client { return m.client }

// --- persistence helpers ---

func (m *Manager) loadState() state {
	data, err := os.ReadFile(m.paths.LicenseStateFile)
	if err != nil {
		return state{}
	}
	var st state
	if json.Unmarshal(data, &st) != nil {
		return state{}
	}
	return st
}

func (m *Manager) saveState(st state) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.paths.LicenseStateFile), 0o755); err != nil {
		return err
	}
	if err := config.AtomicFileWrite(m.paths.LicenseStateFile, data, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(m.paths.LicenseStateFile, 0o600)
	return nil
}

// InstallID returns the stable per-install identifier, generating and
// persisting one on first use. It never changes for a given paths set.
func (m *Manager) InstallID() (string, error) {
	if id := strings.TrimSpace(m.loadState().InstallID); id != "" {
		return id, nil
	}
	if data, err := os.ReadFile(m.paths.InstallIDFile); err == nil {
		if id := strings.TrimSpace(string(data)); id != "" {
			st := m.loadState()
			st.InstallID = id
			_ = m.saveState(st)
			return id, nil
		}
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(m.paths.InstallIDFile), 0o755); err != nil {
		return "", err
	}
	if err := config.AtomicFileWrite(m.paths.InstallIDFile, []byte(id+"\n"), 0o600); err != nil {
		return "", err
	}
	st := m.loadState()
	st.InstallID = id
	if err := m.saveState(st); err != nil {
		return "", err
	}
	return id, nil
}

// HWID derives a stable hardware identifier (SHA-256 of the LAN bridge
// MAC, falling back to eth0 MAC, then to the install ID).
func (m *Manager) HWID() string {
	for _, iface := range []string{"br0", "eth0"} {
		data, err := os.ReadFile(filepath.Join(m.paths.SysDir, "class", "net", iface, "address"))
		if err != nil {
			continue
		}
		mac := strings.ToLower(strings.TrimSpace(string(data)))
		if mac != "" {
			sum := sha256.Sum256([]byte(mac))
			return hex.EncodeToString(sum[:])
		}
	}
	if id, err := m.InstallID(); err == nil && id != "" {
		sum := sha256.Sum256([]byte("install:" + id))
		return hex.EncodeToString(sum[:])
	}
	return ""
}

// HasKey reports whether a license key is stored.
func (m *Manager) HasKey() bool {
	return m.Key() != ""
}

// Key returns the stored license key (never expose via Status/UI logs).
func (m *Manager) Key() string {
	data, err := os.ReadFile(m.paths.LicenseKeyFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// SaveKeyMode is not exported; SaveKey persists a key with 0600.
func (m *Manager) SaveKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("bos lisans anahtari")
	}
	if err := os.MkdirAll(filepath.Dir(m.paths.LicenseKeyFile), 0o755); err != nil {
		return err
	}
	if err := config.AtomicFileWrite(m.paths.LicenseKeyFile, []byte(key+"\n"), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(m.paths.LicenseKeyFile, 0o600)
	return nil
}

// Clear removes key and activation state; the panel falls back to
// license-only mode.
func (m *Manager) Clear() error {
	m.setValid(false, "lisans kaldirildi")
	for _, p := range []string{m.paths.LicenseKeyFile, m.paths.LicenseStateFile} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (m *Manager) setValid(valid bool, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.valid = valid
	m.lastErr = errMsg
	m.lastCheck = time.Now()
}

// Valid reports the latest known license state.
func (m *Manager) Valid() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.valid
}

// Status returns a secret-free snapshot.
func (m *Manager) Status() Status {
	st := m.loadState()
	m.mu.Lock()
	defer m.mu.Unlock()
	return Status{
		Licensed:  m.valid,
		HasKey:    m.Key() != "",
		Activated: st.Activated,
		InstallID: st.InstallID,
		HWID:      m.HWIDLocked(),
		Version:   m.client.Version,
		Server:    m.client.BaseURL,
		LastCheck: m.lastCheck,
		Error:     m.lastErr,
	}
}

// HWIDLocked is HWID without additional locking concerns (SysDir reads only).
func (m *Manager) HWIDLocked() string { return m.HWID() }

func (m *Manager) osString() string { return runtime.GOOS + "/" + runtime.GOARCH }

func (m *Manager) post(ctx context.Context, path string, payload any) (*serverResponse, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(m.client.BaseURL, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	hc := m.client.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("lisans sunucusuna ulasilamadi: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var sr serverResponse
	if err := json.Unmarshal(data, &sr); err != nil {
		return nil, data, fmt.Errorf("lisans sunucusu yanit cozulemedi (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || !sr.OK {
		msg := sr.Error
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return &sr, data, fmt.Errorf("lisans dogrulanamadi: %s", msg)
	}
	// Remote-disable: the panel can disable this device; a refresh
	// response reflecting that must lock the panel even with ok:true.
	var probe map[string]any
	if json.Unmarshal(data, &probe) == nil {
		for _, k := range []string{"status", "device_status", "state"} {
			if v, ok := probe[k].(string); ok && strings.EqualFold(v, "disabled") {
				return &sr, data, errors.New("lisans dogrulanamadi: cihaz uzaktan devre disi birakildi")
			}
		}
	}
	return &sr, data, nil
}

func (m *Manager) markSuccess(token string) error {
	st := m.loadState()
	if id, err := m.InstallID(); err == nil {
		st.InstallID = id
	}
	st.Activated = true
	if token != "" {
		st.Token = token
	}
	if err := m.saveState(st); err != nil {
		m.setValid(false, err.Error())
		return err
	}
	m.setValid(true, "")
	return nil
}

// Activate stores key and performs online first activation.
func (m *Manager) Activate(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		m.setValid(false, ErrNoKey.Error())
		return ErrNoKey
	}
	if err := m.SaveKey(key); err != nil {
		m.setValid(false, err.Error())
		return err
	}
	installID, err := m.InstallID()
	if err != nil {
		m.setValid(false, err.Error())
		return err
	}
	_, raw, err := m.post(ctx, "/activate", activateRequest{
		Key:       key,
		InstallID: installID,
		HWID:      m.HWID(),
		Version:   m.client.Version,
		OS:        m.osString(),
	})
	if err != nil {
		m.setValid(false, err.Error())
		return err
	}
	// Activation MUST return an Ed25519-signed token that verifies
	// against the embedded key ring. A plain {"ok":true} from any
	// impostor/MITM endpoint is not sufficient.
	token := extractToken(raw)
	if token == "" {
		err := errors.New("lisans sunucusu gecerli token dondurmedi")
		m.setValid(false, err.Error())
		return err
	}
	if err := verifyToken(token, installID, m.publicKeys()); err != nil {
		m.setValid(false, err.Error())
		return err
	}
	return m.markSuccess(token)
}

// Refresh re-verifies the stored key/token online.
func (m *Manager) Refresh(ctx context.Context) error {
	key := m.Key()
	st := m.loadState()
	if key == "" && st.Token == "" {
		m.setValid(false, ErrNoKey.Error())
		return ErrNoKey
	}
	installID, err := m.InstallID()
	if err != nil {
		m.setValid(false, err.Error())
		return err
	}
	_, raw, err := m.post(ctx, "/refresh", refreshRequest{
		Key:       key,
		Token:     st.Token,
		InstallID: installID,
		HWID:      m.HWID(),
		Version:   m.client.Version,
		OS:        m.osString(),
	})
	if err != nil {
		m.setValid(false, err.Error())
		return err
	}
	// If the server rotates the token, the new one must verify too.
	// A token-less refresh acceptance still requires the TLS-authenticated
	// ok:true (and keeps the previously verified token/state).
	if token := extractToken(raw); token != "" {
		if err := verifyToken(token, installID, m.publicKeys()); err != nil {
			m.setValid(false, err.Error())
			return err
		}
		return m.markSuccess(token)
	}
	return m.markSuccess("")
}

// Check verifies online: /activate on first use, /refresh afterwards.
func (m *Manager) Check(ctx context.Context) error {
	if !m.HasKey() {
		m.setValid(false, ErrNoKey.Error())
		return ErrNoKey
	}
	if !m.loadState().Activated {
		return m.Activate(ctx, m.Key())
	}
	return m.Refresh(ctx)
}

// CheckWithRetry retries Check until success or attempts exhausted.
// Used at startup while the modem WAN may still be coming up; every
// attempt is a real online check - there is no offline grace.
func (m *Manager) CheckWithRetry(ctx context.Context, attempts int, delay time.Duration) error {
	if attempts < 1 {
		attempts = 1
	}
	var err error
	for i := 0; i < attempts; i++ {
		if err = m.Check(ctx); err == nil {
			return nil
		}
		if errors.Is(err, ErrNoKey) {
			return err
		}
		if i == attempts-1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return err
}

// StartPeriodic refreshes the license every interval until ctx is
// canceled. On sustained failure it marks the manager invalid and
// invokes onInvalid (wire code stops Xray there).
func (m *Manager) StartPeriodic(ctx context.Context, interval time.Duration, onInvalid func()) {
	if interval <= 0 {
		interval = RefreshInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := m.CheckWithRetry(ctx, 3, 10*time.Second); err != nil {
				if onInvalid != nil {
					onInvalid()
				}
			}
		}
	}
}
