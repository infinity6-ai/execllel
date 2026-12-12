package shsgo

// Register ensures that all virtual procs in the shsgo package are initialized and registered.
func Register() {
	_ = WorkInit
}
