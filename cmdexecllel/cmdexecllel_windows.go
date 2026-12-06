//go:build windows

package cmdexecllel

import (
	"os"
)

var shutdownSignals = []os.Signal{os.Interrupt}
var userSignals = []os.Signal{}

func exitCodeForSignal(sig os.Signal) int {
	return 130
}
