package shsos_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/infinity6-ai/execllel/execllel"
	shsos "github.com/infinity6-ai/execllel/shs/shsos"
	"github.com/stretchr/testify/require"
)

func TestUnitShsos_Chmod(t *testing.T) {
	type testScenario struct {
		name        string
		initialMode os.FileMode
		modeArg     string
		wantMode    os.FileMode
		errMsg      string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()
		tmpDir := t.TempDir()
		testFile := filepath.Join(tmpDir, "testfile.txt")

		if s.errMsg != "missing operand" {
			require.NoError(t, os.WriteFile(testFile, []byte("content"), s.initialMode))
		}

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		if s.errMsg == "missing operand" {
			err := shsos.Chmod.Cmd(runner).Wait()
			require.Error(t, err)
			return
		}

		job := shsos.Chmod.Cmd(runner, s.modeArg, testFile)
		if s.errMsg != "" {
			err := job.Wait()
			require.Error(t, err)
			return
		}

		job.MustWait()

		info, err := os.Stat(testFile)
		require.NoError(t, err)
		require.Equal(t, s.wantMode, info.Mode().Perm())
	}

	t.Run("Octal 0755 sets rwxr-xr-x", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0644,
			modeArg:     "0755",
			wantMode:    0755,
		})
	})

	t.Run("Octal 700 sets rwx------", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0644,
			modeArg:     "700",
			wantMode:    0700,
		})
	})

	t.Run("Octal 0600 sets rw-------", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0755,
			modeArg:     "0600",
			wantMode:    0600,
		})
	})

	t.Run("Symbolic +x adds execute to all", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0644,
			modeArg:     "+x",
			wantMode:    0755,
		})
	})

	t.Run("Symbolic -x removes execute from all", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0755,
			modeArg:     "-x",
			wantMode:    0644,
		})
	})

	t.Run("Symbolic u+x adds execute only for user", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0644,
			modeArg:     "u+x",
			wantMode:    0744,
		})
	})

	t.Run("Symbolic go-w removes write from group and other", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0666,
			modeArg:     "go-w",
			wantMode:    0644,
		})
	})

	t.Run("Symbolic u=rwx,go=rx sets user rwx and group/other rx", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0600,
			modeArg:     "u=rwx,go=rx",
			wantMode:    0755,
		})
	})

	t.Run("Symbolic go= clears all permissions for group and other", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0755,
			modeArg:     "go=",
			wantMode:    0700,
		})
	})

	t.Run("Symbolic +w does not grant write to other", func(t *testing.T) {
		tmpDir := t.TempDir()
		testFile := filepath.Join(tmpDir, "nowrite.txt")
		require.NoError(t, os.WriteFile(testFile, []byte("content"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Chmod.Cmd(runner, "+w", testFile).MustWait()

		info, err := os.Stat(testFile)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0), info.Mode().Perm()&0002)
	})

	t.Run("Invalid mode returns error", func(t *testing.T) {
		check(t, testScenario{
			initialMode: 0644,
			modeArg:     "invalid_mode",
			errMsg:      "invalid mode",
		})
	})

	t.Run("Missing operand returns error", func(t *testing.T) {
		check(t, testScenario{
			errMsg: "missing operand",
		})
	})
}

func TestUnitShsos_Chmod_Recursive(t *testing.T) {
	t.Run("shsos.Chmod.Cmd recursively changes directory and file permissions with -R", func(t *testing.T) {
		tmpDir := t.TempDir()
		subDir := filepath.Join(tmpDir, "sub")
		nestedDir := filepath.Join(subDir, "nested")
		file1 := filepath.Join(tmpDir, "file1.txt")
		file2 := filepath.Join(nestedDir, "file2.txt")

		require.NoError(t, os.MkdirAll(nestedDir, 0755))
		require.NoError(t, os.WriteFile(file1, []byte("f1"), 0644))
		require.NoError(t, os.WriteFile(file2, []byte("f2"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Chmod.Cmd(runner, "-R", "0755", tmpDir).MustWait()

		infoFile1, err := os.Stat(file1)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0755), infoFile1.Mode().Perm())

		infoFile2, err := os.Stat(file2)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0755), infoFile2.Mode().Perm())

		infoSubDir, err := os.Stat(subDir)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0755), infoSubDir.Mode().Perm())
	})

	t.Run("r.Cmd with proc string shs/os/chmod.llel modifies permissions", func(t *testing.T) {
		tmpDir := t.TempDir()
		testFile := filepath.Join(tmpDir, "string-proc.sh")
		require.NoError(t, os.WriteFile(testFile, []byte("echo hi"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		runner.Cmd("shs/os/chmod.llel", "+x", testFile).MustWait()

		info, err := os.Stat(testFile)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0755), info.Mode().Perm())
	})

	t.Run("shsos.Chmod.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsos.Chmod.Command("-R", "755", "target-dir")
		require.Equal(t, "shs/os/chmod.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/os/chmod.llel", "-R", "755", "target-dir"}, cmd.Cmd)
	})
}
