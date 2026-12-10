package dynlib

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestMissingLibrary(t *testing.T) {
	for range 2 {
		lib, err := LoadFunctions("retrogolib-missing-library", nil)
		assert.Error(t, err)
		assert.Equal(t, uintptr(0), lib)
	}
}

func TestMissingSymbol(t *testing.T) {
	var missing func()
	err := registerFunction(0, "retrogolib_missing_symbol", &missing)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "retrogolib_missing_symbol")
}

// The error must keep the cause for each candidate. The cause for the first
// library is frequently more important than a "not found" error for the last.
func TestLoadFirstReportsAllErrors(t *testing.T) {
	err := LoadFirst([]string{"retrogolib-first-library", "retrogolib-second-library"}, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "retrogolib-first-library")
	assert.Contains(t, err.Error(), "retrogolib-second-library")
}

func TestLoadFirstWithoutNames(t *testing.T) {
	assert.ErrorIs(t, LoadFirst(nil, nil), ErrNoLibraryNames)
	assert.ErrorIs(t, LoadFirst([]string{}, nil), ErrNoLibraryNames)
}
