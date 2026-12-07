package errutil_test

import (
	"errors"
	"testing"

	"github.com/infinity6-ai/execllel/internal/errutil"
	"github.com/stretchr/testify/require"
)

func TestUnitErrutil_Check(t *testing.T) {
	type testScenario struct {
		err       error
		wantPanic bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			require.PanicsWithValue(t, s.err, func() {
				errutil.Check(s.err)
			})
			return
		}

		require.NotPanics(t, func() {
			errutil.Check(s.err)
		})
	}

	t.Run("Nil error does not panic", func(t *testing.T) {
		check(t, testScenario{
			err:       nil,
			wantPanic: false,
		})
	})

	t.Run("Non-nil error panics with given error", func(t *testing.T) {
		check(t, testScenario{
			err:       errors.New("fatal check failure"),
			wantPanic: true,
		})
	})
}

func TestUnitErrutil_Checkf(t *testing.T) {
	type testScenario struct {
		err         error
		format      string
		args        []any
		wantPanic   bool
		panicSubstr string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			var caught any
			require.Panics(t, func() {
				defer func() {
					if r := recover(); r != nil {
						caught = r
						panic(r)
					}
				}()
				errutil.Checkf(s.err, s.format, s.args...)
			})
			caughtErr, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, caughtErr.Error(), s.panicSubstr)
			require.True(t, errors.Is(caughtErr, s.err))
			return
		}

		require.NotPanics(t, func() {
			errutil.Checkf(s.err, s.format, s.args...)
		})
	}

	t.Run("Nil error does not panic", func(t *testing.T) {
		check(t, testScenario{
			err:       nil,
			format:    "failed with %s",
			args:      []any{"context"},
			wantPanic: false,
		})
	})

	t.Run("Non-nil error formats and wraps original error", func(t *testing.T) {
		origErr := errors.New("underlying cause")
		check(t, testScenario{
			err:         origErr,
			format:      "failed processing item %d",
			args:        []any{42},
			wantPanic:   true,
			panicSubstr: "failed processing item 42: underlying cause",
		})
	})
}

func TestUnitErrutil_Must(t *testing.T) {
	type testScenario struct {
		val       string
		err       error
		wantPanic bool
		wantVal   string
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			require.PanicsWithValue(t, s.err, func() {
				_ = errutil.Must(s.val, s.err)
			})
			return
		}

		var got string
		require.NotPanics(t, func() {
			got = errutil.Must(s.val, s.err)
		})
		require.Equal(t, s.wantVal, got)
	}

	t.Run("Must returns value when error is nil", func(t *testing.T) {
		check(t, testScenario{
			val:       "success-val",
			err:       nil,
			wantPanic: false,
			wantVal:   "success-val",
		})
	})

	t.Run("Must panics when error is non-nil", func(t *testing.T) {
		check(t, testScenario{
			val:       "ignored-val",
			err:       errors.New("must-fail"),
			wantPanic: true,
		})
	})
}

func TestUnitErrutil_Must2(t *testing.T) {
	type testScenario struct {
		v1        string
		v2        int
		err       error
		wantPanic bool
		wantV1    string
		wantV2    int
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			require.PanicsWithValue(t, s.err, func() {
				_, _ = errutil.Must2(s.v1, s.v2, s.err)
			})
			return
		}

		var got1 string
		var got2 int
		require.NotPanics(t, func() {
			got1, got2 = errutil.Must2(s.v1, s.v2, s.err)
		})
		require.Equal(t, s.wantV1, got1)
		require.Equal(t, s.wantV2, got2)
	}

	t.Run("Must2 returns both values when error is nil", func(t *testing.T) {
		check(t, testScenario{
			v1:        "hello",
			v2:        100,
			err:       nil,
			wantPanic: false,
			wantV1:    "hello",
			wantV2:    100,
		})
	})

	t.Run("Must2 panics when error is non-nil", func(t *testing.T) {
		check(t, testScenario{
			v1:        "hello",
			v2:        100,
			err:       errors.New("must2-fail"),
			wantPanic: true,
		})
	})
}
