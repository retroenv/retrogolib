package arch

import (
	"slices"
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/set"
)

func TestArchitecture_String(t *testing.T) {
	assert.Equal(t, "z80", Z80.String())
}

func TestArchitecture_IsValid(t *testing.T) {
	tests := []struct {
		name string
		arch Architecture
		want bool
	}{
		{"supported", Z80, true},
		{"empty", "", false},
		{"unknown", "invalid", false},
		{"upper case", "Z80", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.arch.IsValid()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFromString(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   Architecture
		wantOk bool
	}{
		{"lower case", "z80", Z80, true},
		{"upper case", "Z80", Z80, true},
		{"empty", "", "", false},
		{"unknown", "invalid", "", false},
		{"legacy m68000 identifier", "m68000", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := FromString(tt.input)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOk, ok)
		})
	}
}

func TestSupportedArchitectures(t *testing.T) {
	got := SupportedArchitectures()
	assert.NotEmpty(t, got)

	unique := set.NewFromSlice(got)
	assert.Len(t, unique, len(got), "supported architectures must be unique")

	// A change to the returned slice must not change the package data.
	want := slices.Clone(got)
	got[0] = Architecture("modified")
	assert.Equal(t, want, SupportedArchitectures())
}

// Integration test to ensure FromString works for all supported architectures
func TestFromStringWorksForAllSupported(t *testing.T) {
	supported := SupportedArchitectures()
	for _, arch := range supported {
		got, ok := FromString(arch.String())
		assert.True(t, ok, "FromString should work for supported architecture %s", arch)
		assert.Equal(t, arch, got)
	}
}
