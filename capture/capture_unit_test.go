package capture_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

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
		cap := capture.New(capture.Options{Out: &outBuf, Color: boolPtr(false)})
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
			Color:      boolPtr(false),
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
			Color:   boolPtr(false),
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
		cap := capture.New(capture.Options{Out: &outBuf, Color: boolPtr(false)})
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

func boolPtr(b bool) *bool {
	return &b
}

func TestUnitColor_DetectionAndPalette(t *testing.T) {
	t.Run("Deterministic ColorForID returns consistent ANSI color", func(t *testing.T) {
		c1 := capture.ColorForID("task-build")
		c2 := capture.ColorForID("task-build")
		require.NotEmpty(t, c1)
		require.Equal(t, c1, c2)
	})

	t.Run("FormatID pads without color when disabled", func(t *testing.T) {
		res := capture.FormatID("job", 6, false)
		require.Equal(t, "job   ", res)
	})

	t.Run("FormatID pads and encloses in ANSI color when enabled", func(t *testing.T) {
		res := capture.FormatID("job", 6, true)
		color := capture.ColorForID("job")
		require.Equal(t, color+"job   "+capture.ColorReset, res)
	})

	t.Run("DetectColor respects NO_COLOR environment variable", func(t *testing.T) {
		t.Setenv("EXECLLEL_COLOR", "")
		t.Setenv("NO_COLOR", "1")
		var buf bytes.Buffer
		require.False(t, capture.DetectColor(&buf))
	})

	t.Run("DetectColor respects TERM dumb", func(t *testing.T) {
		t.Setenv("EXECLLEL_COLOR", "")
		t.Setenv("NO_COLOR", "")
		t.Setenv("TERM", "dumb")
		var buf bytes.Buffer
		require.False(t, capture.DetectColor(&buf))
	})

	t.Run("DetectColor respects EXECLLEL_COLOR forced enable", func(t *testing.T) {
		t.Setenv("EXECLLEL_COLOR", "1")
		var buf bytes.Buffer
		require.True(t, capture.DetectColor(&buf))
	})

	t.Run("DetectColor respects EXECLLEL_COLOR forced disable", func(t *testing.T) {
		t.Setenv("EXECLLEL_COLOR", "0")
		var buf bytes.Buffer
		require.False(t, capture.DetectColor(&buf))
	})
}

func TestUnitCapture_ColorStreaming(t *testing.T) {
	type testScenario struct {
		colorOpt    *bool
		expectColor bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:     &outBuf,
			Color:   s.colorOpt,
			IDWidth: 6,
		})
		defer func() { _ = cap.Close() }()

		stdout, stderr, err := cap.Attach("my-job")
		require.NoError(t, err)

		_, err = stdout.Write([]byte("stdout line\n"))
		require.NoError(t, err)
		_, err = stderr.Write([]byte("stderr line\n"))
		require.NoError(t, err)

		cap.Done("my-job")
		require.NoError(t, cap.Close())

		out := outBuf.String()
		if s.expectColor {
			color := capture.ColorForID("my-job")
			require.Contains(t, out, color+"my-job"+capture.ColorReset)
			require.Contains(t, out, capture.ColorStdout+"1"+capture.ColorReset)
			require.Contains(t, out, capture.ColorStderr+"2"+capture.ColorReset)
			require.Contains(t, out, capture.ColorSepDash+"-"+capture.ColorReset)
		} else {
			require.Contains(t, out, "my-job 1 - stdout line")
			require.Contains(t, out, "my-job 2 - stderr line")
		}
	}

	t.Run("Color enabled formats ID, streams 1 and 2, and separator with ANSI colors", func(t *testing.T) {
		check(t, testScenario{
			colorOpt:    boolPtr(true),
			expectColor: true,
		})
	})

	t.Run("Color disabled produces plain text IDs, streams, and separators", func(t *testing.T) {
		check(t, testScenario{
			colorOpt:    boolPtr(false),
			expectColor: false,
		})
	})
}

func TestUnitCapture_LifecycleLogging(t *testing.T) {
	t.Run("Started and Completed lifecycle events write formatted lines", func(t *testing.T) {
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:     &outBuf,
			Color:   boolPtr(false),
			IDWidth: 8,
		})
		defer func() { _ = cap.Close() }()

		cap.Started("stage-1")
		cap.Skipped("stage-skip")

		start := time.Now().Add(-50 * time.Millisecond)
		end := time.Now()
		exitCode := 0
		res := &execpool.CommandResult{
			Command:   &execpool.Command{ID: "stage-1"},
			Status:    execpool.StatusCompleted,
			ExitCode:  &exitCode,
			StartTime: &start,
			EndTime:   &end,
		}
		cap.Completed(res)

		out := outBuf.String()
		require.Contains(t, out, "stage-1")
		require.Contains(t, out, "* * started\n")
		require.Contains(t, out, "stage-skip * * skipped\n")
		require.Contains(t, out, "* * completed (exit: 0, duration: ")
	})

	t.Run("Lifecycle events colorize stars when color is enabled", func(t *testing.T) {
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:     &outBuf,
			Color:   boolPtr(true),
			IDWidth: 8,
		})
		defer func() { _ = cap.Close() }()

		cap.Started("colored-step")
		out := outBuf.String()
		require.Contains(t, out, capture.ColorStar+"* *"+capture.ColorReset+" started")
	})
}

func TestUnitCapture_Timestamp(t *testing.T) {
	t.Run("FormatTimestamp formats date and time in UTC with milliseconds and dim gray color", func(t *testing.T) {
		tm := time.Date(2025, 12, 7, 9, 32, 22, 123000000, time.UTC)
		plain := capture.FormatTimestamp(tm, false)
		require.Equal(t, "2025-12-07T09:32:22.123Z", plain)

		colored := capture.FormatTimestamp(tm, true)
		require.Equal(t, capture.ColorTimestamp+"2025-12-07T09:32:22.123Z"+capture.ColorReset, colored)
	})

	t.Run("FormatTimestamp converts non-UTC to UTC", func(t *testing.T) {
		loc := time.FixedZone("EST", -5*3600)
		tm := time.Date(2025, 12, 7, 4, 32, 22, 0, loc)
		plain := capture.FormatTimestamp(tm, false)
		require.Equal(t, "2025-12-07T09:32:22.000Z", plain)
	})

	t.Run("Stream lines begin with ISO 8601 UTC timestamp", func(t *testing.T) {
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:   &outBuf,
			Color: boolPtr(true),
		})
		defer func() { _ = cap.Close() }()

		stdout, _, err := cap.Attach("ts-job")
		require.NoError(t, err)

		_, err = stdout.Write([]byte("message with timestamp\n"))
		require.NoError(t, err)

		cap.Done("ts-job")
		require.NoError(t, cap.Close())

		line := outBuf.String()
		require.Contains(t, line, capture.ColorTimestamp+"20")
		require.Contains(t, line, "Z"+capture.ColorReset)
	})
}

func TestUnitCapture_ShowCommands(t *testing.T) {
	cmd := &execpool.Command{
		ID:  "my-task",
		Cmd: []string{"go", "build", "-o", "bin/app", "."},
	}

	t.Run("Disabled ShowCommands prints only started", func(t *testing.T) {
		t.Setenv(capture.EnvShowCommands, "")
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:          &outBuf,
			Color:        boolPtr(false),
			ShowCommands: false,
		})
		defer func() { _ = cap.Close() }()

		cap.StartedCommand(cmd)
		out := outBuf.String()
		require.Contains(t, out, "my-task * * started\n")
		require.NotContains(t, out, "go build")
	})

	t.Run("Enabled ShowCommands prints full command line", func(t *testing.T) {
		t.Setenv(capture.EnvShowCommands, "")
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:          &outBuf,
			Color:        boolPtr(false),
			ShowCommands: true,
		})
		defer func() { _ = cap.Close() }()

		cap.StartedCommand(cmd)
		out := outBuf.String()
		require.Contains(t, out, "my-task * * started: go build -o bin/app .\n")
	})

	t.Run("EnvShowCommands environment variable enables command printing", func(t *testing.T) {
		t.Setenv(capture.EnvShowCommands, "1")
		var outBuf bytes.Buffer
		cap := capture.New(capture.Options{
			Out:   &outBuf,
			Color: boolPtr(false),
		})
		defer func() { _ = cap.Close() }()

		cap.StartedCommand(cmd)
		out := outBuf.String()
		require.Contains(t, out, "my-task * * started: go build -o bin/app .\n")
	})
}


