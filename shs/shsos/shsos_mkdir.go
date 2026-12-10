package shsos

import (
	"fmt"
	"os"
	"strings"

	"github.com/infinity6-ai/execllel/procs"
)

// Mkdir creates directories with parent hierarchy (like mkdir -p).
var Mkdir = procs.Register(&procs.Proc{
	Name: "shs/os/mkdir.llel",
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
				err = os.MkdirAll(target, os.ModePerm)
			} else {
				err = os.Mkdir(target, os.ModePerm)
			}
			if err != nil {
				return fmt.Errorf("shs/os/mkdir: failed to create directory %s: %w", target, err)
			}
		}
		return nil
	},
})
