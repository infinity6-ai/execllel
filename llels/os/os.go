package llelos

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/procs"
)

var (
	// Rm removes files or directories recursively (like rm -rf).
	Rm = procs.Register(&procs.Proc{
		Name:    "llels/os/rm.llel",
		Aliases: []string{"shs/shos/rm.llel", "shos/rm.llel", "rm.llel"},
		Run: func() error {
			args := os.Args[1:]
			recursive := false
			force := false
			var targets []string

			for _, arg := range args {
				if strings.HasPrefix(arg, "-") && len(arg) > 1 && !strings.HasPrefix(arg, "--") {
					for _, ch := range arg[1:] {
						switch ch {
						case 'r', 'R':
							recursive = true
						case 'f':
							force = true
						}
					}
				} else if arg == "--recursive" {
					recursive = true
				} else if arg == "--force" {
					force = true
				} else {
					targets = append(targets, arg)
				}
			}

			for _, target := range targets {
				var err error
				if recursive {
					err = os.RemoveAll(target)
				} else {
					err = os.Remove(target)
				}

				if err != nil && !force && !os.IsNotExist(err) {
					return fmt.Errorf("llels/os/rm: failed to remove %s: %w", target, err)
				}
			}
			return nil
		},
	})

	// Mkdir creates directories with parent hierarchy (like mkdir -p).
	Mkdir = procs.Register(&procs.Proc{
		Name:    "llels/os/mkdir.llel",
		Aliases: []string{"shs/shos/mkdir.llel", "shos/mkdir.llel", "mkdir.llel"},
		Run: func() error {
			args := os.Args[1:]
			parents := false
			var targets []string

			for _, arg := range args {
				if arg == "-p" || arg == "--parents" {
					parents = true
				} else if !strings.HasPrefix(arg, "-") {
					targets = append(targets, arg)
				}
			}

			if len(targets) > 0 && !parents {
				parents = true
			}

			for _, target := range targets {
				var err error
				if parents {
					err = os.MkdirAll(target, 0755)
				} else {
					err = os.Mkdir(target, 0755)
				}
				if err != nil {
					return fmt.Errorf("llels/os/mkdir: failed to create directory %s: %w", target, err)
				}
			}
			return nil
		},
	})

	// Touch creates empty files or updates existing timestamps (like touch).
	Touch = procs.Register(&procs.Proc{
		Name:    "llels/os/touch.llel",
		Aliases: []string{"shs/shos/touch.llel", "shos/touch.llel", "touch.llel"},
		Run: func() error {
			args := os.Args[1:]
			now := time.Now()
			for _, target := range args {
				if strings.HasPrefix(target, "-") {
					continue
				}

				if _, err := os.Stat(target); err == nil {
					if err := os.Chtimes(target, now, now); err != nil {
						return fmt.Errorf("llels/os/touch: failed to update timestamp on %s: %w", target, err)
					}
				} else if os.IsNotExist(err) {
					if dir := filepath.Dir(target); dir != "." && dir != "" {
						_ = os.MkdirAll(dir, 0755)
					}
					f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0644)
					if err != nil {
						return fmt.Errorf("llels/os/touch: failed to create %s: %w", target, err)
					}
					_ = f.Close()
				} else {
					return fmt.Errorf("llels/os/touch: failed to stat %s: %w", target, err)
				}
			}
			return nil
		},
	})

	// Cp copies files or directories recursively (like cp -r).
	Cp = procs.Register(&procs.Proc{
		Name:    "llels/os/cp.llel",
		Aliases: []string{"shs/shos/cp.llel", "shos/cp.llel", "cp.llel"},
		Run:     runCp,
	})

	// Mv moves or renames files or directories (like mv).
	Mv = procs.Register(&procs.Proc{
		Name:    "llels/os/mv.llel",
		Aliases: []string{"shs/shos/mv.llel", "shos/mv.llel", "mv.llel"},
		Run:     runMv,
	})
)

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
		return fmt.Errorf("llels/os/cp: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("llels/os/cp: target %s is not a directory", dst)
	}

	for _, src := range sources {
		targetDst := dst
		if isDstDir {
			targetDst = filepath.Join(dst, filepath.Base(src))
		}

		srcInfo, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("llels/os/cp: failed to stat source %s: %w", src, err)
		}

		if srcInfo.IsDir() {
			if !recursive {
				return fmt.Errorf("llels/os/cp: -r not specified; omitting directory %s", src)
			}
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("llels/os/cp: failed to copy directory %s to %s: %w", src, targetDst, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("llels/os/cp: failed to copy %s to %s: %w", src, targetDst, err)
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
	return nil
}

func copyDir(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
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
				return err
			}
			if err := copyFile(srcPath, dstPath, info.Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

func runMv() error {
	args := os.Args[1:]
	var paths []string

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			// ignore flags
		} else {
			paths = append(paths, arg)
		}
	}

	if len(paths) < 2 {
		return fmt.Errorf("llels/os/mv: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("llels/os/mv: target %s is not a directory", dst)
	}

	for _, src := range sources {
		targetDst := dst
		if isDstDir {
			targetDst = filepath.Join(dst, filepath.Base(src))
		}

		err := os.Rename(src, targetDst)
		if err == nil {
			continue
		}

		srcInfo, statErr := os.Stat(src)
		if statErr != nil {
			return fmt.Errorf("llels/os/mv: failed to stat source %s: %w", src, statErr)
		}

		if srcInfo.IsDir() {
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("llels/os/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.RemoveAll(src); err != nil {
				return fmt.Errorf("llels/os/mv: fallback remove failed on %s: %w", src, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("llels/os/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.Remove(src); err != nil {
				return fmt.Errorf("llels/os/mv: fallback remove failed on %s: %w", src, err)
			}
		}
	}
	return nil
}
