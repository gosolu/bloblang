// Package require provides lightweight test assertions that immediately stop
// test execution via FailNow on failure.
package require

import "github.com/gosolu/bloblang/internal/testutil/assert"

// TestingT is the minimal interface satisfied by *testing.T, *testing.B, and
// *testing.F.
type TestingT interface {
	Errorf(format string, args ...any)
	FailNow()
}

type tHelper interface {
	Helper()
}

func markHelper(t TestingT) {
	if h, ok := t.(tHelper); ok {
		h.Helper()
	}
}

// Equal asserts that two objects are equal.
func Equal(t TestingT, expected, actual any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Equal(t, expected, actual, msgAndArgs...) {
		t.FailNow()
	}
}

// NotEqual asserts that two objects are not equal.
func NotEqual(t TestingT, expected, actual any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotEqual(t, expected, actual, msgAndArgs...) {
		t.FailNow()
	}
}

// Same asserts that two pointers reference the exact same object.
func Same(t TestingT, expected, actual any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Same(t, expected, actual, msgAndArgs...) {
		t.FailNow()
	}
}

// True asserts that value is true.
func True(t TestingT, value bool, msgAndArgs ...any) {
	markHelper(t)
	if !assert.True(t, value, msgAndArgs...) {
		t.FailNow()
	}
}

// False asserts that value is false.
func False(t TestingT, value bool, msgAndArgs ...any) {
	markHelper(t)
	if !assert.False(t, value, msgAndArgs...) {
		t.FailNow()
	}
}

// Nil asserts that object is nil (including typed nil values).
func Nil(t TestingT, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Nil(t, object, msgAndArgs...) {
		t.FailNow()
	}
}

// NotNil asserts that object is not nil.
func NotNil(t TestingT, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotNil(t, object, msgAndArgs...) {
		t.FailNow()
	}
}

// Empty asserts that object is empty.
func Empty(t TestingT, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Empty(t, object, msgAndArgs...) {
		t.FailNow()
	}
}

// NotEmpty asserts that object is not empty.
func NotEmpty(t TestingT, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotEmpty(t, object, msgAndArgs...) {
		t.FailNow()
	}
}

// Len asserts that object has the specified length.
func Len(t TestingT, object any, length int, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Len(t, object, length, msgAndArgs...) {
		t.FailNow()
	}
}

// NoError asserts that err is nil.
func NoError(t TestingT, err error, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NoError(t, err, msgAndArgs...) {
		t.FailNow()
	}
}

// Error asserts that err is not nil.
func Error(t TestingT, err error, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Error(t, err, msgAndArgs...) {
		t.FailNow()
	}
}

// EqualError asserts that err is non-nil and err.Error() equals errString.
func EqualError(t TestingT, theError error, errString string, msgAndArgs ...any) {
	markHelper(t)
	if !assert.EqualError(t, theError, errString, msgAndArgs...) {
		t.FailNow()
	}
}

// ErrorIs asserts that errors.Is(err, target) is true.
func ErrorIs(t TestingT, err, target error, msgAndArgs ...any) {
	markHelper(t)
	if !assert.ErrorIs(t, err, target, msgAndArgs...) {
		t.FailNow()
	}
}

// NotErrorIs asserts that errors.Is(err, target) is false.
func NotErrorIs(t TestingT, err, target error, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotErrorIs(t, err, target, msgAndArgs...) {
		t.FailNow()
	}
}

// ErrorAs asserts that errors.As(err, target) is true.
func ErrorAs(t TestingT, err error, target any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.ErrorAs(t, err, target, msgAndArgs...) {
		t.FailNow()
	}
}

// NotErrorAs asserts that errors.As(err, target) is false.
func NotErrorAs(t TestingT, err error, target any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotErrorAs(t, err, target, msgAndArgs...) {
		t.FailNow()
	}
}

// Contains asserts that s contains the specified element.
func Contains(t TestingT, s, contains any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Contains(t, s, contains, msgAndArgs...) {
		t.FailNow()
	}
}

// NotContains asserts that s does not contain the specified element.
func NotContains(t TestingT, s, contains any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotContains(t, s, contains, msgAndArgs...) {
		t.FailNow()
	}
}

// ElementsMatch asserts that two slices or arrays contain the same elements,
// ignoring order.
func ElementsMatch(t TestingT, listA, listB any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.ElementsMatch(t, listA, listB, msgAndArgs...) {
		t.FailNow()
	}
}

// JSONEq asserts that two JSON strings are semantically equivalent.
func JSONEq(t TestingT, expected, actual string, msgAndArgs ...any) {
	markHelper(t)
	if !assert.JSONEq(t, expected, actual, msgAndArgs...) {
		t.FailNow()
	}
}

// IsType asserts that expectedType and object have the same dynamic type.
func IsType(t TestingT, expectedType, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.IsType(t, expectedType, object, msgAndArgs...) {
		t.FailNow()
	}
}

// Implements asserts that object implements the interface pointed to by
// interfaceObject.
func Implements(t TestingT, interfaceObject, object any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Implements(t, interfaceObject, object, msgAndArgs...) {
		t.FailNow()
	}
}

// Less asserts that e1 < e2.
func Less(t TestingT, e1, e2 any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Less(t, e1, e2, msgAndArgs...) {
		t.FailNow()
	}
}

// LessOrEqual asserts that e1 <= e2.
func LessOrEqual(t TestingT, e1, e2 any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.LessOrEqual(t, e1, e2, msgAndArgs...) {
		t.FailNow()
	}
}

// Greater asserts that e1 > e2.
func Greater(t TestingT, e1, e2 any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.Greater(t, e1, e2, msgAndArgs...) {
		t.FailNow()
	}
}

// GreaterOrEqual asserts that e1 >= e2.
func GreaterOrEqual(t TestingT, e1, e2 any, msgAndArgs ...any) {
	markHelper(t)
	if !assert.GreaterOrEqual(t, e1, e2, msgAndArgs...) {
		t.FailNow()
	}
}

// NotPanics asserts that f does not panic.
func NotPanics(t TestingT, f func(), msgAndArgs ...any) {
	markHelper(t)
	if !assert.NotPanics(t, f, msgAndArgs...) {
		t.FailNow()
	}
}
