package main

import (
	"net"
	"syscall"
)

func bindInterface(config *net.ListenConfig, device string) error {
	config.Control = func(_, _ string, c syscall.RawConn) error {
		var optErr error
		if err := c.Control(func(fd uintptr) {
			optErr = syscall.SetsockoptString(int(fd), syscall.SOL_SOCKET, syscall.SO_BINDTODEVICE, device)
		}); err != nil {
			return err
		}
		return optErr
	}
	return nil
}
