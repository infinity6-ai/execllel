package shos

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/execllel"
	"github.com/infinity6-ai/execllel/execpool"
	"github.com/infinity6-ai/execllel/procs"
)

// Proc represents a standard OS shell virtual program in shos.
type Proc struct {
	*procs.Proc
	Name string
}

// Cmd submits this virtual program to the runner and returns the Job handle.
// If any argument starts with "id:", it is recognized as the command ID.
func (p Proc) Cmd(r *execllel.Runner, args ...string) *execpool.Job {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return r.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return r.Cmd(p.Name, args...)
}

// Command returns an unsubmitted execpool.Command configured for this virtual program.
// If any argument starts with "id:", it is recognized as the command ID.
func (p Proc) Command(args ...string) execpool.Command {
	var id string
	var cleanArgs []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "id:") {
			id = arg
		} else {
			cleanArgs = append(cleanArgs, arg)
		}
	}
	if id != "" {
		return execpool.Cmd(id, append([]string{p.Name}, cleanArgs...)...)
	}
	return execpool.Cmd(p.Name, args...)
}

var (
	// Rm removes files or directories (like rm -rf).
	Rm Proc

	// Mkdir creates directories (like mkdir -p).
	Mkdir Proc

	// Touch creates empty files or updates timestamps (like touch).
	Touch Proc

	// Cp copies files or directories recursively (like cp -r).
	Cp Proc

	// Mv moves or renames files or directories (like mv).
	Mv Proc
)

func register(name string, main procs.MainFunc) Proc {
	p := procs.New(name, main)
	return Proc{
		Proc: p,
		Name: name,
	}
}

func init() {
	Rm = register("shs/shos/rm.llel", runRm)
	procs.New("shos/rm.llel", runRm)

	Mkdir = register("shs/shos/mkdir.llel", runMkdir)
	procs.New("shos/mkdir.llel", runMkdir)

	Touch = register("shs/shos/touch.llel", runTouch)
	procs.New("shos/touch.llel", runTouch)

	Cp = register("shs/shos/cp.llel", runCp)
	procs.New("shos/cp.llel", runCp)

	Mv = register("shs/shos/mv.llel", runMv)
	procs.New("shos/mv.llel", runMv)
}

func runRm() error {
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

		if err != nil && !force {
			if !os.IsNotExist(err) {
				return fmt.Errorf("shos/rm: failed to remove %s: %w", target, err)
			}
		}
	}
	return nil
}

func runMkdir() error {
	args := os.Args[1:]
	parents := false
	var targets []string

	for _, arg := range args {
		if arg == "-p" || arg == "--parents" {
			parents = true
		} else if strings.HasPrefix(arg, "-") {
			// ignore unknown flags
		} else {
			targets = append(targets, arg)
		}
	}

	// Default to parents=true if not specified, since in build pipelines mkdir is almost always mkdir -p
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
			return fmt.Errorf("shos/mkdir: failed to create directory %s: %w", target, err)
		}
	}
	return nil
}

func runTouch() error {
	args := os.Args[1:]
	now := time.Now()

	for _, target := range args {
		if strings.HasPrefix(target, "-") {
			continue
		}

		if _, err := os.Stat(target); err == nil {
			if err := os.Chtimes(target, now, now); err != nil {
				return fmt.Errorf("shos/touch: failed to update timestamp on %s: %w", target, err)
			}
		} else if os.IsNotExist(err) {
			if dir := filepath.Dir(target); dir != "." && dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return fmt.Errorf("shos/touch: failed to create parent directory for %s: %w", target, err)
				}
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				return fmt.Errorf("shos/touch: failed to create %s: %w", target, err)
			}
			_ = f.Close()
		} else {
			return fmt.Errorf("shos/touch: failed to stat %s: %w", target, err)
		}
	}
	return nil
}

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
		return fmt.Errorf("shos/cp: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("shos/cp: target %s is not a directory", dst)
	}

	for _, src := range sources {
		targetDst := dst
		if isDstDir {
			targetDst = filepath.Join(dst, filepath.Base(src))
		}

		srcInfo, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("shos/cp: failed to stat source %s: %w", src, err)
		}

		if srcInfo.IsDir() {
			if !recursive {
				return fmt.Errorf("shos/cp: -r not specified; omitting directory %s", src)
			}
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("shos/cp: failed to copy directory %s to %s: %w", src, targetDst, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("shos/cp: failed to copy %s to %s: %w", src, targetDst, err)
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
		return fmt.Errorf("shos/mv: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("shos/mv: target %s is not a directory", dst)
	}

	for _, src := range sources {
		targetDst := dst
		if isDstDir {
			targetDst = filepath.Join(dst, filepath.Base(src))
		}

		// First try standard os.Rename (atomic on same filesystem)
		err := os.Rename(src, targetDst)
		if err == nil {
			continue
		}

		// Fallback for cross-device moves: copy + remove
		srcInfo, statErr := os.Stat(src)
		if statErr != nil {
			return fmt.Errorf("shos/mv: failed to stat source %s: %w", src, statErr)
		}

		if srcInfo.IsDir() {
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("shos/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.RemoveAll(src); err != nil {
				return fmt.Errorf("shos/mv: fallback remove failed on %s: %w", src, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("shos/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.Remove(src); err != nil {
				return fmt.Errorf("shos/mv: fallback remove failed on %s: %w", src, err)
			}
		}
	}
	return nil
}
