package geo

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrMissingGeoType is returned when delgeo is called without a type parameter.
	ErrMissingGeoType = errors.New("Tip belirtin")
)

// Delete safely removes geoip.dat or geosite.dat from m.Dir.
// Strictly whitelists only "geoip" and "geosite" to prevent path traversal.
func (m *Manager) Delete(geoType string) error {
	geoType = strings.TrimSpace(strings.ToLower(geoType))
	if geoType == "" {
		return ErrMissingGeoType
	}
	if !IsValidType(geoType) {
		return ErrUnknownGeoType
	}

	target := filepath.Join(m.Dir, geoType+".dat")
	st, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s.dat bulunamadi: %w", geoType, os.ErrNotExist)
		}
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s.dat bulunamadi: %w", geoType, os.ErrNotExist)
	}
	return os.Remove(target)
}
