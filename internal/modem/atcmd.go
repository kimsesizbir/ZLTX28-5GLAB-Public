package modem

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// ATClient wraps direct execution of the `atcmd` binary without invoking a shell,
// preventing shell metacharacter injection.
type ATClient struct {
	runner  platform.CmdRunner
	binPath string
}

// NewATClient creates an ATClient using binPath (defaults to "atcmd").
func NewATClient(runner platform.CmdRunner, binPath string) *ATClient {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	if binPath == "" {
		binPath = config.DefaultPaths().AtCmdBin
	}
	return &ATClient{
		runner:  runner,
		binPath: binPath,
	}
}

// Exec runs a single AT command directly via `atcmd <cmd>` and returns combined output.
// Commands containing CR/LF or NUL bytes are rejected to prevent multi-command injection.
func (c *ATClient) Exec(ctx context.Context, cmd string) (string, error) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return "", errors.New("modem: empty AT command")
	}
	if strings.ContainsAny(cmd, "\r\n\x00") {
		return "", errors.New("modem: invalid control character in AT command")
	}
	out, err := c.runner.CombinedOutput(ctx, c.binPath, cmd)
	return string(out), err
}

// ValidateMCCMNC ensures mccMnc is a strict 5- or 6-digit numeric PLMN code
// (e.g. "28601", "310410") with zero non-digit characters.
func ValidateMCCMNC(mccMnc string) error {
	if len(mccMnc) < 5 || len(mccMnc) > 6 || !isASCIIAllDigits(mccMnc) {
		return fmt.Errorf("Gecersiz MCC/MNC: %s", mccMnc)
	}
	return nil
}

// ValidatePCI ensures pci is a strict numeric Physical Cell ID (0..1007).
func ValidatePCI(pci string) error {
	if len(pci) == 0 || len(pci) > 4 || !isASCIIAllDigits(pci) {
		return fmt.Errorf("Gecersiz PCI: %s", pci)
	}
	v, err := strconv.Atoi(pci)
	if err != nil || v < 0 || v > 1007 {
		return fmt.Errorf("Gecersiz PCI: %s", pci)
	}
	return nil
}

// ValidateEARFCN ensures earfcn is a strict numeric frequency channel (1..8 ASCII digits).
func ValidateEARFCN(earfcn string) error {
	if len(earfcn) == 0 || len(earfcn) > 8 || !isASCIIAllDigits(earfcn) {
		return fmt.Errorf("Gecersiz EARFCN: %s", earfcn)
	}
	return nil
}

func isASCIIAllDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
