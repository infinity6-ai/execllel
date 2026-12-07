package execllel

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

var (
	exitFn       = os.Exit
	stderrWriter = io.Writer(os.Stderr)
)

// CatchAndExit recovers from any panic occurring within the current goroutine (typically in main).
// If a panic was triggered:
//   - If the panic value is an error (such as from MustWait), it prints the error to stderr.
//     If the error wraps an *exec.ExitError, it exits with the process's exit code; otherwise code 1.
//   - If the panic value is not an error, it prints the value to stderr and exits with code 1.
//
// If no panic occurred, CatchAndExit is a no-op.
//
// Usage:
//
//	func main() {
//	    defer execllel.CatchAndExit()
//	    ...
//	}
func CatchAndExit() {
	if r := recover(); r != nil {
		exitCode := 1
		if err, ok := r.(error); ok {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				if code := exitErr.ExitCode(); code > 0 {
					exitCode = code
				}
			}
			fmt.Fprintln(stderrWriter, err)
		} else {
			fmt.Fprintln(stderrWriter, r)
		}
		exitFn(exitCode)
	}
}
