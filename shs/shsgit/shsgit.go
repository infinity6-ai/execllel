package shsgit

// Register ensures that all virtual procs in the shsgit package are initialized and registered.
func Register() {
	_ = TagExists
	_ = PorcelainCheck
	_ = UpstreamCheck
	_ = Release
}
