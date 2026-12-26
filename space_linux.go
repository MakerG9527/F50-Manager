package main

import "syscall"

func scratchOK(dir string) bool {
	var s syscall.Statfs_t
	return syscall.Statfs(dir, &s) == nil && s.Type == 0x01021994 && s.Bavail*uint64(s.Bsize) >= 64<<20
}
