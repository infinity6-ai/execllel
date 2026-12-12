package shsgo_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execz"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs/shsgo"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func initModule(t *testing.T, dir, modName string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0755))
	cmd := execz.Cmd("go", "mod", "init", modName).Dir(dir).Env("GOWORK", "off")
	res := cmd.Run()
	require.True(t, res.IsSuccess(), "go mod init failed: %v", res.Err)
}

func TestUnitShsgo_WorkInit_LocalUpdate(t *testing.T) {
	type testScenario struct {
		name         string
		existingWork string
		modules      []string
		wantUse      []string
		wantReplaces []string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()

		// Create modules
		mod1Dir := filepath.Join(tmpDir, "mod1")
		mod2Dir := filepath.Join(tmpDir, "mod2")
		initModule(t, mod1Dir, "example.com/mod1")
		initModule(t, mod2Dir, "example.com/mod2")

		workPath := filepath.Join(tmpDir, "go.work")
		if s.existingWork != "" {
			require.NoError(t, os.WriteFile(workPath, []byte(s.existingWork), 0644))
		}

		// Resolve module paths for scenario
		var modArgs []string
		for _, m := range s.modules {
			switch m {
			case "mod1":
				modArgs = append(modArgs, mod1Dir)
			case "mod2":
				modArgs = append(modArgs, mod2Dir)
			case "mod1/go.mod":
				modArgs = append(modArgs, filepath.Join(mod1Dir, "go.mod"))
			}
		}

		opts := shsgo.WorkInitOptions{
			Dir:      tmpDir,
			WorkFile: workPath,
			Modules:  modArgs,
		}

		err := shsgo.Execute(opts)
		require.NoError(t, err)

		content, err := os.ReadFile(workPath)
		require.NoError(t, err)
		workContent := string(content)

		for _, want := range s.wantUse {
			require.Contains(t, workContent, want)
		}
		for _, wantRepl := range s.wantReplaces {
			require.Contains(t, workContent, wantRepl)
		}
	}

	t.Run("Creates fresh go.work when none exists", func(t *testing.T) {
		check(t, testScenario{
			name:    "Fresh go.work created",
			modules: []string{"mod1", "mod2"},
			wantUse: []string{"./mod1", "./mod2"},
		})
	})

	t.Run("Accepts go.mod file paths directly", func(t *testing.T) {
		check(t, testScenario{
			name:    "go.mod path converted to dir",
			modules: []string{"mod1/go.mod"},
			wantUse: []string{"./mod1"},
		})
	})

	t.Run("Updates existing go.work while preserving replaces", func(t *testing.T) {
		initialWork := `go 1.26.1

use ./mod1

replace example.com/foo => ../foo
`
		check(t, testScenario{
			name:         "Preserves existing replaces",
			existingWork: initialWork,
			modules:      []string{"mod1", "mod2"},
			wantUse:      []string{"./mod1", "./mod2"},
			wantReplaces: []string{"replace example.com/foo => ../foo"},
		})
	})

	t.Run("Auto-discovers modules when none explicitly provided", func(t *testing.T) {
		check(t, testScenario{
			name:    "Auto-discover submodules",
			modules: nil,
			wantUse: []string{"./mod1", "./mod2"},
		})
	})

	t.Run("WorkInit virtual proc command execution via runner", func(t *testing.T) {
		tmpDir := t.TempDir()
		modDir := filepath.Join(tmpDir, "submod")
		initModule(t, modDir, "example.com/submod")

		workPath := filepath.Join(tmpDir, "go.work")
		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsgo.WorkInit.Cmd(runner, "--work", workPath, "--dir", tmpDir, modDir).MustWait()

		content, err := os.ReadFile(workPath)
		require.NoError(t, err)
		require.Contains(t, string(content), "./submod")
	})
}

func TestUnitShsgo_WorkInit_ExternalValidation(t *testing.T) {
	type testScenario struct {
		externalUseDirs []string
		expectedModules []string
		wantErr         bool
		errMsg          string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		parentDir := t.TempDir()
		projectDir := filepath.Join(parentDir, "myproject")
		require.NoError(t, os.MkdirAll(projectDir, 0755))

		// Create project modules
		comp1Dir := filepath.Join(projectDir, "comp1")
		comp2Dir := filepath.Join(projectDir, "comp2")
		initModule(t, comp1Dir, "example.com/project/comp1")
		initModule(t, comp2Dir, "example.com/project/comp2")

		// Create external parent go.work
		var useLines []string
		for _, u := range s.externalUseDirs {
			switch u {
			case "comp1":
				useLines = append(useLines, "\t./myproject/comp1")
			case "comp2":
				useLines = append(useLines, "\t./myproject/comp2")
			}
		}
		externalWorkContent := fmt.Sprintf("go 1.26.1\n\nuse (\n%s\n)\n", strings.Join(useLines, "\n"))
		externalWorkFile := filepath.Join(parentDir, "go.work")
		require.NoError(t, os.WriteFile(externalWorkFile, []byte(externalWorkContent), 0644))

		// Point GOWORK explicitly to the external go.work
		t.Setenv("GOWORK", externalWorkFile)

		opts := shsgo.WorkInitOptions{
			Dir:      projectDir,
			WorkFile: filepath.Join(projectDir, "go.work"),
			Modules:  []string{comp1Dir, comp2Dir},
		}

		err := shsgo.Execute(opts)
		if s.wantErr {
			require.Error(t, err)
			require.Contains(t, err.Error(), s.errMsg)
			// Ensure local go.work was NOT created
			_, statErr := os.Stat(filepath.Join(projectDir, "go.work"))
			require.True(t, os.IsNotExist(statErr))
		} else {
			require.NoError(t, err)
		}
	}

	t.Run("Fails when external workspace is missing required modules", func(t *testing.T) {
		check(t, testScenario{
			externalUseDirs: []string{"comp1"}, // missing comp2
			expectedModules: []string{"comp1", "comp2"},
			wantErr:         true,
			errMsg:          "missing 1 project module(s)",
		})
	})

	t.Run("Succeeds when external workspace includes all required modules", func(t *testing.T) {
		check(t, testScenario{
			externalUseDirs: []string{"comp1", "comp2"},
			expectedModules: []string{"comp1", "comp2"},
			wantErr:         false,
		})
	})
}
