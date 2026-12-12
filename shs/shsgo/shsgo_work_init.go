package shsgo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/infinity6-ai/execllel/execz"
	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

// WorkInitOptions specifies parameters for work-init execution.
type WorkInitOptions struct {
	Dir      string   // Repository/project directory (defaults to ".")
	WorkFile string   // Path to target go.work file (defaults to <Dir>/go.work)
	Recreate bool     // If true, cleanly removes existing go.work before recreating
	Modules  []string // Explicit paths to module directories or go.mod files
}

// WorkInit manages go.work initialization, validation against external workspaces, and safe updates.
var WorkInit = procs.Register(&procs.Proc{
	Name: "shs/go/work-init.llel",
	Run: must.Catch(func() {
		fs := pflag.NewFlagSet("work-init", pflag.ContinueOnError)
		dir := fs.StringP("dir", "C", ".", "Path to repository/project directory")
		work := fs.StringP("work", "w", "", "Path to local go.work file (defaults to <dir>/go.work)")
		recreate := fs.Bool("recreate", false, "Cleanly remove existing go.work and recreate from scratch")
		must.Must(fs.Parse(os.Args[1:]))

		opts := WorkInitOptions{
			Dir:      *dir,
			WorkFile: *work,
			Recreate: *recreate,
			Modules:  fs.Args(),
		}
		must.Must(Execute(opts))
	}),
})

// Execute runs the work-init logic according to opts.
func Execute(opts WorkInitOptions) error {
	dir := opts.Dir
	if dir == "" {
		dir = "."
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve directory %s: %w", dir, err)
	}

	workFile := opts.WorkFile
	if workFile == "" {
		workFile = filepath.Join(absDir, "go.work")
	}
	absWorkFile, err := filepath.Abs(workFile)
	if err != nil {
		return fmt.Errorf("failed to resolve go.work file path %s: %w", workFile, err)
	}
	workDir := filepath.Dir(absWorkFile)

	expectedDirs, err := resolveModuleDirs(absDir, opts.Modules)
	if err != nil {
		return fmt.Errorf("failed resolving modules: %w", err)
	}
	if len(expectedDirs) == 0 {
		return fmt.Errorf("no Go modules found or specified for %s", absDir)
	}

	activeGoWork, err := detectActiveGoWork(absDir)
	if err != nil {
		return fmt.Errorf("failed to detect active GOWORK: %w", err)
	}

	isExternal := activeGoWork != "" && activeGoWork != "off" && filepath.Clean(activeGoWork) != filepath.Clean(absWorkFile)
	if isExternal {
		return validateExternalWorkspace(absDir, activeGoWork, expectedDirs)
	}

	return updateLocalWorkspace(workDir, absWorkFile, expectedDirs, opts.Recreate)
}

func resolveModuleDirs(baseDir string, modules []string) ([]string, error) {
	if len(modules) == 0 {
		return discoverModuleDirs(baseDir)
	}

	var dirs []string
	seen := make(map[string]bool)
	for _, m := range modules {
		target := m
		if !filepath.IsAbs(target) {
			target = filepath.Join(baseDir, target)
		}
		target = filepath.Clean(target)

		if filepath.Base(target) == "go.mod" {
			target = filepath.Dir(target)
		} else if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
			target = filepath.Dir(target)
		}

		if !seen[target] {
			seen[target] = true
			dirs = append(dirs, target)
		}
	}
	return dirs, nil
}

func discoverModuleDirs(baseDir string) ([]string, error) {
	var dirs []string
	err := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if (strings.HasPrefix(name, ".") && path != baseDir) || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
		}
		if !d.IsDir() && d.Name() == "go.mod" {
			dirs = append(dirs, filepath.Dir(path))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed discovering go.mod files in %s: %w", baseDir, err)
	}
	return dirs, nil
}

func detectActiveGoWork(dir string) (string, error) {
	cmd := execz.Cmd("go", "env", "GOWORK").Dir(dir).Capture()
	res := cmd.Run()
	if !res.IsSuccess() {
		return "", fmt.Errorf("go env GOWORK failed: %v", res.Err)
	}
	out := strings.TrimSpace(res.StdoutString())
	return out, nil
}

func validateExternalWorkspace(dir string, activeGoWork string, expectedDirs []string) error {
	inWorkspace := make(map[string]bool)

	if parsed, err := parseWorkfileUseDirs(activeGoWork); err == nil {
		for _, d := range parsed {
			inWorkspace[filepath.Clean(d)] = true
		}
	}

	listCmd := execz.Cmd("go", "list", "-m", "-f", "{{.Dir}}").Dir(dir).Capture()
	listRes := listCmd.Run()
	if listRes.IsSuccess() {
		for _, line := range strings.Split(listRes.StdoutString(), "\n") {
			t := strings.TrimSpace(line)
			if t != "" {
				inWorkspace[filepath.Clean(t)] = true
			}
		}
	}

	var missing []string
	for _, exp := range expectedDirs {
		cleanExp := filepath.Clean(exp)
		if !inWorkspace[cleanExp] {
			rel, err := filepath.Rel(dir, cleanExp)
			if err != nil || strings.HasPrefix(rel, "..") {
				missing = append(missing, cleanExp)
			} else if rel == "." {
				missing = append(missing, ".")
			} else {
				missing = append(missing, "./"+rel)
			}
		}
	}

	if len(missing) > 0 {
		return fmt.Errorf("external go.work at %s is active, but missing %d project module(s):\n  %s\nPlease add them with 'go work use' or disable external workspace (GOWORK=off)", activeGoWork, len(missing), strings.Join(missing, "\n  "))
	}

	fmt.Printf("ok: all %d project module(s) present in external workspace (%s)\n", len(expectedDirs), activeGoWork)
	return nil
}

func updateLocalWorkspace(workDir string, absWorkFile string, expectedDirs []string, recreate bool) error {
	if recreate {
		_ = os.Remove(absWorkFile)
		_ = os.Remove(absWorkFile + ".sum")
	}

	if _, err := os.Stat(absWorkFile); os.IsNotExist(err) {
		initCmd := execz.Cmd("go", "work", "init").Dir(workDir).Env("GOWORK", "off")
		res := initCmd.Run()
		if !res.IsSuccess() {
			return fmt.Errorf("failed to init go.work in %s: %v", workDir, res.Err)
		}
	}

	args := []string{"work", "use"}
	for _, exp := range expectedDirs {
		rel, err := filepath.Rel(workDir, exp)
		if err != nil {
			args = append(args, exp)
		} else if rel == "." {
			args = append(args, ".")
		} else if !strings.HasPrefix(rel, "..") {
			args = append(args, "./"+rel)
		} else {
			args = append(args, exp)
		}
	}

	useCmd := execz.Cmd("go", args...).Dir(workDir).Env("GOWORK", absWorkFile)
	res := useCmd.Run()
	if !res.IsSuccess() {
		return fmt.Errorf("go work use failed: %v", res.Err)
	}

	fmt.Printf("ok: updated %s with %d module(s)\n", absWorkFile, len(expectedDirs))
	return nil
}

func parseWorkfileUseDirs(workFilePath string) ([]string, error) {
	data, err := os.ReadFile(workFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.work at %s: %w", workFilePath, err)
	}

	workDir := filepath.Dir(workFilePath)
	var dirs []string
	lines := strings.Split(string(data), "\n")
	inUseBlock := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if idx := strings.Index(trimmed, "//"); idx != -1 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		if trimmed == "" {
			continue
		}

		if inUseBlock {
			if trimmed == ")" {
				inUseBlock = false
				continue
			}
			p := strings.Trim(trimmed, `"`)
			if !filepath.IsAbs(p) {
				p = filepath.Join(workDir, p)
			}
			dirs = append(dirs, filepath.Clean(p))
			continue
		}

		if trimmed == "use (" {
			inUseBlock = true
			continue
		}

		if strings.HasPrefix(trimmed, "use ") {
			rest := strings.TrimSpace(strings.TrimPrefix(trimmed, "use"))
			if rest != "(" {
				p := strings.Trim(rest, `"`)
				if !filepath.IsAbs(p) {
					p = filepath.Join(workDir, p)
				}
				dirs = append(dirs, filepath.Clean(p))
			}
		}
	}
	return dirs, nil
}
