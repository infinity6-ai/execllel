package shsos

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

// Mv moves or renames files or directories (like mv).
var Mv = procs.Register(&procs.Proc{
	Name: "shs/os/mv.llel",
	Run:  runMv,
})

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
		return fmt.Errorf("shs/os/mv: missing file operand (expected <src> <dst>)")
	}

	dst := paths[len(paths)-1]
	sources := paths[:len(paths)-1]

	dstInfo, dstErr := os.Stat(dst)
	isDstDir := dstErr == nil && dstInfo.IsDir()

	if len(sources) > 1 && !isDstDir {
		return fmt.Errorf("shs/os/mv: target %s is not a directory", dst)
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
			return fmt.Errorf("shs/os/mv: failed to stat source %s: %w", src, statErr)
		}

		if srcInfo.IsDir() {
			if err := copyDir(src, targetDst); err != nil {
				return fmt.Errorf("shs/os/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.RemoveAll(src); err != nil {
				return fmt.Errorf("shs/os/mv: fallback remove failed on %s: %w", src, err)
			}
		} else {
			if err := copyFile(src, targetDst, srcInfo.Mode()); err != nil {
				return fmt.Errorf("shs/os/mv: fallback copy failed from %s to %s: %w", src, targetDst, err)
			}
			if err := os.Remove(src); err != nil {
				return fmt.Errorf("shs/os/mv: fallback remove failed on %s: %w", src, err)
			}
		}
	}
	return nil
}
