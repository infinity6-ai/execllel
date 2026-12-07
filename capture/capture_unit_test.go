package capture_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/capture"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/stretchr/testify/require"
)

func TestUnitCapture_BasicStreaming(t *testing.T) {
	type testScenario struct {
		id         string
		stdoutText string
		stderrText string
		wantStdout string
		wantStderr string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{Out: &outBuf})
		defer func() { _ = cap.Close() }()

		stdout, stderr, err := cap.Attach(s.id)
		require.NoError(t, err)

		if s.stdoutText != "" {
			_, err = stdout.Write([]byte(s.stdoutText + "\n"))
			require.NoError(t, err)
		}
		if s.stderrText != "" {
			_, err = stderr.Write([]byte(s.stderrText + "\n"))
			require.NoError(t, err)
		}

		cap.Done(s.id)
		require.NoError(t, cap.Close())

		out := outBuf.String()
		if s.wantStdout != "" {
			require.Contains(t, out, s.wantStdout)
		}
		if s.wantStderr != "" {
			require.Contains(t, out, s.wantStderr)
		}
	}

	t.Run("Streams stdout and stderr with tags", func(t *testing.T) {
		check(t, testScenario{
			id:         "build",
			stdoutText: "compiling main.go",
			stderrText: "warning: unused var",
			wantStdout: "build 1 - compiling main.go",
			wantStderr: "build 2 - warning: unused var",
		})
	})
}

func TestUnitCapture_Chunking(t *testing.T) {
	type testScenario struct {
		maxLen     int
		input      string
		wantChunks []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:        &outBuf,
			MaxLineLen: s.maxLen,
		})
		defer func() { _ = cap.Close() }()

		stdout, _, err := cap.Attach("chunk-test")
		require.NoError(t, err)

		_, err = stdout.Write([]byte(s.input + "\n"))
		require.NoError(t, err)

		cap.Done("chunk-test")
		require.NoError(t, cap.Close())

		out := outBuf.String()
		for _, want := range s.wantChunks {
			require.Contains(t, out, want)
		}
	}

	t.Run("Splits long lines with plus sign separator", func(t *testing.T) {
		check(t, testScenario{
			maxLen: 4,
			input:  "ABCDEFGHIJK",
			wantChunks: []string{
				"chunk-test 1 + ABCD",
				"chunk-test 1 + EFGH",
				"chunk-test 1 - IJK",
			},
		})
	})
}

func TestUnitCapture_Alignment(t *testing.T) {
	type testScenario struct {
		idWidth int
		id      string
		line    string
		wantTag string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:     &outBuf,
			IDWidth: s.idWidth,
		})
		defer func() { _ = cap.Close() }()

		stdout, _, err := cap.Attach(s.id)
		require.NoError(t, err)

		_, err = stdout.Write([]byte(s.line + "\n"))
		require.NoError(t, err)

		cap.Done(s.id)
		require.NoError(t, cap.Close())

		require.Contains(t, outBuf.String(), s.wantTag)
	}

	t.Run("Pads ID to match configured width", func(t *testing.T) {
		check(t, testScenario{
			idWidth: 10,
			id:      "short",
			line:    "aligned message",
			wantTag: "short      1 - aligned message",
		})
	})
}

func TestUnitCapture_AttachCommandAndDoneCommand(t *testing.T) {
	type testScenario struct {
		cmdID   string
		message string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{Out: &outBuf})
		defer func() { _ = cap.Close() }()

		cmd := &execpool.Command{ID: s.cmdID}
		require.NoError(t, cap.AttachCommand(cmd))
		require.NotNil(t, cmd.Stdout)
		require.NotNil(t, cmd.Stderr)

		_, err := cmd.Stdout.Write([]byte(s.message + "\n"))
		require.NoError(t, err)

		res := &execpool.CommandResult{Command: cmd}
		ignored, afterErr := cap.DoneCommand(res)
		require.False(t, ignored)
		require.NoError(t, afterErr)

		require.NoError(t, cap.Close())
		require.Contains(t, strings.TrimSpace(outBuf.String()), s.cmdID+" 1 - "+s.message)
	}

	t.Run("Attaches and cleans up execpool command streams", func(t *testing.T) {
		check(t, testScenario{
			cmdID:   "task-42",
			message: "execpool integration works",
		})
	})
}

func TestUnitCapture_Closed(t *testing.T) {
	type testScenario struct {
		shouldCloseFirst bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{Out: &outBuf})

		if s.shouldCloseFirst {
			require.NoError(t, cap.Close())
			// Double close is safe
			require.NoError(t, cap.Close())

			_, _, err := cap.Attach("after-close")
			require.Error(t, err)
			require.Contains(t, err.Error(), "capture is closed")
		} else {
			require.NoError(t, cap.Close())
		}
	}

	t.Run("Attach on closed capture returns error", func(t *testing.T) {
		check(t, testScenario{shouldCloseFirst: true})
	})
}
