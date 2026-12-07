package execllel

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnitCatchAndExit(t *testing.T) {
	type testScenario struct {
		panicVal     any
		wantCalled   bool
		wantExitCode int
		wantOutput   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		var exitCalled bool
		var exitCode int
		var outBuf bytes.Buffer

		origExit := exitFn
		origStderr := stderrWriter
		defer func() {
			exitFn = origExit
			stderrWriter = origStderr
		}()

		exitFn = func(code int) {
			exitCalled = true
			exitCode = code
		}
		stderrWriter = &outBuf

		func() {
			defer CatchAndExit()
			if s.panicVal != nil {
				panic(s.panicVal)
			}
		}()

		require.Equal(t, s.wantCalled, exitCalled)
		require.Equal(t, s.wantExitCode, exitCode)
		if s.wantOutput != "" {
			require.Contains(t, outBuf.String(), s.wantOutput)
		} else {
			require.Empty(t, outBuf.String())
		}
	}

	t.Run("No panic does not invoke exit or write to stderr", func(t *testing.T) {
		check(t, testScenario{
			panicVal:     nil,
			wantCalled:   false,
			wantExitCode: 0,
			wantOutput:   "",
		})
	})

	t.Run("Panic with ExitError exits with process exit code and writes error", func(t *testing.T) {
		// Generate real exec.ExitError
		cmd := exec.Command("sh", "-c", "exit 42")
		exitErr := cmd.Run()
		require.Error(t, exitErr)

		check(t, testScenario{
			panicVal:     fmt.Errorf("command execution failed: %w", exitErr),
			wantCalled:   true,
			wantExitCode: 42,
			wantOutput:   "command execution failed: exit status 42",
		})
	})

	t.Run("Panic with generic error exits with code 1 and writes error", func(t *testing.T) {
		check(t, testScenario{
			panicVal:     errors.New("generic fatal error"),
			wantCalled:   true,
			wantExitCode: 1,
			wantOutput:   "generic fatal error",
		})
	})

	t.Run("Panic with non-error string exits with code 1 and writes string", func(t *testing.T) {
		check(t, testScenario{
			panicVal:     "unexpected fatal string",
			wantCalled:   true,
			wantExitCode: 1,
			wantOutput:   "unexpected fatal string",
		})
	})
}
