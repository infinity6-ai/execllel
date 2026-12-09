package shs

import (
	_ "github.com/infinity6-ai/execllel/shs/shsgit"
	_ "github.com/infinity6-ai/execllel/shs/shsos"
)

// Register ensures that all virtual procs under the shs suite (shsos, shsgit)
// are initialized and registered into procs.DefaultRegistry().
func Register() {}
