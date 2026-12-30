package arch

import (
	"slices"
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestSystem_String(t *testing.T) {
	assert.Equal(t, "nes", NES.String())
}

func TestSystem_IsValid(t *testing.T) {
	tests := []struct {
		name   string
		system System
		want   bool
	}{
		{"supported", NES, true},
		{"empty", "", false},
		{"unknown", "invalid", false},
		{"upper case", "NES", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.system.IsValid()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSystemFromString(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   System
		wantOk bool
	}{
		{"lower case", "nes", NES, true},
		{"upper case", "NES", NES, true},
		{"empty", "", "", false},
		{"unknown", "invalid", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := SystemFromString(tt.input)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOk, ok)
		})
	}
}

func TestSupportedSystems(t *testing.T) {
	got := SupportedSystems()
	assert.NotEmpty(t, got)

	unique := set.NewFromSlice(got)
	assert.Len(t, unique, len(got), "supported systems must be unique")

	// A change to the returned slice must not change the package data.
	want := slices.Clone(got)
	got[0] = System("modified")
	assert.Equal(t, want, SupportedSystems())
}

// Integration test to ensure SystemFromString works for all supported systems
func TestSystemFromStringWorksForAllSupported(t *testing.T) {
	supported := SupportedSystems()
	for _, sys := range supported {
		got, ok := SystemFromString(sys.String())
		assert.True(t, ok, "SystemFromString should work for supported system %s", sys)
		assert.Equal(t, sys, got)
	}
}
