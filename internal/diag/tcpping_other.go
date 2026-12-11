//go:build !linux

package diag

import "syscall"

// bypassDialControl is a no-op on non-Linux hosts (unit tests run on Windows).
func bypassDialControl(network, address string, c syscall.RawConn) error {
	return nil
}
