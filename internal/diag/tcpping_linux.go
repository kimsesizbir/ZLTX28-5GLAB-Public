//go:build linux

package diag

import "syscall"

// bypassDialControl marks tcpping sockets with fwmark 0xff. The mangle
// XRAYOUT chain returns 0xff-marked packets unmarked, so the probe dials
// the target directly over WAN instead of looping through tun0/hev.
func bypassDialControl(network, address string, c syscall.RawConn) error {
	var serr error
	err := c.Control(func(fd uintptr) {
		serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_MARK, 0xff)
	})
	if err != nil {
		return err
	}
	return serr
}
