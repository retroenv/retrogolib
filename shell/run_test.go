package shell

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

// The tokenizer removed path separators before ordinary characters.
func TestShellPathBackslashes(t *testing.T) {
	args, err := Split(`upload "C:\my files\rom.nes" sd:/test\ game`)
	assert.NoError(t, err)
	assert.Equal(t, []string{"upload", `C:\my files\rom.nes`, "sd:/test game"}, args)
	args, err = Split(`upload \\host\share\ sd:/dest`)
	assert.NoError(t, err)
	assert.Equal(t, []string{"upload", `\\host\share sd:/dest`}, args)
}

// A tool can change its prompt and stop the session without a device or a terminal.
func TestRunCallbacks(t *testing.T) {
	var diagnostics strings.Builder
	prompt := "tool> "
	var calls []string
	config := Config{
		Execute: func(ctx context.Context, args []string, readAnswer func() (string, error)) (bool, error) {
			assert.NoError(t, ctx.Err())
			assert.True(t, readAnswer == nil)
			calls = append(calls, strings.Join(args, "|"))
			prompt = "next> "
			return args[0] == "stop", nil
		},
		Prompt: func() string { return prompt },
	}

	input := strings.NewReader("set 'two words'\nstop\nignored\n")
	assert.NoError(t, Run(t.Context(), input, &diagnostics, config))
	assert.Equal(t, []string{"set|two words", "stop"}, calls)
	assert.Equal(t, "tool> next> ", diagnostics.String())
}

func TestRunErrors(t *testing.T) {
	input := strings.NewReader("fail\n")
	assert.ErrorContains(t, Run(t.Context(), input, io.Discard, Config{}), "callback")
	config := Config{
		Execute: func(context.Context, []string, func() (string, error)) (bool, error) {
			return true, errors.New("command failed")
		},
	}
	var diagnostics strings.Builder
	assert.ErrorContains(t, Run(t.Context(), input, &diagnostics, config), "1 shell command")
	assert.Equal(t, "> ERROR: command failed\n", diagnostics.String())
}
