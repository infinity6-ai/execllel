package shs

import (
	"github.com/infinity6-ai/execllel/procs"
	"github.com/infinity6-ai/execllel/shs/shsgit"
	"github.com/infinity6-ai/execllel/shs/shsgo"
	"github.com/infinity6-ai/execllel/shs/shsos"
)

// Register ensures that all virtual procs across the shs suite (shsos, shsgit, shsgo) are registered.
func Register() {
	shsos.Register()
	shsgit.Register()
	shsgo.Register()
}

// Init registers all shs virtual procs and runs procs.Init().
// It returns true if a virtual proc was intercepted and executed in the current process.
// It should be invoked at the top of main() or TestMain():
//
//	func main() {
//	    if shs.Init() {
//	        return
//	    }
//	    // ...
//	}
func Init() bool {
	Register()
	return procs.Init()
}
