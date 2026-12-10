package shsos

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

// Chmod changes file mode permissions of files or directories (like chmod).
var Chmod = procs.Register(&procs.Proc{
	Name: "shs/os/chmod.llel",
	Run:  runChmod,
})

func runChmod() error {
	args := os.Args[1:]
	var recursive bool
	var modeStr string
	var targets []string
	stopFlags := false

	for _, arg := range args {
		if !stopFlags && arg == "--" {
			stopFlags = true
			continue
		}
		if !stopFlags && (arg == "-R" || arg == "--recursive") {
			recursive = true
			continue
		}
		if modeStr == "" {
			modeStr = arg
			continue
		}
		targets = append(targets, arg)
	}

	if modeStr == "" || len(targets) == 0 {
		return fmt.Errorf("shs/os/chmod: missing operand (expected [OPTIONS] MODE FILE...)")
	}

	modifier, err := parseModeModifier(modeStr)
	if err != nil {
		return err
	}

	for _, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			return fmt.Errorf("shs/os/chmod: failed to stat %s: %w", target, err)
		}

		if !recursive || !info.IsDir() {
			newMode := modifier(info.Mode().Perm())
			if err := os.Chmod(target, newMode); err != nil {
				return fmt.Errorf("shs/os/chmod: failed to chmod %s: %w", target, err)
			}
			continue
		}

		type dirChmod struct {
			path string
			mode os.FileMode
		}
		var dirList []dirChmod

		err = filepath.WalkDir(target, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			entryInfo, err := d.Info()
			if err != nil {
				return fmt.Errorf("failed to get info for %s: %w", path, err)
			}
			newMode := modifier(entryInfo.Mode().Perm())
			if d.IsDir() {
				dirList = append(dirList, dirChmod{path: path, mode: newMode})
			} else {
				if err := os.Chmod(path, newMode); err != nil {
					return fmt.Errorf("failed to chmod file %s: %w", path, err)
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("shs/os/chmod: recursive chmod failed on %s: %w", target, err)
		}

		// Apply directory permissions bottom-up to prevent traversal restriction errors
		for i := len(dirList) - 1; i >= 0; i-- {
			if err := os.Chmod(dirList[i].path, dirList[i].mode); err != nil {
				return fmt.Errorf("shs/os/chmod: failed to chmod directory %s: %w", dirList[i].path, err)
			}
		}
	}
	return nil
}

func parseModeModifier(modeStr string) (func(os.FileMode) os.FileMode, error) {
	if isOctalString(modeStr) {
		val, err := strconv.ParseUint(modeStr, 8, 32)
		if err == nil && val <= 0777 {
			target := os.FileMode(val)
			return func(_ os.FileMode) os.FileMode {
				return target
			}, nil
		}
	}

	clauses := strings.Split(modeStr, ",")
	var transforms []func(os.FileMode) os.FileMode

	for _, clause := range clauses {
		opIdx := strings.IndexAny(clause, "+-=")
		if opIdx == -1 {
			return nil, fmt.Errorf("shs/os/chmod: invalid mode %q", modeStr)
		}

		whoStr := clause[:opIdx]
		op := clause[opIdx]
		permStr := clause[opIdx+1:]

		var whoMask os.FileMode
		var applyU, applyG, applyO bool
		if whoStr == "" {
			applyU, applyG, applyO = true, true, true
			whoMask = 0777 &^ getProcessUmask()
		} else if strings.ContainsRune(whoStr, 'a') {
			applyU, applyG, applyO = true, true, true
			whoMask = 0777
		} else {
			for _, ch := range whoStr {
				switch ch {
				case 'u':
					applyU = true
					whoMask |= 0700
				case 'g':
					applyG = true
					whoMask |= 0070
				case 'o':
					applyO = true
					whoMask |= 0007
				default:
					return nil, fmt.Errorf("shs/os/chmod: invalid target %q in mode %q", string(ch), modeStr)
				}
			}
		}

		var permBits os.FileMode
		for _, ch := range permStr {
			switch ch {
			case 'r':
				if applyU {
					permBits |= 0400
				}
				if applyG {
					permBits |= 0040
				}
				if applyO {
					permBits |= 0004
				}
			case 'w':
				if applyU {
					permBits |= 0200
				}
				if applyG {
					permBits |= 0020
				}
				if applyO {
					permBits |= 0002
				}
			case 'x':
				if applyU {
					permBits |= 0100
				}
				if applyG {
					permBits |= 0010
				}
				if applyO {
					permBits |= 0001
				}
			default:
				return nil, fmt.Errorf("shs/os/chmod: invalid permission %q in mode %q", string(ch), modeStr)
			}
		}

		if whoStr == "" {
			permBits &^= getProcessUmask()
		}

		switch op {
		case '+':
			transforms = append(transforms, func(m os.FileMode) os.FileMode {
				return m | permBits
			})
		case '-':
			transforms = append(transforms, func(m os.FileMode) os.FileMode {
				return m &^ permBits
			})
		case '=':
			transforms = append(transforms, func(m os.FileMode) os.FileMode {
				return (m &^ whoMask) | permBits
			})
		}
	}

	return func(current os.FileMode) os.FileMode {
		perm := current.Perm()
		for _, fn := range transforms {
			perm = fn(perm)
		}
		return perm
	}, nil
}

func isOctalString(s string) bool {
	if len(s) == 0 || len(s) > 4 {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '7' {
			return false
		}
	}
	return true
}
