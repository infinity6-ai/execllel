package llels

import (
	llelgit "github.com/infinity6-ai/execllel/llels/git"
	llelos "github.com/infinity6-ai/execllel/llels/os"
)

var (
	// OS utilities (llels/os)
	Rm    = llelos.Rm
	Mkdir = llelos.Mkdir
	Touch = llelos.Touch
	Cp    = llelos.Cp
	Mv    = llelos.Mv

	// Git utilities (llels/git)
	TagExists = llelgit.TagExists
)
