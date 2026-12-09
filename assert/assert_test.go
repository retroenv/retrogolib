package assert

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"
	"unicode/utf8"
)

func TestEqual(t *testing.T) {
	tst := &errorCapture{}
	Equal(tst, 1, 1)
	if tst.failed {
		t.Error("Equal failed")
	}

	tst = &errorCapture{}
	Equal(tst, 1, 2)
	if !tst.failed {
		t.Error("Equal failed")
	}
}

func TestNotEqual(t *testing.T) {
	tst := &errorCapture{}
	NotEqual(tst, 1, 2)
	if tst.failed {
		t.Error("NotEqual failed")
	}

	tst = &errorCapture{}
	NotEqual(tst, 1, 1)
	if !tst.failed {
		t.Error("NotEqual failed")
	}
}

func TestNoError(t *testing.T) {
	tst := &errorCapture{}
	NoError(tst, nil)
	if tst.failed {
		t.Error("NoError failed")
	}

	tst = &errorCapture{}
	NoError(tst, errors.New("error"))
	if !tst.failed {
		t.Error("NoError failed")
	}
}

func TestError(t *testing.T) {
	tst := &errorCapture{}
	Error(tst, errors.New("error"))
	if tst.failed {
		t.Error("Error failed")
	}

	tst = &errorCapture{}
	Error(tst, nil)
	if !tst.failed {
		t.Error("Error failed")
	}
}

func TestErrorIs(t *testing.T) {
	tst := &errorCapture{}
	ErrorIs(tst, errors.New("error"), errors.New("error"))
	if !tst.failed {
		t.Error("ErrorIs failed")
	}

	tst = &errorCapture{}
	ErrorIs(tst, errors.New("error"), errors.New("other"))
	if !tst.failed {
		t.Error("ErrorIs failed")
	}

	tst = &errorCapture{}
	ErrorIs(tst, nil, errors.New("error"))
	if !tst.failed {
		t.Error("ErrorIs failed")
	}

	tst = &errorCapture{}
	err := errors.New("error")
	ErrorIs(tst, fmt.Errorf("wrapped: %w", err), err)
	if tst.failed {
		t.Error("ErrorIs failed")
	}
}

func TestTrue(t *testing.T) {
	tst := &errorCapture{}
	True(tst, true)
	if tst.failed {
		t.Error("True failed")
	}

	tst = &errorCapture{}
	True(tst, false)
	if !tst.failed {
		t.Error("True failed")
	}
}

func TestFalse(t *testing.T) {
	tst := &errorCapture{}
	False(tst, false)
	if tst.failed {
		t.Error("False failed")
	}

	tst = &errorCapture{}
	False(tst, true)
	if !tst.failed {
		t.Error("False failed")
	}
}

func TestInterfaceNilEqual(t *testing.T) {
	tst := &errorCapture{}
	Equal(tst, nil, nil)
	if tst.failed {
		t.Error("InterfaceNilEqual failed")
	}

	tst = &errorCapture{}
	Equal(tst, nil, 1)
	if !tst.failed {
		t.Error("InterfaceNilEqual failed")
	}
}

func TestLen(t *testing.T) {
	tst := &errorCapture{}
	Len(tst, []int{1, 2}, 2)
	if tst.failed {
		t.Error("Len failed")
	}

	tst = &errorCapture{}
	Len(tst, []int{}, 2)
	if !tst.failed {
		t.Error("Len failed")
	}

	// Test nil object
	tst = &errorCapture{}
	Len(tst, nil, 0)
	if !tst.failed {
		t.Error("Len should fail for nil")
	}

	// Test invalid type
	tst = &errorCapture{}
	Len(tst, 42, 1)
	if !tst.failed {
		t.Error("Len should fail for non-length type")
	}
}

func TestNotNil(t *testing.T) {
	tst := &errorCapture{}
	NotNil(tst, 1)
	if tst.failed {
		t.Error("NotNil failed")
	}

	tst = &errorCapture{}
	NotNil(tst, nil)
	if !tst.failed {
		t.Error("NotNil failed")
	}
}

func TestNil(t *testing.T) {
	tst := &errorCapture{}
	Nil(tst, nil)
	if tst.failed {
		t.Error("Nil failed")
	}

	tst = &errorCapture{}
	Nil(tst, 1)
	if !tst.failed {
		t.Error("Nil failed")
	}

	// Test nil slice
	var nilSlice []int
	tst = &errorCapture{}
	Nil(tst, nilSlice)
	if tst.failed {
		t.Error("Nil should pass for nil slice")
	}

	// Test nil function
	var nilFunc func()
	tst = &errorCapture{}
	Nil(tst, nilFunc)
	if tst.failed {
		t.Error("Nil should pass for nil function")
	}
}

func TestFail(t *testing.T) {
	tst := &errorCapture{}
	Fail(tst, "error", "msg %d", 1)
	if !tst.failed {
		t.Error("Fail failed")
	}
	if tst.errs[0].(string) != "error\nmsg 1" {
		t.Error("Fail failed")
	}
}

func TestContains(t *testing.T) {
	tst := &errorCapture{}
	Contains(tst, "hello world", "world")
	if tst.failed {
		t.Error("Contains failed")
	}

	tst = &errorCapture{}
	Contains(tst, "hello world", "foo")
	if !tst.failed {
		t.Error("Contains failed")
	}
}

func TestNotContains(t *testing.T) {
	tst := &errorCapture{}
	NotContains(tst, "hello world", "foo")
	if tst.failed {
		t.Error("NotContains failed")
	}

	tst = &errorCapture{}
	NotContains(tst, "hello world", "world")
	if !tst.failed {
		t.Error("NotContains failed")
	}
}

func TestPanics(t *testing.T) {
	tst := &errorCapture{}
	Panics(tst, func() { panic("test panic") })
	if tst.failed {
		t.Error("Panics failed")
	}

	tst = &errorCapture{}
	Panics(tst, func() {})
	if !tst.failed {
		t.Error("Panics failed")
	}
}

func TestNotPanics(t *testing.T) {
	tst := &errorCapture{}
	NotPanics(tst, func() {})
	if tst.failed {
		t.Error("NotPanics failed")
	}

	tst = &errorCapture{}
	NotPanics(tst, func() { panic("test panic") })
	if !tst.failed {
		t.Error("NotPanics failed")
	}
}

func TestEmpty(t *testing.T) {
	tst := &errorCapture{}
	Empty(tst, "")
	if tst.failed {
		t.Error("Empty failed for empty string")
	}

	tst = &errorCapture{}
	Empty(tst, []int{})
	if tst.failed {
		t.Error("Empty failed for empty slice")
	}

	tst = &errorCapture{}
	Empty(tst, make(map[string]int))
	if tst.failed {
		t.Error("Empty failed for empty map")
	}

	tst = &errorCapture{}
	Empty(tst, "hello")
	if !tst.failed {
		t.Error("Empty failed for non-empty string")
	}

	tst = &errorCapture{}
	Empty(tst, []int{1, 2})
	if !tst.failed {
		t.Error("Empty failed for non-empty slice")
	}
}

func TestNotEmpty(t *testing.T) {
	tst := &errorCapture{}
	NotEmpty(tst, "hello")
	if tst.failed {
		t.Error("NotEmpty failed for non-empty string")
	}

	tst = &errorCapture{}
	NotEmpty(tst, []int{1})
	if tst.failed {
		t.Error("NotEmpty failed for non-empty slice")
	}

	tst = &errorCapture{}
	NotEmpty(tst, "")
	if !tst.failed {
		t.Error("NotEmpty failed for empty string")
	}

	tst = &errorCapture{}
	NotEmpty(tst, []int{})
	if !tst.failed {
		t.Error("NotEmpty failed for empty slice")
	}
}

func TestGreater(t *testing.T) {
	tst := &errorCapture{}
	Greater(tst, 2, 1)
	if tst.failed {
		t.Error("Greater failed for 2 > 1")
	}

	tst = &errorCapture{}
	Greater(tst, 1.5, 1.0)
	if tst.failed {
		t.Error("Greater failed for 1.5 > 1.0")
	}

	tst = &errorCapture{}
	Greater(tst, "b", "a")
	if tst.failed {
		t.Error("Greater failed for \"b\" > \"a\"")
	}

	tst = &errorCapture{}
	Greater(tst, 1, 2)
	if !tst.failed {
		t.Error("Greater failed for 1 > 2")
	}

	tst = &errorCapture{}
	Greater(tst, 1, 1)
	if !tst.failed {
		t.Error("Greater failed for 1 > 1")
	}

	// Test incompatible types
	tst = &errorCapture{}
	Greater(tst, 1, "a")
	if !tst.failed {
		t.Error("Greater should fail for incompatible types")
	}
}

func TestGreaterOrEqual(t *testing.T) {
	tst := &errorCapture{}
	GreaterOrEqual(tst, 2, 1)
	if tst.failed {
		t.Error("GreaterOrEqual failed for 2 >= 1")
	}

	tst = &errorCapture{}
	GreaterOrEqual(tst, 1, 1)
	if tst.failed {
		t.Error("GreaterOrEqual failed for 1 >= 1")
	}

	tst = &errorCapture{}
	GreaterOrEqual(tst, 1, 2)
	if !tst.failed {
		t.Error("GreaterOrEqual failed for 1 >= 2")
	}
}

func TestLess(t *testing.T) {
	tst := &errorCapture{}
	Less(tst, 1, 2)
	if tst.failed {
		t.Error("Less failed for 1 < 2")
	}

	tst = &errorCapture{}
	Less(tst, 1.0, 1.5)
	if tst.failed {
		t.Error("Less failed for 1.0 < 1.5")
	}

	tst = &errorCapture{}
	Less(tst, "a", "b")
	if tst.failed {
		t.Error("Less failed for \"a\" < \"b\"")
	}

	tst = &errorCapture{}
	Less(tst, 2, 1)
	if !tst.failed {
		t.Error("Less failed for 2 < 1")
	}

	tst = &errorCapture{}
	Less(tst, 1, 1)
	if !tst.failed {
		t.Error("Less failed for 1 < 1")
	}
}

func TestLessOrEqual(t *testing.T) {
	tst := &errorCapture{}
	LessOrEqual(tst, 1, 2)
	if tst.failed {
		t.Error("LessOrEqual failed for 1 <= 2")
	}

	tst = &errorCapture{}
	LessOrEqual(tst, 1, 1)
	if tst.failed {
		t.Error("LessOrEqual failed for 1 <= 1")
	}

	tst = &errorCapture{}
	LessOrEqual(tst, 2, 1)
	if !tst.failed {
		t.Error("LessOrEqual failed for 2 <= 1")
	}

	// The float must not convert to the integer type before the comparison.
	tst = &errorCapture{}
	LessOrEqual(tst, 1.5, 1)
	if !tst.failed {
		t.Error("LessOrEqual should fail for 1.5 <= 1")
	}
}

func TestLessOrEqualCrossType(t *testing.T) {
	// Test uint64 vs int (common case from benchmark tests)
	tst := &errorCapture{}
	LessOrEqual(tst, uint64(162), int(165))
	if tst.failed {
		t.Error("LessOrEqual failed for uint64(162) <= int(165)")
	}

	tst = &errorCapture{}
	LessOrEqual(tst, uint64(165), int(165))
	if tst.failed {
		t.Error("LessOrEqual failed for uint64(165) <= int(165)")
	}

	tst = &errorCapture{}
	LessOrEqual(tst, uint64(166), int(165))
	if !tst.failed {
		t.Error("LessOrEqual should fail for uint64(166) <= int(165)")
	}

	// Test int vs uint64
	tst = &errorCapture{}
	LessOrEqual(tst, int(100), uint64(200))
	if tst.failed {
		t.Error("LessOrEqual failed for int(100) <= uint64(200)")
	}

	// Test negative int vs uint64
	tst = &errorCapture{}
	LessOrEqual(tst, int(-1), uint64(0))
	if tst.failed {
		t.Error("LessOrEqual failed for int(-1) <= uint64(0)")
	}

	// Test int vs float64
	tst = &errorCapture{}
	LessOrEqual(tst, int(10), float64(10.5))
	if tst.failed {
		t.Error("LessOrEqual failed for int(10) <= float64(10.5)")
	}

	// Test uint64 vs float64
	tst = &errorCapture{}
	LessOrEqual(tst, uint64(100), float64(100.0))
	if tst.failed {
		t.Error("LessOrEqual failed for uint64(100) <= float64(100.0)")
	}
}

func TestErrorContains(t *testing.T) {
	tst := &errorCapture{}
	ErrorContains(tst, errors.New("this is an error message"), "error message")
	if tst.failed {
		t.Error("ErrorContains failed")
	}

	tst = &errorCapture{}
	ErrorContains(tst, errors.New("this is an error message"), "foo")
	if !tst.failed {
		t.Error("ErrorContains failed")
	}

	tst = &errorCapture{}
	ErrorContains(tst, nil, "error")
	if !tst.failed {
		t.Error("ErrorContains failed for nil error")
	}
}

type testInterface interface {
	Method()
}

type testImpl struct{}

func (t testImpl) Method() {}

func TestImplements(t *testing.T) {
	tst := &errorCapture{}
	Implements(tst, (*testInterface)(nil), testImpl{})
	if tst.failed {
		t.Error("Implements failed")
	}

	tst = &errorCapture{}
	Implements(tst, (*testInterface)(nil), struct{}{})
	if !tst.failed {
		t.Error("Implements failed")
	}
}

func TestIsType(t *testing.T) {
	tst := &errorCapture{}
	IsType(tst, int(0), int(42))
	if tst.failed {
		t.Error("IsType failed for matching types")
	}

	tst = &errorCapture{}
	IsType(tst, int(0), "hello")
	if !tst.failed {
		t.Error("IsType should have failed for mismatched types")
	}

	tst = &errorCapture{}
	IsType(tst, testImpl{}, testImpl{})
	if tst.failed {
		t.Error("IsType failed for matching struct types")
	}

	tst = &errorCapture{}
	IsType(tst, testImpl{}, struct{}{})
	if !tst.failed {
		t.Error("IsType should have failed for mismatched struct types")
	}
}

func TestSuccessDoesNotCallHelper(t *testing.T) {
	errTest := errors.New("test")
	wrapped := fmt.Errorf("wrapped: %w", errTest)
	var target interface{ Unwrap() error }
	tst := &errorCapture{}

	Equal(tst, 1, 1)
	NotEqual(tst, 1, 2)
	NoError(tst, nil)
	Error(tst, errTest)
	ErrorIs(tst, wrapped, errTest)
	ErrorAs(tst, wrapped, &target)
	ErrorContains(tst, wrapped, "test")
	True(tst, true)
	False(tst, false)
	Len(tst, "a", 1)
	Nil(tst, nil)
	NotNil(tst, 1)
	Contains(tst, "ab", "a")
	NotContains(tst, "ab", "c")
	Panics(tst, func() { panic("test panic") })
	NotPanics(tst, func() {})
	Empty(tst, "")
	NotEmpty(tst, "a")
	Greater(tst, 2, 1)
	GreaterOrEqual(tst, 1, 1)
	Less(tst, 1, 2)
	LessOrEqual(tst, 1, 1)
	Implements(tst, (*error)(nil), errTest)
	IsType(tst, 0, 1)

	if tst.failed {
		t.Errorf("assertion failed: %v", tst.errs)
	}
	if tst.helpers != 0 {
		t.Errorf("Helper called %d times on success", tst.helpers)
	}
}

type errorCapture struct {
	errs    []any
	failed  bool
	helpers int
}

func (e *errorCapture) Helper() {
	e.helpers++
}

func (e *errorCapture) Error(args ...any) {
	e.errs = slices.Clone(args)
}

func (e *errorCapture) FailNow() {
	e.failed = true
}

// Additional edge case tests
func TestEqual_EdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		expected any
		actual   any
		wantFail bool
	}{
		{"nil vs nil", nil, nil, false},
		{"nil vs zero int", nil, 0, true},
		{"zero vs zero", 0, 0, false},
		{"empty string vs empty string", "", "", false},
		{"slice comparison", []int{1, 2}, []int{1, 2}, false},
		{"different slice", []int{1, 2}, []int{2, 1}, true},
		{"type conversion", 42, int64(42), false},
		{"integer to float", 1, 1.0, false},
		{"named integer type", 5, time.Duration(5), false},
		{"string to byte slice", "ab", []byte("ab"), false},
		{"slice to array of same length", []int{1, 2}, [2]int{1, 2}, false},
		{"integer overflows the actual type", 256, uint8(0), true},
		{"unsigned to signed", uint8(255), int8(-1), true},
		{"integer to string", 65, "A", true},
		{"float to integer", 1.5, 1, true},
		{"float64 to float32", 0.1, float32(0.1), true},
		{"large integer to float", uint64(1<<53 + 1), float64(1 << 53), true},
		{"NaN", math.NaN(), math.NaN(), true},
		{"slice longer than array", []int{1, 2, 3}, [2]int{1, 2}, true},
		{"invalid UTF-8 to rune slice", "\xff", []rune{utf8.RuneError}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tst := &errorCapture{}
			Equal(tst, tt.expected, tt.actual)
			if tst.failed != tt.wantFail {
				t.Errorf("Equal() failed = %v, wantFail = %v", tst.failed, tt.wantFail)
			}
		})
	}
}

type AssertTestError struct {
	msg string
}

func (e *AssertTestError) Error() string {
	return e.msg
}

type AssertTestSecondError struct {
	msg string
}

func (e *AssertTestSecondError) Error() string {
	return e.msg
}

func TestErrorAs_EdgeCases(t *testing.T) {
	tst := &errorCapture{}
	var pathErr *AssertTestError
	ErrorAs(tst, &AssertTestError{msg: "test"}, &pathErr)
	if tst.failed {
		t.Error("ErrorAs should pass for matching error type")
	}

	tst = &errorCapture{}
	var wrongType *AssertTestSecondError
	ErrorAs(tst, &AssertTestError{msg: "test"}, &wrongType)
	if !tst.failed {
		t.Error("ErrorAs should fail for non-matching error type")
	}
}

func TestReachableInputDoesNotPanic(t *testing.T) {
	tests := map[string]func(t Testing){
		"message is not a string":      func(t Testing) { True(t, false, 1) },
		"slice shorter than array":     func(t Testing) { Equal(t, []int{1}, [3]int{}) },
		"nil object":                   func(t Testing) { Implements(t, (*fmt.Stringer)(nil), nil) },
		"nil interface type":           func(t Testing) { Implements(t, nil, 1) },
		"interface type not a pointer": func(t Testing) { Implements(t, 1, 1) },
		"pointer to a non-interface":   func(t Testing) { Implements(t, (*int)(nil), 1) },
		"nil panic function":           func(t Testing) { Panics(t, nil) },
		"nil ErrorAs target":           func(t Testing) { ErrorAs(t, errors.New("e"), nil) },
		"ErrorAs target not a pointer": func(t Testing) { ErrorAs(t, errors.New("e"), AssertTestError{}) },
		"nil ErrorAs pointer":          func(t Testing) { ErrorAs(t, errors.New("e"), (*error)(nil)) },
		"ErrorAs target of int":        func(t Testing) { ErrorAs(t, errors.New("e"), new(int)) },
	}

	for name, assertion := range tests {
		t.Run(name, func(t *testing.T) {
			mock := &errorCapture{}
			assertion(mock)
			if !mock.failed {
				t.Error("assertion did not fail")
			}
		})
	}
}

func TestGreaterMixedNumericTypes(t *testing.T) {
	Greater(t, 10, uint(5))
	Greater(t, 1.5, 1)
	GreaterOrEqual(t, uint8(2), -1)
}

// A struct type is comparable when it has an interface field. The comparison
// panics when the field holds a slice or a map.
func TestEqualInterfaceFieldDoesNotPanic(t *testing.T) {
	type container struct {
		Value any
	}

	Equal(t, container{[]int{1}}, container{[]int{1}})
	Equal(t, container{map[string]int{"a": 1}}, container{map[string]int{"a": 1}})
	Equal(t, [1]any{[]int{1}}, [1]any{[]int{1}})
	NotEqual(t, container{[]int{1}}, container{[]int{2}})
}

func TestFailMessageWithoutArguments(t *testing.T) {
	tst := &errorCapture{}
	Fail(tst, "error", "100% wrong")
	if tst.errs[0].(string) != "error\n100% wrong" {
		t.Errorf("unexpected message: %q", tst.errs[0])
	}
}
