// Package assert provides lightweight test assertion helpers using only the
// Go standard library.
package assert

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"runtime/debug"
	"strings"
	"time"
)

// TestingT is the minimal interface satisfied by *testing.T, *testing.B, and
// *testing.F.
type TestingT interface {
	Errorf(format string, args ...any)
}

type tHelper interface {
	Helper()
}

func markHelper(t TestingT) {
	if h, ok := t.(tHelper); ok {
		h.Helper()
	}
}

func formatMsgAndArgs(msgAndArgs ...any) string {
	if len(msgAndArgs) == 0 {
		return ""
	}
	if len(msgAndArgs) == 1 {
		if s, ok := msgAndArgs[0].(string); ok {
			return s
		}
		return fmt.Sprintf("%+v", msgAndArgs[0])
	}
	if format, ok := msgAndArgs[0].(string); ok {
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}
	var b strings.Builder
	for i, a := range msgAndArgs {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%+v", a)
	}
	return b.String()
}

func fail(t TestingT, failureMsg string, msgAndArgs ...any) bool {
	markHelper(t)
	if extra := formatMsgAndArgs(msgAndArgs...); extra != "" {
		t.Errorf("\n%s\nmessage: %s", failureMsg, extra)
	} else {
		t.Errorf("\n%s", failureMsg)
	}
	return false
}

// ObjectsAreEqual reports whether two values are deeply equal, matching
// testify's equality semantics (including nil vs empty []byte distinction).
func ObjectsAreEqual(expected, actual any) bool {
	if expected == nil || actual == nil {
		return expected == actual
	}
	expBytes, ok := expected.([]byte)
	if !ok {
		return reflect.DeepEqual(expected, actual)
	}
	actBytes, ok := actual.([]byte)
	if !ok {
		return false
	}
	if expBytes == nil || actBytes == nil {
		return expBytes == nil && actBytes == nil
	}
	return bytes.Equal(expBytes, actBytes)
}

func isFunc(v any) bool {
	return v != nil && reflect.TypeOf(v).Kind() == reflect.Func
}

// Equal asserts that two objects are equal.
func Equal(t TestingT, expected, actual any, msgAndArgs ...any) bool {
	markHelper(t)
	if isFunc(expected) || isFunc(actual) {
		return fail(t, fmt.Sprintf("cannot compare functions: expected %T, actual %T", expected, actual), msgAndArgs...)
	}
	if !ObjectsAreEqual(expected, actual) {
		return fail(t, fmt.Sprintf("not equal:\nexpected: %#v (%T)\nactual:   %#v (%T)", expected, expected, actual, actual), msgAndArgs...)
	}
	return true
}

// NotEqual asserts that two objects are not equal.
func NotEqual(t TestingT, expected, actual any, msgAndArgs ...any) bool {
	markHelper(t)
	if isFunc(expected) || isFunc(actual) {
		return fail(t, fmt.Sprintf("cannot compare functions: expected %T, actual %T", expected, actual), msgAndArgs...)
	}
	if ObjectsAreEqual(expected, actual) {
		return fail(t, fmt.Sprintf("should not be equal: %#v (%T)", actual, actual), msgAndArgs...)
	}
	return true
}

// Same asserts that two pointers reference the exact same object.
func Same(t TestingT, expected, actual any, msgAndArgs ...any) bool {
	markHelper(t)
	if expected == nil || actual == nil {
		return fail(t, fmt.Sprintf("both arguments must be pointers: expected %T, actual %T", expected, actual), msgAndArgs...)
	}
	expVal := reflect.ValueOf(expected)
	actVal := reflect.ValueOf(actual)
	if expVal.Kind() != reflect.Pointer || actVal.Kind() != reflect.Pointer {
		return fail(t, fmt.Sprintf("both arguments must be pointers: expected %T, actual %T", expected, actual), msgAndArgs...)
	}
	if expected != actual {
		return fail(t, fmt.Sprintf("not same pointer:\nexpected: %p (%#v)\nactual:   %p (%#v)", expected, expected, actual, actual), msgAndArgs...)
	}
	return true
}

// True asserts that value is true.
func True(t TestingT, value bool, msgAndArgs ...any) bool {
	markHelper(t)
	if !value {
		return fail(t, "should be true", msgAndArgs...)
	}
	return true
}

// False asserts that value is false.
func False(t TestingT, value bool, msgAndArgs ...any) bool {
	markHelper(t)
	if value {
		return fail(t, "should be false", msgAndArgs...)
	}
	return true
}

func isNil(object any) bool {
	if object == nil {
		return true
	}
	v := reflect.ValueOf(object)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return v.IsNil()
	}
	return false
}

// Nil asserts that object is nil (including typed nil values).
func Nil(t TestingT, object any, msgAndArgs ...any) bool {
	markHelper(t)
	if !isNil(object) {
		return fail(t, fmt.Sprintf("expected nil, but got: %#v (%T)", object, object), msgAndArgs...)
	}
	return true
}

// NotNil asserts that object is not nil.
func NotNil(t TestingT, object any, msgAndArgs ...any) bool {
	markHelper(t)
	if isNil(object) {
		return fail(t, "expected value not to be nil", msgAndArgs...)
	}
	return true
}

func isEmpty(object any) bool {
	if object == nil {
		return true
	}
	v := reflect.ValueOf(object)
	switch v.Kind() {
	case reflect.Chan, reflect.Map, reflect.Slice:
		return v.Len() == 0
	case reflect.Pointer:
		if v.IsNil() {
			return true
		}
		elem := v.Elem()
		if elem.CanInterface() {
			return isEmpty(elem.Interface())
		}
		return elem.IsZero()
	default:
		return v.IsZero()
	}
}

// Empty asserts that object is empty (nil, zero value, or zero-length collection).
func Empty(t TestingT, object any, msgAndArgs ...any) bool {
	markHelper(t)
	if !isEmpty(object) {
		return fail(t, fmt.Sprintf("should be empty, but was %#v (%T)", object, object), msgAndArgs...)
	}
	return true
}

// NotEmpty asserts that object is not empty.
func NotEmpty(t TestingT, object any, msgAndArgs ...any) bool {
	markHelper(t)
	if isEmpty(object) {
		return fail(t, fmt.Sprintf("should not be empty, but was %#v (%T)", object, object), msgAndArgs...)
	}
	return true
}

// Len asserts that object has the specified length.
func Len(t TestingT, object any, length int, msgAndArgs ...any) bool {
	markHelper(t)
	if object == nil {
		return fail(t, fmt.Sprintf("cannot take length of nil (expected %d)", length), msgAndArgs...)
	}
	v := reflect.ValueOf(object)
	switch v.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		if v.Len() != length {
			return fail(t, fmt.Sprintf("expected length %d, got %d (%#v)", length, v.Len(), object), msgAndArgs...)
		}
		return true
	default:
		return fail(t, fmt.Sprintf("cannot take length of type %T", object), msgAndArgs...)
	}
}

// NoError asserts that err is nil.
func NoError(t TestingT, err error, msgAndArgs ...any) bool {
	markHelper(t)
	if err != nil {
		return fail(t, fmt.Sprintf("received unexpected error:\n%+v", err), msgAndArgs...)
	}
	return true
}

// Error asserts that err is not nil.
func Error(t TestingT, err error, msgAndArgs ...any) bool {
	markHelper(t)
	if err == nil {
		return fail(t, "an error is expected but got nil", msgAndArgs...)
	}
	return true
}

// EqualError asserts that err is non-nil and err.Error() equals errString.
func EqualError(t TestingT, theError error, errString string, msgAndArgs ...any) bool {
	markHelper(t)
	if theError == nil {
		return fail(t, fmt.Sprintf("an error is expected (%q) but got nil", errString), msgAndArgs...)
	}
	if actual := theError.Error(); actual != errString {
		return fail(t, fmt.Sprintf("error message not equal:\nexpected: %q\nactual:   %q", errString, actual), msgAndArgs...)
	}
	return true
}

// ErrorIs asserts that errors.Is(err, target) is true.
func ErrorIs(t TestingT, err, target error, msgAndArgs ...any) bool {
	markHelper(t)
	if !errors.Is(err, target) {
		return fail(t, fmt.Sprintf("target error should be in chain:\nexpected: %v (%T)\nactual:   %v (%T)", target, target, err, err), msgAndArgs...)
	}
	return true
}

// NotErrorIs asserts that errors.Is(err, target) is false.
func NotErrorIs(t TestingT, err, target error, msgAndArgs ...any) bool {
	markHelper(t)
	if errors.Is(err, target) {
		return fail(t, fmt.Sprintf("target error should not be in chain:\ntarget: %v (%T)\nactual: %v (%T)", target, target, err, err), msgAndArgs...)
	}
	return true
}

// ErrorAs asserts that errors.As(err, target) is true.
func ErrorAs(t TestingT, err error, target any, msgAndArgs ...any) bool {
	markHelper(t)
	if !errors.As(err, target) {
		return fail(t, fmt.Sprintf("should be in error chain:\ntarget: %T\nactual: %v (%T)", target, err, err), msgAndArgs...)
	}
	return true
}

// NotErrorAs asserts that errors.As(err, target) is false.
func NotErrorAs(t TestingT, err error, target any, msgAndArgs ...any) bool {
	markHelper(t)
	if errors.As(err, target) {
		return fail(t, fmt.Sprintf("should not be in error chain:\ntarget: %T\nactual: %v (%T)", target, err, err), msgAndArgs...)
	}
	return true
}

func containsElement(list, element any) (ok, found bool) {
	if list == nil {
		return false, false
	}
	listVal := reflect.ValueOf(list)
	switch listVal.Kind() {
	case reflect.String:
		elemVal := reflect.ValueOf(element)
		if !elemVal.IsValid() || elemVal.Kind() != reflect.String {
			return false, false
		}
		return true, strings.Contains(listVal.String(), elemVal.String())
	case reflect.Map:
		for _, key := range listVal.MapKeys() {
			if ObjectsAreEqual(key.Interface(), element) {
				return true, true
			}
		}
		return true, false
	case reflect.Slice, reflect.Array:
		for i := 0; i < listVal.Len(); i++ {
			if ObjectsAreEqual(listVal.Index(i).Interface(), element) {
				return true, true
			}
		}
		return true, false
	default:
		return false, false
	}
}

// Contains asserts that s (string, slice, array, or map) contains the element
// (substring, item, or map key).
func Contains(t TestingT, s, contains any, msgAndArgs ...any) bool {
	markHelper(t)
	ok, found := containsElement(s, contains)
	if !ok {
		return fail(t, fmt.Sprintf("%#v (%T) could not be applied builtin contains with %#v (%T)", s, s, contains, contains), msgAndArgs...)
	}
	if !found {
		return fail(t, fmt.Sprintf("%#v does not contain %#v", s, contains), msgAndArgs...)
	}
	return true
}

// NotContains asserts that s (string, slice, array, or map) does not contain
// the element (substring, item, or map key).
func NotContains(t TestingT, s, contains any, msgAndArgs ...any) bool {
	markHelper(t)
	ok, found := containsElement(s, contains)
	if !ok {
		return fail(t, fmt.Sprintf("%#v (%T) could not be applied builtin contains with %#v (%T)", s, s, contains, contains), msgAndArgs...)
	}
	if found {
		return fail(t, fmt.Sprintf("%#v should not contain %#v", s, contains), msgAndArgs...)
	}
	return true
}

func isList(v any) bool {
	if v == nil {
		return false
	}
	k := reflect.TypeOf(v).Kind()
	return k == reflect.Slice || k == reflect.Array
}

// ElementsMatch asserts that two slices or arrays contain the same elements
// (including multiplicity), ignoring order.
func ElementsMatch(t TestingT, listA, listB any, msgAndArgs ...any) bool {
	markHelper(t)
	if listA != nil && !isList(listA) {
		return fail(t, fmt.Sprintf("listA must be a slice or array, got %T", listA), msgAndArgs...)
	}
	if listB != nil && !isList(listB) {
		return fail(t, fmt.Sprintf("listB must be a slice or array, got %T", listB), msgAndArgs...)
	}
	if isEmpty(listA) && isEmpty(listB) {
		return true
	}

	var aElems, bElems []any
	if listA != nil {
		va := reflect.ValueOf(listA)
		aElems = make([]any, va.Len())
		for i := range aElems {
			aElems[i] = va.Index(i).Interface()
		}
	}
	if listB != nil {
		vb := reflect.ValueOf(listB)
		bElems = make([]any, vb.Len())
		for i := range bElems {
			bElems[i] = vb.Index(i).Interface()
		}
	}

	visited := make([]bool, len(bElems))
	var extraA, extraB []any
	for _, a := range aElems {
		found := false
		for j, b := range bElems {
			if visited[j] {
				continue
			}
			if ObjectsAreEqual(a, b) {
				visited[j] = true
				found = true
				break
			}
		}
		if !found {
			extraA = append(extraA, a)
		}
	}
	for j, b := range bElems {
		if !visited[j] {
			extraB = append(extraB, b)
		}
	}

	if len(extraA) > 0 || len(extraB) > 0 {
		return fail(t, fmt.Sprintf("elements differ:\nextra in expected: %#v\nextra in actual:   %#v\nexpected: %#v\nactual:   %#v", extraA, extraB, listA, listB), msgAndArgs...)
	}
	return true
}

// JSONEq asserts that two JSON strings are semantically equivalent.
func JSONEq(t TestingT, expected, actual string, msgAndArgs ...any) bool {
	markHelper(t)
	var expVal, actVal any
	if err := json.Unmarshal([]byte(expected), &expVal); err != nil {
		return fail(t, fmt.Sprintf("expected value (%q) is not valid json: %v", expected, err), msgAndArgs...)
	}
	if err := json.Unmarshal([]byte(actual), &actVal); err != nil {
		return fail(t, fmt.Sprintf("actual value (%q) is not valid json: %v", actual, err), msgAndArgs...)
	}
	if !ObjectsAreEqual(expVal, actVal) {
		return fail(t, fmt.Sprintf("JSON not equal:\nexpected: %s\nactual:   %s", expected, actual), msgAndArgs...)
	}
	return true
}

// IsType asserts that expectedType and object have the same dynamic type.
func IsType(t TestingT, expectedType, object any, msgAndArgs ...any) bool {
	markHelper(t)
	if !ObjectsAreEqual(reflect.TypeOf(expectedType), reflect.TypeOf(object)) {
		return fail(t, fmt.Sprintf("object expected to be of type %T, but was %T", expectedType, object), msgAndArgs...)
	}
	return true
}

// Implements asserts that object implements the interface pointed to by
// interfaceObject (e.g. (*MyInterface)(nil)).
func Implements(t TestingT, interfaceObject, object any, msgAndArgs ...any) bool {
	markHelper(t)
	ifacePtrType := reflect.TypeOf(interfaceObject)
	if ifacePtrType == nil || ifacePtrType.Kind() != reflect.Pointer || ifacePtrType.Elem().Kind() != reflect.Interface {
		return fail(t, fmt.Sprintf("interfaceObject must be a pointer to an interface, got %T", interfaceObject), msgAndArgs...)
	}
	ifaceType := ifacePtrType.Elem()
	if object == nil {
		return fail(t, fmt.Sprintf("cannot check if nil implements %v", ifaceType), msgAndArgs...)
	}
	objType := reflect.TypeOf(object)
	if !objType.Implements(ifaceType) {
		return fail(t, fmt.Sprintf("%v must implement %v", objType, ifaceType), msgAndArgs...)
	}
	return true
}

func compareValues(e1, e2 any) (int, bool) {
	if e1 == nil || e2 == nil {
		return 0, false
	}
	t1, t2 := reflect.TypeOf(e1), reflect.TypeOf(e2)
	if t1 != t2 {
		return 0, false
	}
	if ts1, ok := e1.(time.Time); ok {
		return ts1.Compare(e2.(time.Time)), true
	}
	if b1, ok := e1.([]byte); ok {
		return bytes.Compare(b1, e2.([]byte)), true
	}
	v1, v2 := reflect.ValueOf(e1), reflect.ValueOf(e2)
	switch v1.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return cmp.Compare(v1.Int(), v2.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return cmp.Compare(v1.Uint(), v2.Uint()), true
	case reflect.Float32, reflect.Float64:
		f1, f2 := v1.Float(), v2.Float()
		if math.IsNaN(f1) || math.IsNaN(f2) {
			return 0, false
		}
		return cmp.Compare(f1, f2), true
	case reflect.String:
		return cmp.Compare(v1.String(), v2.String()), true
	default:
		return 0, false
	}
}

// Less asserts that e1 < e2.
func Less(t TestingT, e1, e2 any, msgAndArgs ...any) bool {
	markHelper(t)
	c, ok := compareValues(e1, e2)
	if !ok {
		return fail(t, fmt.Sprintf("cannot compare %#v (%T) and %#v (%T)", e1, e1, e2, e2), msgAndArgs...)
	}
	if c >= 0 {
		return fail(t, fmt.Sprintf("%v is not less than %v", e1, e2), msgAndArgs...)
	}
	return true
}

// LessOrEqual asserts that e1 <= e2.
func LessOrEqual(t TestingT, e1, e2 any, msgAndArgs ...any) bool {
	markHelper(t)
	c, ok := compareValues(e1, e2)
	if !ok {
		return fail(t, fmt.Sprintf("cannot compare %#v (%T) and %#v (%T)", e1, e1, e2, e2), msgAndArgs...)
	}
	if c > 0 {
		return fail(t, fmt.Sprintf("%v is not less than or equal to %v", e1, e2), msgAndArgs...)
	}
	return true
}

// Greater asserts that e1 > e2.
func Greater(t TestingT, e1, e2 any, msgAndArgs ...any) bool {
	markHelper(t)
	c, ok := compareValues(e1, e2)
	if !ok {
		return fail(t, fmt.Sprintf("cannot compare %#v (%T) and %#v (%T)", e1, e1, e2, e2), msgAndArgs...)
	}
	if c <= 0 {
		return fail(t, fmt.Sprintf("%v is not greater than %v", e1, e2), msgAndArgs...)
	}
	return true
}

// GreaterOrEqual asserts that e1 >= e2.
func GreaterOrEqual(t TestingT, e1, e2 any, msgAndArgs ...any) bool {
	markHelper(t)
	c, ok := compareValues(e1, e2)
	if !ok {
		return fail(t, fmt.Sprintf("cannot compare %#v (%T) and %#v (%T)", e1, e1, e2, e2), msgAndArgs...)
	}
	if c < 0 {
		return fail(t, fmt.Sprintf("%v is not greater than or equal to %v", e1, e2), msgAndArgs...)
	}
	return true
}

// NotPanics asserts that f does not panic.
func NotPanics(t TestingT, f func(), msgAndArgs ...any) bool {
	markHelper(t)
	panicked := true
	var panicVal any
	var stack []byte
	func() {
		defer func() {
			if panicked {
				panicVal = recover()
				stack = debug.Stack()
			}
		}()
		f()
		panicked = false
	}()
	if panicked {
		return fail(t, fmt.Sprintf("func should not panic\npanic value: %v\nstack:\n%s", panicVal, stack), msgAndArgs...)
	}
	return true
}
