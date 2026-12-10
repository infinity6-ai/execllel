package shsos

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

// Cp copies files or directories recursively (like cp -r).
var Cp = procs.Register(&procs.Proc{
	Name: "shs/os/cp.llel",
	Run:  runCp,
})

func runCp() error {
	args := os.Args[1:]
	recursive := false
	var paths []string

	for _, arg := range args {
		if arg == "-r" || arg == "-R" || arg == "--recursive" {
			recursive = true
		} else if strings.HasPrefix(arg, "-") {
			// ignore other flags
		} else {
			paths = append(paths, arg)
		}
	}

	if len(paths) < 2 {
		return fmt.Errorf("shs/os/cp: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("shs/os/cp: target %s is not a directory", dst)
	}

	for _, src := range sources {
		targetDst := dst
		if isDstDir {
			targetDst = filepath.Join(dst, filepath.Base(src))
		}

		srcInfo, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("shs/os/cp: failed to stat source %s: %w", src, err)
		}

		if srcInfo.IsDir() {
			if !recursive {
				return fmt.Errorf("shs/os/cp: -r not specified; omitting directory %s", src)
			}
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("shs/os/cp: failed to copy directory %s to %s: %w", src, targetDst, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("shs/os/cp: failed to copy %s to %s: %w", src, targetDst, err)
			}
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("failed to open source file %s: %w", src, err)
	}
	defer func() { _ = in.Close() }()

	if dir := filepath.Dir(dst); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("failed to create destination directory %s: %w", dir, err)
		}
	}

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("failed to create destination file %s: %w", dst, err)
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("failed to copy data from %s to %s: %w", src, dst, err)
	}

	if err := out.Chmod(mode.Perm()); err != nil {
		return fmt.Errorf("failed to chmod destination file %s: %w", dst, err)
	}
	return nil
}

func copyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("shs/os/cp: failed to stat source directory %s: %w", src, err)
	}

	if err := os.MkdirAll(dst, 0755); err != nil {
		return fmt.Errorf("shs/os/cp: failed to create destination directory %s: %w", dst, err)
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("shs/os/cp: failed to read source directory %s: %w", src, err)
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			info, err := entry.Info()
			if err != nil {
				return fmt.Errorf("shs/os/cp: failed to stat %s: %w", srcPath, err)
			}
			if err := copyFile(srcPath, dstPath, info.Mode()); err != nil {
				return err
			}
		}
	}

	if err := os.Chmod(dst, srcInfo.Mode().Perm()); err != nil {
		return fmt.Errorf("shs/os/cp: failed to chmod destination directory %s: %w", dst, err)
	}
	return nil
}
