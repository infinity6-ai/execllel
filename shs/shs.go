package shs

import (
	shsgit "github.com/infinity6-ai/execllel/shs/git"
	shsos "github.com/infinity6-ai/execllel/shs/os"
)

var (
	// OS utilities (shs/os)
	Rm    = shsos.Rm
	Mkdir = shsos.Mkdir
	Touch = shsos.Touch
	Cp    = shsos.Cp
	Mv    = shsos.Mv

	// Git utilities (shs/git)
	TagExists = shsgit.TagExists
)
