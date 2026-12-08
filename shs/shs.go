package shs

import (
	shsgit "github.com/infinity6-ai/execllel/shs/shsgit"
	shsos "github.com/infinity6-ai/execllel/shs/shsos"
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
