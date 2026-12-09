package shsos

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/infinity6-ai/execllel/must"
	"github.com/infinity6-ai/execllel/procs"
	"github.com/spf13/pflag"
)

// Clean recursively finds and removes files or directories matching given names or glob patterns.
var Clean = procs.Register(&procs.Proc{
	Name: "shs/os/clean.llel",
	Run: must.Catch(func() {
		fsSet := pflag.NewFlagSet("clean", pflag.ContinueOnError)
		dir := fsSet.StringP("dir", "C", ".", "Root directory to search and clean from")
		dryRun := fsSet.BoolP("dry-run", "n", false, "Print matching files without deleting")
		verbose := fsSet.BoolP("verbose", "v", false, "Print deleted files")
		must.Must(fsSet.Parse(os.Args[1:]))

		patterns := fsSet.Args()
		if len(patterns) == 0 {
			must.Must(fmt.Errorf("shs/os/clean: at least one pattern or name argument is required"))
		}

		must.Must(filepath.WalkDir(*dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			// Skip traversing into .git directories
			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			if path == *dir {
				return nil
			}

			name := d.Name()
			rel, _ := filepath.Rel(*dir, path)

			for _, pattern := range patterns {
				var matched bool
				if strings.Contains(pattern, "/") || strings.Contains(pattern, string(filepath.Separator)) {
					matched, _ = filepath.Match(filepath.FromSlash(pattern), rel)
				} else {
					matched, _ = filepath.Match(pattern, name)
				}

				if matched || name == pattern {
					if *verbose || *dryRun {
						fmt.Printf("clean: %s\n", path)
					}
					if !*dryRun {
						must.Must(os.RemoveAll(path))
					}
					if d.IsDir() {
						return filepath.SkipDir
					}
					break
				}
			}
			return nil
		}))
	}),
})
