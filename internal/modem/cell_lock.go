package modem

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// LockCell locks the modem onto a specific LTE cell using its validated PCI and
// EARFCN via AT+QNWLOCK="common/4g",2,<EARFCN>,<PCI>.
func (s *Service) LockCell(ctx context.Context, pci, earfcn string) (string, error) {
	pci = strings.TrimSpace(pci)
	earfcn = strings.TrimSpace(earfcn)
	if pci == "" {
		return "", errors.New("PCI gerekli")
	}
	if earfcn == "" {
		return "", errors.New("EARFCN gerekli")
	}
	if err := ValidatePCI(pci); err != nil {
		return "", err
	}
	if err := ValidateEARFCN(earfcn); err != nil {
		return "", err
	}
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	out, _ := s.at.Exec(ctx, fmt.Sprintf(`AT+QNWLOCK="common/4g",2,%s,%s`, earfcn, pci))
	if strings.Contains(out, "OK") {
		return fmt.Sprintf("Hucre kilitledi: PCI=%s EARFCN=%s", pci, earfcn), nil
	}
	return "", errors.New("Hucre kilidi desteklenmiyor")
}

// UnlockCell removes any active LTE cell lock via AT+QNWLOCK="common/4g",0.
func (s *Service) UnlockCell(ctx context.Context) (string, error) {
	if err := s.cooldown.Acquire(); err != nil {
		return "", err
	}

	out, _ := s.at.Exec(ctx, `AT+QNWLOCK="common/4g",0`)
	if strings.Contains(out, "OK") {
		return "Hucre kilidi kaldirildi", nil
	}
	return "Hucre kilidi kaldirildi (veya yoktu)", nil
}
