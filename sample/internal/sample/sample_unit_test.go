package sample_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/infinity6-ai/execllel/sample/internal/sample"
	"github.com/stretchr/testify/require"
)

func TestUnitSample_Commands(t *testing.T) {
	type testScenario struct {
		args        []string
		wantOutput  string
		wantErr     bool
		errContains string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		ctx := context.Background()
		cmd := sample.Prepare(ctx)

		var outBuf, errBuf bytes.Buffer
		cmd.SetOut(&outBuf)
		cmd.SetErr(&errBuf)
		cmd.SetArgs(s.args)

		err := cmd.ExecuteContext(ctx)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}
		require.NoError(t, err)
		if s.wantOutput != "" {
			require.Contains(t, outBuf.String(), s.wantOutput)
		}
	}

	t.Run("Echo command outputs args", func(t *testing.T) {
		check(t, testScenario{
			args:       []string{"echo", "hello", "world"},
			wantOutput: "hello world",
		})
	})

	t.Run("Sleep invalid duration returns error", func(t *testing.T) {
		check(t, testScenario{
			args:        []string{"sleep", "invalid"},
			wantErr:     true,
			errContains: "invalid duration",
		})
	})

	t.Run("Sleep valid duration succeeds", func(t *testing.T) {
		check(t, testScenario{
			args: []string{"sleep", "1ms"},
		})
	})
}
