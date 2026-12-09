// Package assert contains test assertion helpers.
package assert

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
)

// Testing is an interface that includes the methods used from *testing.T.
//
// An assertion calls Helper only after a check fails. The call needs a stack
// walk, and tests call assertions in long loops.
type Testing interface {
	Helper()
	Error(args ...any)
	FailNow()
}

// Fail fails the test with a message and optional format arguments.
func Fail(t Testing, message string, msgAndArgs ...any) {
	t.Helper()
	if len(msgAndArgs) > 0 {
		var builder strings.Builder
		builder.WriteString(message)
		builder.WriteByte('\n')
		format, ok := msgAndArgs[0].(string)
		switch {
		case !ok:
			fmt.Fprintf(&builder, "%v", msgAndArgs)
		case len(msgAndArgs) == 1:
			// A message without arguments is not a format string.
			builder.WriteString(format)
		default:
			fmt.Fprintf(&builder, format, msgAndArgs[1:]...)
		}

		message = builder.String()
	}

	t.Error(message)
	t.FailNow()
}

// Equal asserts that two objects are equal.
//
// Example:
//
//	assert.Equal(t, 42, result)
//	assert.Equal(t, "hello", greeting, "greeting should be hello")
func Equal(t Testing, expected, actual any, msgAndArgs ...any) {
	if equal(expected, actual) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Not equal: \nexpected: %v\nactual  : %v", expected, actual)
	Fail(t, msg, msgAndArgs...)
}

// NotEqual asserts that two objects are not equal.
//
// Example:
//
//	assert.NotEqual(t, 0, count)
//	assert.NotEqual(t, oldValue, newValue, "value should have changed")
func NotEqual(t Testing, expected, actual any, msgAndArgs ...any) {
	if !equal(expected, actual) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Equal: \nexpected: %v\nactual  : %v", expected, actual)
	Fail(t, msg, msgAndArgs...)
}

// NoError asserts that a function returned no error.
//
// Example:
//
//	err := processData()
//	assert.NoError(t, err)
//	assert.NoError(t, err, "data processing should succeed")
func NoError(t Testing, err error, msgAndArgs ...any) {
	if err == nil {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Unexpected error:\n%+v", err)
	Fail(t, msg, msgAndArgs...)
}

// Error asserts that a function returned an error.
//
// Example:
//
//	err := divide(1, 0)
//	assert.Error(t, err)
//	assert.Error(t, err, "division by zero should fail")
func Error(t Testing, err error, msgAndArgs ...any) {
	if err != nil {
		return
	}
	t.Helper()

	msg := "Expected an error"
	Fail(t, msg, msgAndArgs...)
}

// ErrorIs asserts that a function returned an error that matches the specified error.
// Uses errors.Is for comparison, which supports error wrapping.
//
// Example:
//
//	err := processFile("missing.txt")
//	assert.ErrorIs(t, err, os.ErrNotExist)
//	assert.ErrorIs(t, err, ErrInvalidInput, "should be input validation error")
func ErrorIs(t Testing, err, expectedError error, msgAndArgs ...any) {
	if err == nil {
		t.Helper()
		msg := fmt.Sprintf("Error not returned: \nexpected: %v\nactual  : nil", expectedError)
		Fail(t, msg, msgAndArgs...)

		return
	}

	if errors.Is(err, expectedError) {
		return
	}

	t.Helper()
	msg := fmt.Sprintf("Error not equal: \nexpected: %v\nactual  : %v", expectedError, err)
	Fail(t, msg, msgAndArgs...)
}

// ErrorAs asserts that the error matches the expected error type using errors.As.
//
// Example:
//
//	var pathErr *fs.PathError
//	assert.ErrorAs(t, err, &pathErr)
func ErrorAs(t Testing, err error, target any, msgAndArgs ...any) {
	// errors.As causes a panic for these targets.
	if problem := errorAsTargetProblem(target); problem != "" {
		t.Helper()
		Fail(t, "Invalid ErrorAs target: "+problem, msgAndArgs...)

		return
	}

	if err == nil {
		t.Helper()
		msg := fmt.Sprintf("Error not returned: \nexpected: error that matches %T\nactual  : nil", target)
		Fail(t, msg, msgAndArgs...)

		return
	}

	if errors.As(err, target) {
		return
	}

	t.Helper()
	msg := fmt.Sprintf("Error type mismatch: \nexpected: error that matches %T\nactual  : %v", target, err)
	Fail(t, msg, msgAndArgs...)
}

// True asserts that the specified value is true.
//
// Example:
//
//	assert.True(t, isValid)
//	assert.True(t, user.IsActive(), "user should be active")
func True(t Testing, value bool, msgAndArgs ...any) {
	if value {
		return
	}
	t.Helper()
	Fail(t, "Unexpected false", msgAndArgs...)
}

// False asserts that the specified value is false.
//
// Example:
//
//	assert.False(t, isEmpty)
//	assert.False(t, user.IsBlocked(), "user should not be blocked")
func False(t Testing, value bool, msgAndArgs ...any) {
	if !value {
		return
	}
	t.Helper()
	Fail(t, "Unexpected true", msgAndArgs...)
}

// Len asserts that the specified object has the expected length.
//
// Example:
//
//	assert.Len(t, items, 5)
//	assert.Len(t, "hello", 5, "string should have 5 characters")
func Len(t Testing, object any, expectedLen int, msgAndArgs ...any) {
	v := reflect.ValueOf(object)
	if !v.IsValid() {
		t.Helper()
		Fail(t, "Cannot get length of nil", msgAndArgs...)
		return
	}

	switch v.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		actualLen := v.Len()
		if actualLen == expectedLen {
			return
		}
		t.Helper()
		msg := "Length not equal: \nexpected: " + strconv.Itoa(expectedLen) + "\nactual  : " + strconv.Itoa(actualLen)
		Fail(t, msg, msgAndArgs...)

	default:
		t.Helper()
		Fail(t, fmt.Sprintf("Object of type %T does not have a length", object), msgAndArgs...)
	}
}

// NotNil asserts that the specified object is not nil.
//
// Example:
//
//	assert.NotNil(t, user)
//	assert.NotNil(t, response, "response should not be nil")
func NotNil(t Testing, object any, msgAndArgs ...any) {
	if !isNil(object) {
		return
	}
	t.Helper()

	msg := "Expected value to be not nil"
	Fail(t, msg, msgAndArgs...)
}

// Nil asserts that the specified object is nil.
//
// Example:
//
//	assert.Nil(t, ptr)
//	assert.Nil(t, result, "result should be nil for invalid input")
func Nil(t Testing, object any, msgAndArgs ...any) {
	if isNil(object) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected value to be nil, got: %v", object)
	Fail(t, msg, msgAndArgs...)
}

// Contains asserts that the string contains the substring.
func Contains(t Testing, s, substr string, msgAndArgs ...any) {
	if strings.Contains(s, substr) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("String does not contain substring:\nstring: %s\nsubstring: %s", s, substr)
	Fail(t, msg, msgAndArgs...)
}

// NotContains asserts that the string does not contain the substring.
func NotContains(t Testing, s, substr string, msgAndArgs ...any) {
	if !strings.Contains(s, substr) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("String contains substring:\nstring: %s\nsubstring: %s", s, substr)
	Fail(t, msg, msgAndArgs...)
}

// Panics asserts that the function panics when called.
func Panics(t Testing, fn func(), msgAndArgs ...any) {
	// A call of a nil function causes a panic, but the test did not supply a
	// function that can panic.
	if fn == nil {
		t.Helper()
		Fail(t, "Function is nil", msgAndArgs...)

		return
	}

	if recoverPanic(fn) != nil {
		return
	}
	t.Helper()
	Fail(t, "Function did not panic", msgAndArgs...)
}

// NotPanics asserts that the function does not panic when called.
func NotPanics(t Testing, fn func(), msgAndArgs ...any) {
	r := recoverPanic(fn)
	if r == nil {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Function panicked with: %v", r)
	Fail(t, msg, msgAndArgs...)
}

// Empty asserts that the object is empty.
func Empty(t Testing, object any, msgAndArgs ...any) {
	if isEmpty(object) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected empty, but got: %v", object)
	Fail(t, msg, msgAndArgs...)
}

// NotEmpty asserts that the object is not empty.
func NotEmpty(t Testing, object any, msgAndArgs ...any) {
	if !isEmpty(object) {
		return
	}
	t.Helper()

	msg := "Expected not empty, but got empty"
	Fail(t, msg, msgAndArgs...)
}

// Greater asserts that the first value is greater than the second.
func Greater(t Testing, first, second any, msgAndArgs ...any) {
	if isGreater(first, second) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected greater:\nfirst: %v\nsecond: %v", first, second)
	Fail(t, msg, msgAndArgs...)
}

// GreaterOrEqual asserts that the first value is greater than or equal to the second.
func GreaterOrEqual(t Testing, first, second any, msgAndArgs ...any) {
	if isGreater(first, second) || equal(first, second) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected greater or equal:\nfirst: %v\nsecond: %v", first, second)
	Fail(t, msg, msgAndArgs...)
}

// Less asserts that the first value is less than the second.
func Less(t Testing, first, second any, msgAndArgs ...any) {
	if isLess(first, second) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected less:\nfirst: %v\nsecond: %v", first, second)
	Fail(t, msg, msgAndArgs...)
}

// LessOrEqual asserts that the first value is less than or equal to the second.
func LessOrEqual(t Testing, first, second any, msgAndArgs ...any) {
	if isLess(first, second) || equal(first, second) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("Expected less or equal:\nfirst: %v\nsecond: %v", first, second)
	Fail(t, msg, msgAndArgs...)
}

// ErrorContains asserts that the error message contains the substring.
//
// Example:
//
//	err := authenticate("invalid-token")
//	assert.ErrorContains(t, err, "permission denied")
//	assert.ErrorContains(t, err, "authentication", "should be auth error")
func ErrorContains(t Testing, err error, substr string, msgAndArgs ...any) {
	if err == nil {
		t.Helper()
		msg := fmt.Sprintf("Expected error containing: %s\nActual: nil", substr)
		Fail(t, msg, msgAndArgs...)

		return
	}

	if strings.Contains(err.Error(), substr) {
		return
	}

	t.Helper()
	msg := fmt.Sprintf("Error does not contain substring:\nerror: %v\nsubstring: %s", err, substr)
	Fail(t, msg, msgAndArgs...)
}

// Implements asserts that the object implements the interface.
func Implements(t Testing, interfaceType, object any, msgAndArgs ...any) {
	pointerType := reflect.TypeOf(interfaceType)
	if pointerType == nil || pointerType.Kind() != reflect.Pointer || pointerType.Elem().Kind() != reflect.Interface {
		t.Helper()
		msg := fmt.Sprintf("%T is not a pointer to an interface type", interfaceType)
		Fail(t, msg, msgAndArgs...)

		return
	}
	interfacePtr := pointerType.Elem()

	objectType := reflect.TypeOf(object)
	if objectType != nil && objectType.Implements(interfacePtr) {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("%T does not implement %v", object, interfacePtr)
	Fail(t, msg, msgAndArgs...)
}

// IsType asserts that object has the same type as expectedType.
func IsType(t Testing, expectedType, object any, msgAndArgs ...any) {
	expected := reflect.TypeOf(expectedType)
	actual := reflect.TypeOf(object)
	if expected == actual {
		return
	}
	t.Helper()

	msg := fmt.Sprintf("expected type %v but got %v", expected, actual)
	Fail(t, msg, msgAndArgs...)
}

// recoverPanic calls fn and returns the value of its panic, or nil if fn does
// not panic.
func recoverPanic(fn func()) (recovered any) {
	defer func() {
		recovered = recover()
	}()
	fn()
	return nil
}

// equal checks if two values are equal, handling type conversions and nil values efficiently.
func equal(expected, actual any) bool {
	// Handle nil cases efficiently
	if expected == nil || actual == nil {
		return isNil(expected) == isNil(actual)
	}

	// Fast path for exact equality (but only for comparable values)
	// A comparable type can hold an interface value that is not comparable.
	// Thus check the values to avoid a panic.
	if reflect.ValueOf(expected).Comparable() && reflect.ValueOf(actual).Comparable() {
		if expected == actual {
			return true
		}
	}

	// Use DeepEqual for comprehensive comparison (handles slices, maps, etc.)
	if reflect.DeepEqual(expected, actual) {
		return true
	}

	expectedValue := reflect.ValueOf(expected)
	actualValue := reflect.ValueOf(actual)
	if isNumericKind(expectedValue.Kind()) && isNumericKind(actualValue.Kind()) {
		cmp, ok := compareNumeric(expectedValue, actualValue)
		return ok && cmp == 0
	}

	return convertedEqual(expectedValue, actualValue)
}

// convertedEqual reports whether expected converts to the type of actual
// without loss of data, and whether the result equals actual.
// A conversion of an integer to a string gives a character, not the digits.
// Thus this function does not use it.
func convertedEqual(expected, actual reflect.Value) bool {
	actualType := actual.Type()
	if isIntegerKind(expected.Kind()) && actualType.Kind() == reflect.String {
		return false
	}
	if !expected.CanConvert(actualType) {
		return false
	}

	converted := expected.Convert(actualType)
	if !reflect.DeepEqual(converted.Interface(), actual.Interface()) {
		return false
	}

	// A conversion that loses data does not give the initial value when it
	// converts back. An example is a slice that is longer than the array.
	expectedType := expected.Type()
	if !converted.CanConvert(expectedType) {
		return expected.Kind() == reflect.Slice && actualType.Kind() == reflect.Array &&
			expected.Len() == actualType.Len()
	}
	return reflect.DeepEqual(converted.Convert(expectedType).Interface(), expected.Interface())
}

func isNil(value any) bool {
	if value == nil {
		return true
	}

	switch reflect.TypeOf(value).Kind() {
	case reflect.Pointer, reflect.Map, reflect.Chan, reflect.Slice, reflect.Interface, reflect.Func:
		return reflect.ValueOf(value).IsNil()
	default:
		return false
	}
}

func isEmpty(value any) bool {
	if value == nil {
		return true
	}

	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String, reflect.Array, reflect.Slice, reflect.Map, reflect.Chan:
		return v.Len() == 0
	default:
		return false
	}
}

// isGreater checks if first value is greater than second.
func isGreater(first, second any) bool {
	return isLess(second, first)
}

// tryFastPathLess attempts a fast-path comparison for common types.
// Returns (result, true) if comparison was possible, (false, false) otherwise.
func tryFastPathLess(first, second any) (result, ok bool) {
	switch f := first.(type) {
	case int:
		if s, ok := second.(int); ok {
			return f < s, true
		}

	case int64:
		if s, ok := second.(int64); ok {
			return f < s, true
		}

	case uint64:
		if s, ok := second.(uint64); ok {
			return f < s, true
		}

	case float64:
		if s, ok := second.(float64); ok {
			return f < s, true
		}

	case string:
		if s, ok := second.(string); ok {
			return f < s, true
		}
	}

	return false, false
}

// isLess checks if first value is less than second, with optimized type checking.
func isLess(first, second any) bool {
	// Fast path for common numeric types with same type
	if result, ok := tryFastPathLess(first, second); ok {
		return result
	}

	// Fallback to reflection for other types
	fv := reflect.ValueOf(first)
	sv := reflect.ValueOf(second)

	// Handle numeric comparisons across different types
	if isNumericKind(fv.Kind()) && isNumericKind(sv.Kind()) {
		cmp, ok := compareNumeric(fv, sv)
		return ok && cmp < 0
	}

	// Type compatibility check for non-numeric types
	if fv.Kind() != sv.Kind() {
		return false
	}

	switch fv.Kind() {
	case reflect.String:
		return fv.String() < sv.String()
	default:
		return false
	}
}

// isNumericKind returns true if the kind is a numeric type.
func isNumericKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// compareFloat64 compares two float64 values.
func compareFloat64(f, s float64) int {
	if f < s {
		return -1
	} else if f > s {
		return 1
	}

	return 0
}

// compareInt64 compares two int64 values.
func compareInt64(f, s int64) int {
	if f < s {
		return -1
	} else if f > s {
		return 1
	}

	return 0
}

// compareUint64 compares two uint64 values.
func compareUint64(f, s uint64) int {
	if f < s {
		return -1
	} else if f > s {
		return 1
	}

	return 0
}

// compareMixedSignedUnsigned compares a signed int64 with an unsigned uint64.
func compareMixedSignedUnsigned(signed int64, unsigned uint64) int {
	if signed < 0 {
		return -1 // negative is always less than unsigned
	}
	// signed >= 0, safe to compare as uint64
	return compareUint64(uint64(signed), unsigned)
}

// compareMixedUnsignedSigned compares an unsigned uint64 with a signed int64.
func compareMixedUnsignedSigned(unsigned uint64, signed int64) int {
	if signed < 0 {
		return 1 // unsigned is always greater than negative
	}
	// signed >= 0, safe to compare as uint64
	return compareUint64(unsigned, uint64(signed))
}

// toBigFloat converts a numeric reflect.Value to a big.Float without loss of
// data. It returns false for NaN, because NaN has no order.
func toBigFloat(v reflect.Value) (*big.Float, bool) {
	switch {
	case isFloatKind(v.Kind()):
		f := v.Float()
		if math.IsNaN(f) {
			return nil, false
		}
		return new(big.Float).SetFloat64(f), true

	case isSignedKind(v.Kind()):
		return new(big.Float).SetInt64(v.Int()), true

	default:
		return new(big.Float).SetUint64(v.Uint()), true
	}
}

// compareNumeric compares two numeric values exactly and returns -1, 0, or 1.
// It compares signed, unsigned, and float types with each other. It returns
// false when a value is NaN.
func compareNumeric(fv, sv reflect.Value) (int, bool) {
	fk := fv.Kind()
	sk := sv.Kind()
	fSigned := isSignedKind(fk)
	sSigned := isSignedKind(sk)
	fFloat := isFloatKind(fk)
	sFloat := isFloatKind(sk)

	// A float64 holds each float32 value exactly.
	if fFloat && sFloat {
		f := fv.Float()
		s := sv.Float()
		if math.IsNaN(f) || math.IsNaN(s) {
			return 0, false
		}
		return compareFloat64(f, s), true
	}

	// A float64 does not hold all 64-bit integers. Thus compare an integer
	// with a float as big.Float values.
	if fFloat || sFloat {
		f, fOK := toBigFloat(fv)
		s, sOK := toBigFloat(sv)
		if !fOK || !sOK {
			return 0, false
		}
		return f.Cmp(s), true
	}

	// Both are integers (signed or unsigned)
	if fSigned && sSigned {
		return compareInt64(fv.Int(), sv.Int()), true
	}

	if !fSigned && !sSigned {
		return compareUint64(fv.Uint(), sv.Uint()), true
	}

	// Mixed signed/unsigned - need careful handling
	if fSigned {
		return compareMixedSignedUnsigned(fv.Int(), sv.Uint()), true
	}
	return compareMixedUnsignedSigned(fv.Uint(), sv.Int()), true
}

// isSignedKind returns true if the kind is a signed integer type.
func isSignedKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return true
	default:
		return false
	}
}

// isIntegerKind returns true if the kind is a signed or unsigned integer type.
func isIntegerKind(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	default:
		return false
	}
}

// isFloatKind returns true if the kind is a floating point type.
func isFloatKind(k reflect.Kind) bool {
	return k == reflect.Float32 || k == reflect.Float64
}

// errorAsTargetProblem returns why errors.As cannot use the target, or an
// empty string if it can. The target must be a non-nil pointer to an
// interface type or to a type that implements error.
func errorAsTargetProblem(target any) string {
	if target == nil {
		return "target is nil"
	}

	value := reflect.ValueOf(target)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return fmt.Sprintf("target %T is not a non-nil pointer", target)
	}

	elem := value.Type().Elem()
	if elem.Kind() != reflect.Interface && !elem.Implements(reflect.TypeFor[error]()) {
		return fmt.Sprintf("target %T does not point to an interface or an error type", target)
	}

	return ""
}
