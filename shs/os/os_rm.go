package shsos

import (
	"fmt"
	"os"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

// Rm removes files or directories recursively (like rm -rf).
var Rm = procs.Register(&procs.Proc{
	Name: "shs/os/rm.llel",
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
				return fmt.Errorf("shs/os/rm: failed to remove %s: %w", target, err)
			}
		}
		return nil
	},
})
