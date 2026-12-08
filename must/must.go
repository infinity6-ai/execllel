package must

import (
	"fmt"
)

// Must panics if err is not nil.
func Must(err error) {
	if err != nil {
		panic(err)
	}
}

// Mustf panics with a formatted error if err is not nil, wrapping the original error.
func Mustf(err error, format string, args ...any) {
	if err != nil {
		panic(fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err))
	}
}

// Must1 returns val if err is nil, or panics with err if err is not nil.
func Must1[T any](val T, err error) T {
	if err != nil {
		panic(err)
	}
	return val
}

// Must2 returns (v1, v2) if err is nil, or panics with err if err is not nil.
func Must2[T1, T2 any](v1 T1, v2 T2, err error) (T1, T2) {
	if err != nil {
		panic(err)
	}
	return v1, v2
}

// Val is an alias for Must1, returning val if err is nil or panicking with err.
func Val[T any](val T, err error) T {
	return Must1(val, err)
}

// Void converts an error-returning function func() error into a void func() that panics if err != nil.
func Void(fn func() error) func() {
	return func() {
		Must(fn())
	}
}

// Catch converts a void function func() (which panics on error) into an error-returning function func() error,
// recovering any panic and returning it as an error.
func Catch(fn func()) func() error {
	return func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				if e, ok := r.(error); ok {
					err = e
				} else {
					err = fmt.Errorf("%v", r)
				}
			}
		}()
		fn()
		return nil
	}
}
