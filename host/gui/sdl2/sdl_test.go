package sdl2

import (
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/host/gui"
	"github.com/retroenv/retrogolib/host/input"
)

func TestKeyMapping(t *testing.T) {
	assert.Equal(t, input.Apostrophe, keyMapping[K_QUOTE])
	assert.Equal(t, input.Period, keyMapping[K_PERIOD])
	assert.Equal(t, input.CapsLock, keyMapping[K_CAPSLOCK])
	assert.Equal(t, input.NumLock, keyMapping[K_NUMLOCKCLEAR])
	assert.Equal(t, input.KPEqual, keyMapping[K_KP_EQUALS])
	assert.Equal(t, input.Menu, keyMapping[K_APPLICATION])
	assert.Equal(t, input.GraveAccent, keyMapping[K_BACKQUOTE])
	assert.Equal(t, input.KPComma, keyMapping[K_KP_COMMA])
}

func TestCleanupSDL(t *testing.T) {
	var calls []string

	originalDestroyTexture := DestroyTexture
	originalDestroyRenderer := DestroyRenderer
	originalDestroyWindow := DestroyWindow
	defer func() {
		DestroyTexture = originalDestroyTexture
		DestroyRenderer = originalDestroyRenderer
		DestroyWindow = originalDestroyWindow
	}()

	DestroyTexture = func(uintptr) {
		calls = append(calls, "texture")
	}
	DestroyRenderer = func(uintptr) {
		calls = append(calls, "renderer")
	}
	DestroyWindow = func(uintptr) {
		calls = append(calls, "window")
	}

	cleanupSDL(1, 2, 3)

	assert.Equal(t, []string{"texture", "renderer", "window"}, calls)
}

func TestSetupFailureCleanup(t *testing.T) {
	preserveSDL(t)
	for _, stage := range []string{"window", "renderer", "texture"} {
		t.Run(stage, func(t *testing.T) {
			message := "original error"
			var destroyed []string
			GetError = func() string {
				return message
			}
			DestroyWindow = func(uintptr) {
				destroyed = append(destroyed, "window")
				message = "cleanup error"
			}
			DestroyRenderer = func(uintptr) {
				destroyed = append(destroyed, "renderer")
				message = "cleanup error"
			}
			CreateWindow = func(string, int32, int32, int32, int32, uint32) uintptr {
				if stage == "window" {
					return 0
				}
				return 1
			}
			CreateRenderer = func(uintptr, int32, uint32) uintptr {
				if stage == "renderer" {
					return 0
				}
				return 2
			}
			CreateTexture = func(uintptr, uint32, int32, int32, int32) uintptr {
				return 0
			}
			_, _, _, err := setupSDL(gui.Dimensions{
				Width:       16,
				Height:      16,
				ScaleFactor: 1,
			}, setupBackend{})
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "original error")
			switch stage {
			case "window":
				assert.Len(t, destroyed, 0)
			case "renderer":
				assert.Equal(t, []string{"window"}, destroyed)
			case "texture":
				assert.Equal(t, []string{"renderer", "window"}, destroyed)
			}
		})
	}
}

// preserveSDL restores the SDL function variables when the test ends.
func preserveSDL(t *testing.T) {
	t.Helper()

	window := CreateWindow
	renderer := CreateRenderer
	texture := CreateTexture
	destroyWindow := DestroyWindow
	destroyRenderer := DestroyRenderer
	getError := GetError
	t.Cleanup(func() {
		CreateWindow = window
		CreateRenderer = renderer
		CreateTexture = texture
		DestroyWindow = destroyWindow
		DestroyRenderer = destroyRenderer
		GetError = getError
	})
}

type setupBackend struct{ gui.Backend }

func (setupBackend) WindowTitle() string { return "setup test" }

// SDL_events.h of SDL2 defines SDL_LASTEVENT as 0xFFFF.
func TestLastEventValue(t *testing.T) {
	assert.Equal(t, 0xFFFF, SDL_LASTEVENT)
}

func TestSetupNilBackend(t *testing.T) {
	render, cleanup, err := Setup(nil)
	assert.ErrorIs(t, err, gui.ErrNilBackend)
	assert.True(t, render == nil)
	assert.True(t, cleanup == nil)
}
