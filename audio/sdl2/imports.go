package sdl2

import (
	"sync"

	sdllibrary "github.com/retroenv/retrogolib/internal/sdl2"
)

var (
	GetError           func() string
	OpenAudioDevice    func(device *byte, iscapture int32, desired, obtained *AudioSpec, allowedChanges int32) AudioDeviceID
	CloseAudioDevice   func(dev AudioDeviceID)
	PauseAudioDevice   func(dev AudioDeviceID, pauseOn int32)
	QueueAudio         func(dev AudioDeviceID, data []byte, length uint32) int32
	GetQueuedAudioSize func(dev AudioDeviceID) uint32
)

var setupLibrary = sync.OnceValue(func() error {
	return sdllibrary.LoadFunctions(map[string]any{
		"SDL_GetError":           &GetError,
		"SDL_OpenAudioDevice":    &OpenAudioDevice,
		"SDL_CloseAudioDevice":   &CloseAudioDevice,
		"SDL_PauseAudioDevice":   &PauseAudioDevice,
		"SDL_QueueAudio":         &QueueAudio,
		"SDL_GetQueuedAudioSize": &GetQueuedAudioSize,
	})
})
