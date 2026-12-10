//go:build windows

package shsos

import (
	"os"
)

func getProcessUmask() os.FileMode {
	return 0022
}
