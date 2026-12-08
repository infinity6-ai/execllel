package versioninc_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/_build/internal/versioninc"
	"github.com/stretchr/testify/require"
)

func TestUnitNext(t *testing.T) {
	type testScenario struct {
		name        string
		input       string
		want        string
		wantErr     bool
		errContains string
	}

	scenarios := []testScenario{
		{
			name:    "Standard SemVer with v prefix",
			input:   "v0.0.3",
			want:    "v0.0.4",
			wantErr: false,
		},
		{
			name:    "Rollover single digit to double digit",
			input:   "v0.0.9",
			want:    "v0.0.10",
			wantErr: false,
		},
		{
			name:    "Double digit patch",
			input:   "v1.2.99",
			want:    "v1.2.100",
			wantErr: false,
		},
		{
			name:    "SemVer without v prefix",
			input:   "0.0.1",
			want:    "0.0.2",
			wantErr: false,
		},
		{
			name:    "Major and minor only",
			input:   "v1.0",
			want:    "v1.1",
			wantErr: false,
		},
		{
			name:    "Single number",
			input:   "42",
			want:    "43",
			wantErr: false,
		},
		{
			name:    "Version with suffix",
			input:   "v1.0.0-rc.1",
			want:    "v1.0.0-rc.2",
			wantErr: false,
		},
		{
			name:        "No numbers returns error",
			input:       "no-numbers-here",
			wantErr:     true,
			errContains: "no numeric component found",
		},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			got, err := versioninc.Next(s.input)
			if s.wantErr {
				require.Error(t, err)
				if s.errContains != "" {
					require.Contains(t, err.Error(), s.errContains)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, s.want, got)
		})
	}
}

func TestUnitIncrementFile(t *testing.T) {
	type testScenario struct {
		name           string
		initialContent string
		wantErr        bool
		errContains    string
		wantVersion    string
		wantContent    string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		targetFile := filepath.Join(tmpDir, "version.go")

		if s.initialContent != "" {
			require.NoError(t, os.WriteFile(targetFile, []byte(s.initialContent), 0644))
		}

		gotVer, err := versioninc.IncrementFile(targetFile)
		if s.wantErr {
			require.Error(t, err)
			if s.errContains != "" {
				require.Contains(t, err.Error(), s.errContains)
			}
			return
		}

		require.NoError(t, err)
		require.Equal(t, s.wantVersion, gotVer)

		updatedContent, err := os.ReadFile(targetFile)
		require.NoError(t, err)
		require.Equal(t, s.wantContent, string(updatedContent))
	}

	t.Run("Missing file returns error", func(t *testing.T) {
		check(t, testScenario{
			name:           "missing file",
			initialContent: "",
			wantErr:        true,
			errContains:    "failed to read version file",
		})
	})

	t.Run("File without version return returns error", func(t *testing.T) {
		check(t, testScenario{
			name:           "no return statement",
			initialContent: "package version\n\nconst Version = 123\n",
			wantErr:        true,
			errContains:    "unable to find version return statement",
		})
	})

	t.Run("Increments version.go content accurately preserving format and comments", func(t *testing.T) {
		initial := "package version\n\n// Version returns current version.\nfunc Version() string {\n\treturn \"v0.0.3\"\n}\n"
		expected := "package version\n\n// Version returns current version.\nfunc Version() string {\n\treturn \"v0.0.4\"\n}\n"
		check(t, testScenario{
			name:           "standard version.go",
			initialContent: initial,
			wantErr:        false,
			wantVersion:    "v0.0.4",
			wantContent:    expected,
		})
	})

	t.Run("Multiple increments work sequentially", func(t *testing.T) {
		tmpDir := t.TempDir()
		targetFile := filepath.Join(tmpDir, "version.go")
		initial := "package version\n\nfunc Version() string {\n\treturn \"v0.0.8\"\n}\n"
		require.NoError(t, os.WriteFile(targetFile, []byte(initial), 0644))

		v1, err := versioninc.IncrementFile(targetFile)
		require.NoError(t, err)
		require.Equal(t, "v0.0.9", v1)

		v2, err := versioninc.IncrementFile(targetFile)
		require.NoError(t, err)
		require.Equal(t, "v0.0.10", v2)

		v3, err := versioninc.IncrementFile(targetFile)
		require.NoError(t, err)
		require.Equal(t, "v0.0.11", v3)
	})
}
