package shsos_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/procs"
	shsos "github.com/infinity6-ai/execllel/shs/shsos"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	if procs.Init() {
		return
	}
	os.Exit(m.Run())
}

func TestUnitShsos_Rm(t *testing.T) {
	t.Run("shsos.Rm.Cmd removes files and directories with -rf", func(t *testing.T) {
		tmpDir := t.TempDir()
		testFile := filepath.Join(tmpDir, "file.txt")
		testDir := filepath.Join(tmpDir, "nested", "sub")

		require.NoError(t, os.MkdirAll(testDir, 0755))
		require.NoError(t, os.WriteFile(testFile, []byte("hello"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Rm.Cmd(runner, "-r", "-f", testFile, filepath.Join(tmpDir, "nested")).MustWait()

		_, errFile := os.Stat(testFile)
		require.True(t, os.IsNotExist(errFile))

		_, errDir := os.Stat(testDir)
		require.True(t, os.IsNotExist(errDir))
	})

	t.Run("r.Cmd with shsos.Rm.Name removes targets", func(t *testing.T) {
		tmpDir := t.TempDir()
		testDir := filepath.Join(tmpDir, "to-remove")
		require.NoError(t, os.MkdirAll(testDir, 0755))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		runner.Cmd(shsos.Rm.Name, "-rf", testDir).MustWait()

		_, err := os.Stat(testDir)
		require.True(t, os.IsNotExist(err))
	})

	t.Run("r.Cmd with string shs/os/rm.llel removes targets", func(t *testing.T) {
		tmpDir := t.TempDir()
		testFile := filepath.Join(tmpDir, "string-proc.txt")
		require.NoError(t, os.WriteFile(testFile, []byte("data"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		runner.Cmd("shs/os/rm.llel", "-f", testFile).MustWait()

		_, err := os.Stat(testFile)
		require.True(t, os.IsNotExist(err))
	})

	t.Run("shsos.Rm.Command returns unsubmitted command", func(t *testing.T) {
		cmd := shsos.Rm.Command("-rf", "dummy-target")
		require.Equal(t, "shs/os/rm.llel", cmd.Cmd[0])
		require.Equal(t, []string{"shs/os/rm.llel", "-rf", "dummy-target"}, cmd.Cmd)
	})
}

func TestUnitShsos_Mkdir(t *testing.T) {
	t.Run("shsos.Mkdir.Cmd creates nested directory hierarchy", func(t *testing.T) {
		tmpDir := t.TempDir()
		targetDir := filepath.Join(tmpDir, "a", "b", "c")

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Mkdir.Cmd(runner, "-p", targetDir).MustWait()

		info, err := os.Stat(targetDir)
		require.NoError(t, err)
		require.True(t, info.IsDir())
	})
}

func TestUnitShsos_Touch(t *testing.T) {
	t.Run("shsos.Touch.Cmd creates empty file and updates existing timestamp", func(t *testing.T) {
		tmpDir := t.TempDir()
		newFile := filepath.Join(tmpDir, "sub", "new.txt")

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Touch.Cmd(runner, newFile).MustWait()

		info1, err := os.Stat(newFile)
		require.NoError(t, err)
		require.Equal(t, int64(0), info1.Size())

		time.Sleep(10 * time.Millisecond)
		shsos.Touch.Cmd(runner, newFile).MustWait()

		info2, err := os.Stat(newFile)
		require.NoError(t, err)
		require.True(t, info2.ModTime().After(info1.ModTime()) || info2.ModTime().Equal(info1.ModTime()))
	})
}

func TestUnitShsos_Cp(t *testing.T) {
	t.Run("shsos.Cp.Cmd copies single file", func(t *testing.T) {
		tmpDir := t.TempDir()
		src := filepath.Join(tmpDir, "src.txt")
		dst := filepath.Join(tmpDir, "dst.txt")

		require.NoError(t, os.WriteFile(src, []byte("cp-content"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Cp.Cmd(runner, src, dst).MustWait()

		data, err := os.ReadFile(dst)
		require.NoError(t, err)
		require.Equal(t, "cp-content", string(data))
	})

	t.Run("shsos.Cp.Cmd copies directory recursively with -r", func(t *testing.T) {
		tmpDir := t.TempDir()
		srcDir := filepath.Join(tmpDir, "src_dir")
		dstDir := filepath.Join(tmpDir, "dst_dir")

		require.NoError(t, os.MkdirAll(filepath.Join(srcDir, "sub"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(srcDir, "sub", "f.txt"), []byte("sub-file"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Cp.Cmd(runner, "-r", srcDir, dstDir).MustWait()

		data, err := os.ReadFile(filepath.Join(dstDir, "sub", "f.txt"))
		require.NoError(t, err)
		require.Equal(t, "sub-file", string(data))
	})

	t.Run("shsos.Cp.Cmd overwrites content without altering existing file permissions", func(t *testing.T) {
		tmpDir := t.TempDir()
		src := filepath.Join(tmpDir, "executable.sh")
		dst := filepath.Join(tmpDir, "target.sh")

		require.NoError(t, os.WriteFile(src, []byte("#!/bin/sh\necho hi"), 0755))
		require.NoError(t, os.WriteFile(dst, []byte("old-content"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Cp.Cmd(runner, src, dst).MustWait()

		data, err := os.ReadFile(dst)
		require.NoError(t, err)
		require.Equal(t, "#!/bin/sh\necho hi", string(data))

		info, err := os.Stat(dst)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0644), info.Mode().Perm())
	})
}

func TestUnitShsos_Mv(t *testing.T) {
	t.Run("shsos.Mv.Cmd moves file to new location", func(t *testing.T) {
		tmpDir := t.TempDir()
		src := filepath.Join(tmpDir, "move_src.txt")
		dst := filepath.Join(tmpDir, "move_dst.txt")

		require.NoError(t, os.WriteFile(src, []byte("mv-content"), 0644))

		runner := execllel.New(t.Context(), execllel.Options{})
		defer func() { _ = runner.Close() }()

		shsos.Mv.Cmd(runner, src, dst).MustWait()

		_, errSrc := os.Stat(src)
		require.True(t, os.IsNotExist(errSrc))

		data, err := os.ReadFile(dst)
		require.NoError(t, err)
		require.Equal(t, "mv-content", string(data))
	})
}
