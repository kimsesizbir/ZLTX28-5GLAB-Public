// Package auth stores optional HTTP Basic credentials for the panel.
//
// Credentials live in a single JSON file (default /data/xray/auth.json,
// mode 0600) that is never committed to the repo. When the file is absent
// or incomplete, auth is disabled and every request is allowed, so setting
// up auth can never lock the owner out of a freshly installed panel.
package auth

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// Creds is the on-disk credential record.
type Creds struct {
	User string `json:"user"`
	Pass string `json:"pass"`
}

// ErrPartialCredentials is returned when only one of user/pass is given.
var ErrPartialCredentials = errors.New("kullanici ve sifrenin ikisi de gerekli")

// Store reads/writes the credential file. It is stateless: every call
// re-reads the file, so CLI changes take effect without a panel restart.
type Store struct {
	path string
}

// NewStore creates a Store backed by path (see config.Paths.AuthFile).
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path returns the credential file path.
func (s *Store) Path() string { return s.path }

func (s *Store) load() (Creds, bool) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return Creds{}, false
	}
	var c Creds
	if err := json.Unmarshal(data, &c); err != nil {
		return Creds{}, false
	}
	if c.User == "" || c.Pass == "" {
		return Creds{}, false
	}
	return c, true
}

// Enabled reports whether credentials are configured.
func (s *Store) Enabled() bool {
	_, ok := s.load()
	return ok
}

// User returns the configured username (never the password), or "".
func (s *Store) User() string {
	c, ok := s.load()
	if !ok {
		return ""
	}
	return c.User
}

// Check verifies user/pass in constant time. It returns true when auth is
// disabled, matching the "no file = open panel" contract.
func (s *Store) Check(user, pass string) bool {
	c, ok := s.load()
	if !ok {
		return true
	}
	uMatch := subtle.ConstantTimeCompare([]byte(user), []byte(c.User)) == 1
	pMatch := subtle.ConstantTimeCompare([]byte(pass), []byte(c.Pass)) == 1
	return uMatch && pMatch
}

// Set stores new credentials (0600). Empty user+pass clears auth by
// removing the file; exactly one empty field is an error.
func (s *Store) Set(user, pass string) error {
	if user == "" && pass == "" {
		if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if user == "" || pass == "" {
		return ErrPartialCredentials
	}
	data, err := json.Marshal(Creds{User: user, Pass: pass})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	if err := config.AtomicFileWrite(s.path, data, 0o600); err != nil {
		return err
	}
	_ = os.Chmod(s.path, 0o600)
	return nil
}
