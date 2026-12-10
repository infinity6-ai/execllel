package shsos

// Register ensures that all virtual procs in the shsos package are initialized and registered.
func Register() {
	_ = Rm
	_ = Mkdir
	_ = Touch
	_ = Cp
	_ = Mv
	_ = Clean
	_ = Chmod
}
