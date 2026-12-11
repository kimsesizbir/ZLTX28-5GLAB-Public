package modem

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// ZLTClient invokes the ZLT X28 stock firmware CGI binary (/tzwww/cgi-bin/http.cgi)
// using an isolated CGI environment and JSON request/response payloads.
type ZLTClient struct {
	runner   platform.CmdRunner
	cgiPath  string
	username string
	password string
}

// NewZLTClient constructs a ZLTClient targeting cgiPath (defaulting to /tzwww/cgi-bin/http.cgi).
func NewZLTClient(runner platform.CmdRunner, cgiPath string) *ZLTClient {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	if cgiPath == "" {
		cgiPath = config.DefaultPaths().ZLTHTTPCGI
	}
	return &ZLTClient{
		runner:   runner,
		cgiPath:  cgiPath,
		username: "admin",
		password: "admin",
	}
}

// CallRaw sends raw JSON bytes to http.cgi over stdin with CGI headers in an
// isolated environment (`env -i`) and returns the last non-empty response line.
func (c *ZLTClient) CallRaw(ctx context.Context, body []byte) ([]byte, error) {
	env := []string{
		"REQUEST_METHOD=POST",
		"CONTENT_TYPE=application/json",
		"CONTENT_LENGTH=" + strconv.Itoa(len(body)),
	}
	out, err := c.runner.RunWithInput(ctx, body, env, true, c.cgiPath)
	line := lastNonEmptyLine(out)
	if err != nil {
		return line, fmt.Errorf("modem: zlt cgi call failed: %w", err)
	}
	return line, nil
}

// Call marshals payload as JSON and sends it via CallRaw.
func (c *ZLTClient) Call(ctx context.Context, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("modem: marshal zlt request: %w", err)
	}
	return c.CallRaw(ctx, body)
}

// Login performs the ZLT two-step authentication handshake:
//  1. cmd 232 GET -> token
//  2. sha256(token + "admin") lowercase hex + random 32-char hex sessionId
//  3. cmd 100 POST -> authenticated sessionId
func (c *ZLTClient) Login(ctx context.Context) (string, error) {
	tokenReq := struct {
		Cmd       int    `json:"cmd"`
		Method    string `json:"method"`
		SessionID string `json:"sessionId"`
	}{
		Cmd:       232,
		Method:    "GET",
		SessionID: "",
	}

	raw, err := c.Call(ctx, tokenReq)
	if err != nil {
		return "", fmt.Errorf("modem: zlt token request: %w", err)
	}
	var tokenResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &tokenResp); err != nil {
		return "", fmt.Errorf("modem: decode zlt token response: %w", err)
	}

	sum := sha256.Sum256([]byte(tokenResp.Token + c.password))
	passwdHash := hex.EncodeToString(sum[:])

	clientSID, err := randomSessionID()
	if err != nil {
		return "", fmt.Errorf("modem: generate session id: %w", err)
	}

	loginReq := struct {
		Cmd           int    `json:"cmd"`
		Method        string `json:"method"`
		SessionID     string `json:"sessionId"`
		Username      string `json:"username"`
		Passwd        string `json:"passwd"`
		IsAutoUpgrade string `json:"isAutoUpgrade"`
		Subcmd        int    `json:"subcmd"`
	}{
		Cmd:           100,
		Method:        "POST",
		SessionID:     clientSID,
		Username:      c.username,
		Passwd:        passwdHash,
		IsAutoUpgrade: "0",
		Subcmd:        0,
	}

	loginRaw, err := c.Call(ctx, loginReq)
	if err != nil {
		return "", fmt.Errorf("modem: zlt login request: %w", err)
	}
	var loginResp struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(loginRaw, &loginResp); err != nil {
		return "", fmt.Errorf("modem: decode zlt login response: %w", err)
	}
	if loginResp.SessionID == "" {
		return "", errors.New("modem: zlt login returned empty sessionId")
	}
	return loginResp.SessionID, nil
}

func randomSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func lastNonEmptyLine(out []byte) []byte {
	lines := bytes.Split(out, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		trimmed := bytes.TrimSpace(lines[i])
		if len(trimmed) > 0 {
			return trimmed
		}
	}
	return nil
}

// flexString unmarshals either a JSON string or a JSON number into a Go string.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*f = ""
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(strings.TrimSpace(string(data)))
	return nil
}

// Service coordinates all ZLT X28 modem operations (band locking, network mode,
// operator scan/registration, and cell locking) behind a unified hardware-safe
// cooldown guard.
type Service struct {
	paths    config.Paths
	zlt      *ZLTClient
	at       *ATClient
	cooldown *Cooldown
}

// NewService constructs a modem Service wired to the given runner, paths, and ProcFS.
func NewService(runner platform.CmdRunner, paths config.Paths, proc *platform.ProcFS) *Service {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	return &Service{
		paths:    paths,
		zlt:      NewZLTClient(runner, paths.ZLTHTTPCGI),
		at:       NewATClient(runner, paths.AtCmdBin),
		cooldown: NewCooldown(paths.BandCooldownFile, proc, DefaultCooldownSec),
	}
}

// Cooldown returns the underlying radio-reset cooldown guard.
func (s *Service) Cooldown() *Cooldown {
	return s.cooldown
}
