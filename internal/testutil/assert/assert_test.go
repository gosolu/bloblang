package assert_test

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/gosolu/bloblang/internal/testutil/assert"
)

type mockT struct {
	failed  bool
	helpers int
	msgs    []string
}

func (m *mockT) Errorf(format string, args ...any) {
	m.failed = true
	m.msgs = append(m.msgs, fmt.Sprintf(format, args...))
}

func (m *mockT) Helper() {
	m.helpers++
}

func (m *mockT) lastMsg() string {
	if len(m.msgs) == 0 {
		return ""
	}
	return m.msgs[len(m.msgs)-1]
}

func checkPass(t *testing.T, name string, fn func(mt *mockT) bool) {
	t.Helper()
	mt := &mockT{}
	ok := fn(mt)
	if !ok || mt.failed {
		t.Errorf("%s: expected pass, got ok=%v failed=%v msg=%q", name, ok, mt.failed, mt.lastMsg())
	}
	if mt.helpers == 0 {
		t.Errorf("%s: expected Helper() to be called", name)
	}
}

func checkFail(t *testing.T, name string, fn func(mt *mockT) bool, substr string) {
	t.Helper()
	mt := &mockT{}
	ok := fn(mt)
	if ok || !mt.failed {
		t.Errorf("%s: expected failure, got ok=%v failed=%v", name, ok, mt.failed)
	}
	if substr != "" && !strings.Contains(mt.lastMsg(), substr) {
		t.Errorf("%s: expected message containing %q, got %q", name, substr, mt.lastMsg())
	}
	if mt.helpers == 0 {
		t.Errorf("%s: expected Helper() to be called", name)
	}
}

type customError struct{ msg string }

func (e *customError) Error() string { return e.msg }

func TestEqualAndNotEqual(t *testing.T) {
	checkPass(t, "Equal ints", func(mt *mockT) bool { return assert.Equal(mt, 42, 42) })
	checkPass(t, "Equal nil", func(mt *mockT) bool { return assert.Equal(mt, nil, nil) })
	checkPass(t, "Equal bytes", func(mt *mockT) bool { return assert.Equal(mt, []byte("abc"), []byte("abc")) })
	checkPass(t, "Equal nil bytes", func(mt *mockT) bool { return assert.Equal(mt, []byte(nil), []byte(nil)) })
	checkPass(t, "Equal maps", func(mt *mockT) bool {
		return assert.Equal(mt, map[string]int{"a": 1}, map[string]int{"a": 1})
	})

	checkFail(t, "Equal diff type", func(mt *mockT) bool { return assert.Equal(mt, int64(1), int(1)) }, "not equal")
	checkFail(t, "Equal nil vs empty bytes", func(mt *mockT) bool { return assert.Equal(mt, []byte(nil), []byte{}) }, "not equal")
	checkFail(t, "Equal nil vs typed nil", func(mt *mockT) bool { return assert.Equal(mt, nil, (*int)(nil)) }, "not equal")
	checkFail(t, "Equal funcs rejected", func(mt *mockT) bool { return assert.Equal(mt, func() {}, func() {}) }, "cannot compare functions")

	checkPass(t, "NotEqual", func(mt *mockT) bool { return assert.NotEqual(mt, 1, 2) })
	checkFail(t, "NotEqual same", func(mt *mockT) bool { return assert.NotEqual(mt, "a", "a") }, "should not be equal")
	checkFail(t, "NotEqual funcs rejected", func(mt *mockT) bool { return assert.NotEqual(mt, func() {}, func() {}) }, "cannot compare functions")
}

func TestMsgAndArgsFormatting(t *testing.T) {
	checkFail(t, "single string with percent", func(mt *mockT) bool {
		return assert.True(mt, false, "literal %ZZ %Y")
	}, "message: literal %ZZ %Y")

	checkFail(t, "format string and args", func(mt *mockT) bool {
		return assert.True(mt, false, "iter %d: %q", 3, "foo")
	}, `message: iter 3: "foo"`)

	checkFail(t, "non-string single arg", func(mt *mockT) bool {
		return assert.True(mt, false, 123)
	}, "message: 123")
}

func TestSame(t *testing.T) {
	a := &customError{msg: "x"}
	b := &customError{msg: "x"}
	checkPass(t, "Same pointer", func(mt *mockT) bool { return assert.Same(mt, a, a) })
	checkFail(t, "Same different pointers", func(mt *mockT) bool { return assert.Same(mt, a, b) }, "not same pointer")
	checkFail(t, "Same non-pointer", func(mt *mockT) bool { return assert.Same(mt, 1, 1) }, "must be pointers")
	checkFail(t, "Same nil", func(mt *mockT) bool { return assert.Same(mt, nil, a) }, "must be pointers")
}

func TestTrueFalse(t *testing.T) {
	checkPass(t, "True", func(mt *mockT) bool { return assert.True(mt, true) })
	checkFail(t, "True fails", func(mt *mockT) bool { return assert.True(mt, false) }, "should be true")
	checkPass(t, "False", func(mt *mockT) bool { return assert.False(mt, false) })
	checkFail(t, "False fails", func(mt *mockT) bool { return assert.False(mt, true) }, "should be false")
}

func TestNilAndNotNil(t *testing.T) {
	var typedNilPtr *customError
	var typedNilSlice []string
	var typedNilMap map[string]int
	var typedNilFunc func()

	checkPass(t, "Nil untyped", func(mt *mockT) bool { return assert.Nil(mt, nil) })
	checkPass(t, "Nil typed ptr", func(mt *mockT) bool { return assert.Nil(mt, typedNilPtr) })
	checkPass(t, "Nil typed slice", func(mt *mockT) bool { return assert.Nil(mt, typedNilSlice) })
	checkPass(t, "Nil typed map", func(mt *mockT) bool { return assert.Nil(mt, typedNilMap) })
	checkPass(t, "Nil typed func", func(mt *mockT) bool { return assert.Nil(mt, typedNilFunc) })

	checkFail(t, "Nil zero int", func(mt *mockT) bool { return assert.Nil(mt, 0) }, "expected nil")
	checkFail(t, "Nil empty string", func(mt *mockT) bool { return assert.Nil(mt, "") }, "expected nil")
	checkFail(t, "Nil empty slice", func(mt *mockT) bool { return assert.Nil(mt, []string{}) }, "expected nil")

	checkPass(t, "NotNil int", func(mt *mockT) bool { return assert.NotNil(mt, 0) })
	checkPass(t, "NotNil ptr", func(mt *mockT) bool { return assert.NotNil(mt, &customError{}) })
	checkFail(t, "NotNil untyped", func(mt *mockT) bool { return assert.NotNil(mt, nil) }, "not to be nil")
	checkFail(t, "NotNil typed ptr", func(mt *mockT) bool { return assert.NotNil(mt, typedNilPtr) }, "not to be nil")
}

func TestEmptyAndNotEmpty(t *testing.T) {
	emptyStr := ""
	nonEmptyStr := "hi"
	var nilPtr *string

	checkPass(t, "Empty nil", func(mt *mockT) bool { return assert.Empty(mt, nil) })
	checkPass(t, "Empty string", func(mt *mockT) bool { return assert.Empty(mt, "") })
	checkPass(t, "Empty slice", func(mt *mockT) bool { return assert.Empty(mt, []int{}) })
	checkPass(t, "Empty map", func(mt *mockT) bool { return assert.Empty(mt, map[string]int{}) })
	checkPass(t, "Empty zero int", func(mt *mockT) bool { return assert.Empty(mt, 0) })
	checkPass(t, "Empty nil ptr", func(mt *mockT) bool { return assert.Empty(mt, nilPtr) })
	checkPass(t, "Empty ptr to empty", func(mt *mockT) bool { return assert.Empty(mt, &emptyStr) })
	checkPass(t, "Empty zero time", func(mt *mockT) bool { return assert.Empty(mt, time.Time{}) })

	checkFail(t, "Empty non-empty string", func(mt *mockT) bool { return assert.Empty(mt, "a") }, "should be empty")
	checkFail(t, "Empty ptr to non-empty", func(mt *mockT) bool { return assert.Empty(mt, &nonEmptyStr) }, "should be empty")

	checkPass(t, "NotEmpty slice", func(mt *mockT) bool { return assert.NotEmpty(mt, []int{1}) })
	checkFail(t, "NotEmpty empty slice", func(mt *mockT) bool { return assert.NotEmpty(mt, []int{}) }, "should not be empty")
}

func TestLen(t *testing.T) {
	checkPass(t, "Len string", func(mt *mockT) bool { return assert.Len(mt, "hello", 5) })
	checkPass(t, "Len slice", func(mt *mockT) bool { return assert.Len(mt, []int{1, 2}, 2) })
	checkPass(t, "Len array", func(mt *mockT) bool { return assert.Len(mt, [3]int{}, 3) })
	checkPass(t, "Len map", func(mt *mockT) bool { return assert.Len(mt, map[string]int{"a": 1}, 1) })
	checkPass(t, "Len chan", func(mt *mockT) bool { return assert.Len(mt, make(chan int, 2), 0) })

	checkFail(t, "Len mismatch", func(mt *mockT) bool { return assert.Len(mt, "abc", 4) }, "expected length 4, got 3")
	checkFail(t, "Len nil", func(mt *mockT) bool { return assert.Len(mt, nil, 0) }, "cannot take length of nil")
	checkFail(t, "Len int", func(mt *mockT) bool { return assert.Len(mt, 123, 3) }, "cannot take length of type int")
}

func TestErrors(t *testing.T) {
	sentinel := errors.New("boom")
	wrapped := fmt.Errorf("wrap: %w", sentinel)
	typed := &customError{msg: "custom"}
	wrappedTyped := fmt.Errorf("outer: %w", typed)
	var typedNilErr *customError

	checkPass(t, "NoError nil", func(mt *mockT) bool { return assert.NoError(mt, nil) })
	checkFail(t, "NoError err", func(mt *mockT) bool { return assert.NoError(mt, sentinel) }, "unexpected error")
	checkFail(t, "NoError typed nil", func(mt *mockT) bool { return assert.NoError(mt, typedNilErr) }, "unexpected error")

	checkPass(t, "Error", func(mt *mockT) bool { return assert.Error(mt, sentinel) })
	checkFail(t, "Error nil", func(mt *mockT) bool { return assert.Error(mt, nil) }, "an error is expected")

	checkPass(t, "EqualError", func(mt *mockT) bool { return assert.EqualError(mt, sentinel, "boom") })
	checkFail(t, "EqualError nil", func(mt *mockT) bool { return assert.EqualError(mt, nil, "boom") }, "got nil")
	checkFail(t, "EqualError mismatch", func(mt *mockT) bool { return assert.EqualError(mt, sentinel, "nope") }, "error message not equal")

	checkPass(t, "ErrorIs", func(mt *mockT) bool { return assert.ErrorIs(mt, wrapped, sentinel) })
	checkFail(t, "ErrorIs mismatch", func(mt *mockT) bool { return assert.ErrorIs(mt, sentinel, io.EOF) }, "should be in chain")

	checkPass(t, "NotErrorIs", func(mt *mockT) bool { return assert.NotErrorIs(mt, sentinel, io.EOF) })
	checkFail(t, "NotErrorIs match", func(mt *mockT) bool { return assert.NotErrorIs(mt, wrapped, sentinel) }, "should not be in chain")

	var target *customError
	checkPass(t, "ErrorAs", func(mt *mockT) bool { return assert.ErrorAs(mt, wrappedTyped, &target) })
	if target != typed {
		t.Fatalf("expected target to be populated")
	}
	var otherTarget *customError
	checkFail(t, "ErrorAs mismatch", func(mt *mockT) bool { return assert.ErrorAs(mt, sentinel, &otherTarget) }, "should be in error chain")

	checkPass(t, "NotErrorAs", func(mt *mockT) bool { return assert.NotErrorAs(mt, sentinel, &otherTarget) })
	checkFail(t, "NotErrorAs match", func(mt *mockT) bool { return assert.NotErrorAs(mt, wrappedTyped, &otherTarget) }, "should not be in error chain")
}

func TestContainsAndNotContains(t *testing.T) {
	type myStr string
	checkPass(t, "Contains string", func(mt *mockT) bool { return assert.Contains(mt, "hello world", "world") })
	checkPass(t, "Contains named string", func(mt *mockT) bool { return assert.Contains(mt, myStr("hello"), myStr("ell")) })
	checkPass(t, "Contains slice", func(mt *mockT) bool { return assert.Contains(mt, []string{"a", "b"}, "b") })
	checkPass(t, "Contains array", func(mt *mockT) bool { return assert.Contains(mt, [2]int{1, 2}, 2) })
	checkPass(t, "Contains map key", func(mt *mockT) bool { return assert.Contains(mt, map[string]int{"k": 1}, "k") })

	checkFail(t, "Contains missing string", func(mt *mockT) bool { return assert.Contains(mt, "hello", "xyz") }, "does not contain")
	checkFail(t, "Contains missing slice", func(mt *mockT) bool { return assert.Contains(mt, []string{"a"}, "b") }, "does not contain")
	checkFail(t, "Contains map value not key", func(mt *mockT) bool { return assert.Contains(mt, map[string]int{"k": 1}, 1) }, "does not contain")
	checkFail(t, "Contains non-container", func(mt *mockT) bool { return assert.Contains(mt, 123, 1) }, "could not be applied")
	checkFail(t, "Contains string non-string elem", func(mt *mockT) bool { return assert.Contains(mt, "123", 1) }, "could not be applied")

	checkPass(t, "NotContains string", func(mt *mockT) bool { return assert.NotContains(mt, "hello", "xyz") })
	checkPass(t, "NotContains slice", func(mt *mockT) bool { return assert.NotContains(mt, []string{"a"}, "b") })
	checkPass(t, "NotContains map", func(mt *mockT) bool { return assert.NotContains(mt, map[string]int{"k": 1}, "x") })
	checkFail(t, "NotContains present", func(mt *mockT) bool { return assert.NotContains(mt, "hello", "ell") }, "should not contain")
	checkFail(t, "NotContains invalid type", func(mt *mockT) bool { return assert.NotContains(mt, 123, 1) }, "could not be applied")
}

func TestElementsMatch(t *testing.T) {
	checkPass(t, "ElementsMatch reordered", func(mt *mockT) bool {
		return assert.ElementsMatch(mt, []int{1, 2, 3}, []int{3, 1, 2})
	})
	checkPass(t, "ElementsMatch nil and empty", func(mt *mockT) bool {
		return assert.ElementsMatch(mt, []string(nil), []string{})
	})
	checkPass(t, "ElementsMatch unhashable", func(mt *mockT) bool {
		return assert.ElementsMatch(mt, []map[string]int{{"a": 1}, {"b": 2}}, []map[string]int{{"b": 2}, {"a": 1}})
	})
	checkFail(t, "ElementsMatch duplicates mismatch", func(mt *mockT) bool {
		return assert.ElementsMatch(mt, []int{1, 1, 2}, []int{1, 2, 2})
	}, "elements differ")
	checkFail(t, "ElementsMatch non-list", func(mt *mockT) bool {
		return assert.ElementsMatch(mt, "abc", []string{"a"})
	}, "must be a slice or array")
}

func TestJSONEq(t *testing.T) {
	checkPass(t, "JSONEq reordered keys", func(mt *mockT) bool {
		return assert.JSONEq(mt, `{"b":2,"a":[1,2]}`, `{"a": [1, 2], "b": 2}`)
	})
	checkFail(t, "JSONEq mismatch", func(mt *mockT) bool {
		return assert.JSONEq(mt, `{"a":1}`, `{"a":2}`)
	}, "JSON not equal")
	checkFail(t, "JSONEq invalid expected", func(mt *mockT) bool {
		return assert.JSONEq(mt, `{bad`, `{}`)
	}, "not valid json")
	checkFail(t, "JSONEq invalid actual", func(mt *mockT) bool {
		return assert.JSONEq(mt, `{}`, `{bad`)
	}, "not valid json")
}

func TestIsTypeAndImplements(t *testing.T) {
	checkPass(t, "IsType match", func(mt *mockT) bool { return assert.IsType(mt, int64(0), int64(42)) })
	checkPass(t, "IsType nil", func(mt *mockT) bool { return assert.IsType(mt, nil, nil) })
	checkFail(t, "IsType mismatch", func(mt *mockT) bool { return assert.IsType(mt, int64(0), int(42)) }, "expected to be of type int64")

	checkPass(t, "Implements match", func(mt *mockT) bool { return assert.Implements(mt, (*error)(nil), &customError{}) })
	checkFail(t, "Implements mismatch", func(mt *mockT) bool { return assert.Implements(mt, (*io.Reader)(nil), &customError{}) }, "must implement")
	checkFail(t, "Implements nil object", func(mt *mockT) bool { return assert.Implements(mt, (*error)(nil), nil) }, "cannot check if nil")
	checkFail(t, "Implements non-interface ptr", func(mt *mockT) bool { return assert.Implements(mt, (*int)(nil), 1) }, "pointer to an interface")
}

func TestOrdering(t *testing.T) {
	t1 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)

	checkPass(t, "Less int", func(mt *mockT) bool { return assert.Less(mt, 1, 2) })
	checkPass(t, "Less string", func(mt *mockT) bool { return assert.Less(mt, "a", "b") })
	checkPass(t, "Less uint", func(mt *mockT) bool { return assert.Less(mt, uint(1), uint(2)) })
	checkPass(t, "Less float", func(mt *mockT) bool { return assert.Less(mt, 1.5, 2.5) })
	checkPass(t, "Less bytes", func(mt *mockT) bool { return assert.Less(mt, []byte("a"), []byte("b")) })
	checkPass(t, "Less time", func(mt *mockT) bool { return assert.Less(mt, t1, t2) })

	checkFail(t, "Less equal", func(mt *mockT) bool { return assert.Less(mt, 2, 2) }, "not less than")
	checkFail(t, "Less NaN", func(mt *mockT) bool { return assert.Less(mt, math.NaN(), 1.0) }, "cannot compare")
	checkFail(t, "Less mismatched types", func(mt *mockT) bool { return assert.Less(mt, int(1), int64(2)) }, "cannot compare")

	checkPass(t, "LessOrEqual eq", func(mt *mockT) bool { return assert.LessOrEqual(mt, 2, 2) })
	checkFail(t, "LessOrEqual gt", func(mt *mockT) bool { return assert.LessOrEqual(mt, 3, 2) }, "not less than or equal")

	checkPass(t, "Greater", func(mt *mockT) bool { return assert.Greater(mt, 3, 2) })
	checkFail(t, "Greater eq", func(mt *mockT) bool { return assert.Greater(mt, 2, 2) }, "not greater than")

	checkPass(t, "GreaterOrEqual eq", func(mt *mockT) bool { return assert.GreaterOrEqual(mt, 2, 2) })
	checkFail(t, "GreaterOrEqual lt", func(mt *mockT) bool { return assert.GreaterOrEqual(mt, 1, 2) }, "not greater than or equal")
}

func TestNotPanics(t *testing.T) {
	checkPass(t, "NotPanics ok", func(mt *mockT) bool {
		return assert.NotPanics(mt, func() {})
	})
	checkFail(t, "NotPanics panics", func(mt *mockT) bool {
		return assert.NotPanics(mt, func() { panic("kaboom") })
	}, "kaboom")
	checkFail(t, "NotPanics panic nil", func(mt *mockT) bool {
		return assert.NotPanics(mt, func() { panic(nil) })
	}, "func should not panic")
}
