//go:build !windows

package cmdexecllel

import (
	"os"
	"syscall"
)

var shutdownSignals = []os.Signal{
	syscall.SIGHUP,
	os.Interrupt, // SIGINT
	syscall.SIGQUIT,
	syscall.SIGTERM,
}

var userSignals = []os.Signal{
	syscall.SIGUSR1,
	syscall.SIGUSR2,
}

func exitCodeForSignal(sig os.Signal) int {
	switch sig {
	case syscall.SIGHUP:
		return 129
	case os.Interrupt, syscall.SIGINT:
		return 130
	case syscall.SIGQUIT:
		return 131
	case syscall.SIGTERM:
		return 143
	default:
		return 1
	}
}
