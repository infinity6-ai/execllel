package procs

// SetExitFuncForTesting allows tests to intercept os.Exit calls during Init() testing.
func SetExitFuncForTesting(fn func(int)) func() {
	orig := exitFunc
	exitFunc = fn
	return func() {
		exitFunc = orig
	}
}
