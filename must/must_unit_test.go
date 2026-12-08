package must_test

import (
	"errors"
	"testing"

	"github.com/infinity6-ai/execllel/must"
	"github.com/stretchr/testify/require"
)

func TestUnitMust_Must(t *testing.T) {
	type testScenario struct {
		err       error
		wantPanic bool
	}

	check := func(t *testing.T, s testScenario) {
		t.Helper()

		if s.wantPanic {
			require.PanicsWithValue(t, s.err, func() {
				must.Must(s.err)
			})
			return
		}

		require.NotPanics(t, func() {
			must.Must(s.err)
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
			err:       errors.New("fatal must failure"),
			wantPanic: true,
		})
	})
}

func TestUnitMust_Mustf(t *testing.T) {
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
				must.Mustf(s.err, s.format, s.args...)
			})
			caughtErr, ok := caught.(error)
			require.True(t, ok)
			require.Contains(t, caughtErr.Error(), s.panicSubstr)
			require.True(t, errors.Is(caughtErr, s.err))
			return
		}

		require.NotPanics(t, func() {
			must.Mustf(s.err, s.format, s.args...)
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

func TestUnitMust_Must1(t *testing.T) {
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
				_ = must.Must1(s.val, s.err)
			})
			return
		}

		var got string
		require.NotPanics(t, func() {
			got = must.Must1(s.val, s.err)
		})
		require.Equal(t, s.wantVal, got)
	}

	t.Run("Must1 returns value when error is nil", func(t *testing.T) {
		check(t, testScenario{
			val:       "success-val",
			err:       nil,
			wantPanic: false,
			wantVal:   "success-val",
		})
	})

	t.Run("Must1 panics when error is non-nil", func(t *testing.T) {
		check(t, testScenario{
			val:       "ignored-val",
			err:       errors.New("must-fail"),
			wantPanic: true,
		})
	})
}

func TestUnitMust_Must2(t *testing.T) {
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
				_, _ = must.Must2(s.v1, s.v2, s.err)
			})
			return
		}

		var got1 string
		var got2 int
		require.NotPanics(t, func() {
			got1, got2 = must.Must2(s.v1, s.v2, s.err)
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
			v1:        "ignored",
			v2:        -1,
			err:       errors.New("must2-fail"),
			wantPanic: true,
		})
	})
}

func TestUnitMust_Val(t *testing.T) {
	val := must.Val("my-val", nil)
	require.Equal(t, "my-val", val)

	require.Panics(t, func() {
		_ = must.Val("val", errors.New("err"))
	})
}

func TestUnitMust_Void(t *testing.T) {
	t.Run("Void panics when inner function returns error", func(t *testing.T) {
		errFn := func() error {
			return errors.New("boom")
		}
		voidFn := must.Void(errFn)
		require.Panics(t, voidFn)
	})

	t.Run("Void succeeds when inner function returns nil", func(t *testing.T) {
		nilFn := func() error {
			return nil
		}
		voidFn := must.Void(nilFn)
		require.NotPanics(t, voidFn)
	})
}

func TestUnitMust_Catch(t *testing.T) {
	t.Run("Catch recovers panic as error", func(t *testing.T) {
		panicFn := func() {
			panic(errors.New("caught-error"))
		}
		errFn := must.Catch(panicFn)
		err := errFn()
		require.Error(t, err)
		require.Contains(t, err.Error(), "caught-error")
	})

	t.Run("Catch returns nil when no panic occurs", func(t *testing.T) {
		okFn := func() {}
		errFn := must.Catch(okFn)
		require.NoError(t, errFn())
	})
}
