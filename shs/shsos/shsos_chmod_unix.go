//go:build !windows

package shsos

import (
	"os"
	"syscall"
)

func getProcessUmask() os.FileMode {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return os.FileMode(mask)
}
