package shell

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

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

func TestRepeatCommand(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		lines := []string{"", "s --compact", "", "regs", "", "next", "", ""}
		var calls []string
		config := Config{
			Execute: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
				calls = append(calls, strings.Join(args, " "))
				if args[0] == "next" {
					return false, errors.New("step failed")
				}
				return false, nil
			},
			Repeat: func(args []string) bool { return args[0] != "regs" },
		}
		read := func(_ shellReadRequest) scanResult {
			if len(lines) == 0 {
				return scanResult{eof: true}
			}
			line := lines[0]
			lines = lines[1:]
			return scanResult{line: line}
		}
		err := runLines(t.Context(), io.Discard, config, read, nil, interactive)
		if interactive {
			assert.NoError(t, err)
			assert.Equal(t, []string{"s --compact", "s --compact", "regs", "next"}, calls)
		} else {
			assert.Error(t, err)
			assert.Equal(t, []string{"s --compact", "regs", "next"}, calls)
		}
	}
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

func TestRunScript(t *testing.T) {
	var calls [][]string
	config := Config{
		Execute: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			calls = append(calls, args)
			if args[0] == "fail" {
				return false, errors.New("failed")
			}
			return false, nil
		},
	}
	var diagnostics strings.Builder
	input := strings.NewReader("\nfail\n'open\nrun '' x\\")
	err := Run(t.Context(), input, &diagnostics, config)
	assert.ErrorContains(t, err, "2 shell command")
	assert.Contains(t, diagnostics.String(), "ERROR: unfinished quote")
	assert.Equal(t, [][]string{{"fail"}, {"run", "", `x\`}}, calls)

	err = Run(t.Context(), iotest.ErrReader(io.ErrUnexpectedEOF), io.Discard, config)
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)

	reader, writer := io.Pipe()
	assert.NoError(t, reader.Close())
	err = Run(t.Context(), strings.NewReader("run"), writer, config)
	assert.ErrorIs(t, err, io.ErrClosedPipe)
	assert.ErrorContains(t, err, "writing shell prompt")
}

// A read error could execute a partial command. Keep complete lines and reject the fragment.
func TestRunScriptReadError(t *testing.T) {
	var calls []string
	config := Config{
		Execute: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			calls = append(calls, args[0])
			return args[0] == "write", nil
		},
	}
	input := io.MultiReader(strings.NewReader("list\nwrite abc"), iotest.ErrReader(io.ErrUnexpectedEOF))
	err := Run(t.Context(), input, io.Discard, config)
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Equal(t, []string{"list"}, calls)
}

type scriptInput struct {
	io.Reader

	closed chan struct{}
}

func (input *scriptInput) Close() error {
	close(input.closed)
	return nil
}

func TestRunScriptCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	input := &scriptInput{
		Reader: strings.NewReader("fail\n"),
		closed: make(chan struct{}),
	}
	config := Config{
		Execute: func(context.Context, []string, func() (string, error)) (bool, error) {
			cancel()
			return false, errors.New("failed")
		},
	}
	err := Run(ctx, input, io.Discard, config)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "1 shell command")

	select {
	case <-input.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("shell did not close the input")
	}
}
