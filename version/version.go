package version

var customVersion string

// Version returns the current component version string, or customVersion if injected at build time via ldflags.
func Version() string {
	if customVersion != "" {
		return customVersion
	}
	return "v0.0.24"
}

// SetCustomVersion sets an in-memory custom version override (primarily for testing and custom wrappers).
func SetCustomVersion(v string) {
	customVersion = v
}
