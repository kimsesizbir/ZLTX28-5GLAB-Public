// Package profiles owns persistence of the panel profile list
// (profiles.json). The modem-side file is the single authority:
// browsers no longer keep a second copy in localStorage.
package profiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// ErrInvalidJSON is returned when a profile payload is empty or not valid JSON.
var ErrInvalidJSON = errors.New("gecersiz JSON")

// Store reads/writes the profiles JSON file atomically.
type Store struct {
	path string
}

// NewStore creates a Store backed by path (see config.Paths.ProfilesJSON).
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path returns the profiles file path.
func (s *Store) Path() string { return s.path }

// Load returns the raw profiles JSON.
func (s *Store) Load() ([]byte, error) {
	return os.ReadFile(s.path)
}

// Save validates body as JSON and atomically replaces the profiles file.
func (s *Store) Save(body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 || !json.Valid(body) {
		return ErrInvalidJSON
	}
	return config.AtomicFileWrite(s.path, body, 0o644)
}
