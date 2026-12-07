package errutil

import (
	"fmt"
)

// Check panics if err is not nil.
func Check(err error) {
	if err != nil {
		panic(err)
	}
}

// Checkf panics with a formatted error if err is not nil, wrapping the original error.
func Checkf(err error, format string, args ...any) {
	if err != nil {
		panic(fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err))
	}
}

// Must returns val if err is nil, or panics with err if err is not nil.
func Must[T any](val T, err error) T {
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
