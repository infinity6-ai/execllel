package shsos

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/infinity6-ai/execllel/procs"
)

// Touch creates empty files or updates existing timestamps (like touch).
var Touch = procs.Register(&procs.Proc{
	Name: "shs/os/touch.llel",
	Run: func() error {
		args := os.Args[1:]
		now := time.Now()
		for _, target := range args {
			if strings.HasPrefix(target, "-") {
				continue
			}

			if _, err := os.Stat(target); err == nil {
				if err := os.Chtimes(target, now, now); err != nil {
					return fmt.Errorf("shs/os/touch: failed to update timestamp on %s: %w", target, err)
				}
			} else if os.IsNotExist(err) {
				if dir := filepath.Dir(target); dir != "." && dir != "" {
					_ = os.MkdirAll(dir, os.ModePerm)
				}
				f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0666)
				if err != nil {
					return fmt.Errorf("shs/os/touch: failed to create %s: %w", target, err)
				}
				_ = f.Close()
			} else {
				return fmt.Errorf("shs/os/touch: failed to stat %s: %w", target, err)
			}
		}
		return nil
	},
})
