//go:build !linux

package main

import (
	"errors"
	"net"
)

func bindInterface(*net.ListenConfig, string) error {
	return errors.New("interface binding requires Linux")
}
