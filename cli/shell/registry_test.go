package shell_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/cli"
	"github.com/retroenv/retrogolib/cli/shell"
)

func ExampleRegistry_Register() {
	sh := shell.New(shell.Config{})
	err := sh.Register(shell.Command{
		Name:        "say hello",
		Aliases:     []string{"hello"},
		Description: "Print a greeting.",
		Run: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			fmt.Println("Hello,", strings.Join(args, " "))
			return false, nil
		},
	})
	if err != nil {
		panic(err)
	}
	input := strings.NewReader("hello Ada\nexit\n")
	if err := sh.Run(context.Background(), input, os.Stdout, io.Discard); err != nil {
		panic(err)
	}
	// Output: Hello, Ada
}

func runRegistryLine(t *testing.T, line string, wantFailure bool) (string, string, []string) {
	t.Helper()
	var called []string
	sh := shell.New(shell.Config{})
	register := func(name string, fail bool) {
		assert.NoError(t, sh.Register(shell.Command{
			Name:        name,
			Description: "Command " + name + ".",
			Run: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
				called = append(called, name+":"+strings.Join(args, ","))
				if fail {
					return false, fmt.Errorf("%s failed", name)
				}
				return false, nil
			},
		}))
	}
	register("rom", true)
	register("rom run", true)
	register("rom deploy", false)
	register("rm", false)
	register("ls", false)

	var output, diagnostics bytes.Buffer
	err := sh.Run(t.Context(), strings.NewReader(line+"\n"), &output, &diagnostics)
	if wantFailure {
		assert.ErrorContains(t, err, "1 shell command", line)
	} else {
		assert.NoError(t, err)
	}

	return output.String(), diagnostics.String(), called
}

func TestRegistryHelpForms(t *testing.T) {
	for _, line := range []string{
		"rom ?", "rom help", "?rom", "rom /?", "rom -?", "help rom ?", "? rom", "rom -h", "rom --help",
	} {
		output, _, called := runRegistryLine(t, line, false)
		assert.Contains(t, output, "rom deploy", line)
		assert.Empty(t, called, line)
	}
	output, _, called := runRegistryLine(t, "rom run --json ?", false)
	assert.Contains(t, output, "Command rom run.")
	assert.NotContains(t, output, "rom deploy")
	assert.Empty(t, called)
	output, _, _ = runRegistryLine(t, "help ?", false)
	assert.Contains(t, output, "exit")

	// A command without subcommands takes help as an operand, such as a file name.
	_, _, called = runRegistryLine(t, "rom run help", true)
	assert.Equal(t, []string{"rom run:help"}, called)
}

// A built-in command reported that it takes no arguments.
func TestBuiltinHelpFlag(t *testing.T) {
	for _, name := range []string{"clear", "exit", "help", "history"} {
		for _, flag := range []string{"--help", "-h"} {
			line := name + " " + flag
			output, _, _ := runRegistryLine(t, line, false)
			assert.True(t, strings.HasPrefix(output, name+" "), line+": "+output)
		}
	}
	_, diagnostics, _ := runRegistryLine(t, "history --all", true)
	assert.Contains(t, diagnostics, "history takes no arguments")

	// A registered help command also gets the request.
	var requests [][]string
	sh := shell.New(shell.Config{})
	assert.NoError(t, sh.Register(shell.Command{
		Name: "help",
		Run: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			requests = append(requests, args)
			return false, nil
		},
	}))
	assert.NoError(t, sh.Run(t.Context(), strings.NewReader("history --help\nhelp --help\n"), io.Discard, io.Discard))
	assert.Equal(t, [][]string{{"history"}, {"--help"}}, requests)
}

func TestRegistrySuggestions(t *testing.T) {
	tests := map[string]string{
		"romm":       "Did you mean rom?",
		"rom rnu x":  "Did you mean rom run x?",
		"rom de --a": "Did you mean rom deploy --a?",
		"exxxx":      "Did you mean exit?",
		"ROM RUN a":  "Did you mean rom run a?",
		"DEL a":      "Did you mean rm a?",
		"dir":        "Did you mean ls?",
		"man rom":    "Did you mean help rom?",
		"q":          "Did you mean exit?",
	}
	for line, want := range tests {
		_, diagnostics, _ := runRegistryLine(t, line, true)
		assert.Contains(t, diagnostics, want, line)
	}
	// An operand of a correct command gets no suggestion.
	_, diagnostics, _ := runRegistryLine(t, "rom run rm", true)
	assert.Contains(t, diagnostics, "rom run failed")
	assert.NotContains(t, diagnostics, "Did you mean")
	_, diagnostics, _ = runRegistryLine(t, "rxx", true)
	assert.Contains(t, diagnostics, "unknown command")
	assert.NotContains(t, diagnostics, "Did you mean")
}

func TestRegistryRouting(t *testing.T) {
	var calls []string
	record := func(name string) func(context.Context, []string, func() (string, error)) (bool, error) {
		return func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			calls = append(calls, name+":"+strings.Join(args, ","))
			return false, nil
		}
	}
	sh := shell.New(shell.Config{
		Complete: func(line string) (string, []string) { return "fallback " + line, nil },
		Execute:  record("fallback"),
	})

	for _, name := range []string{"rom", "rom help", "rom run", "help", "exit"} {
		assert.NoError(t, sh.Register(shell.Command{
			Name: name,
			Run:  record(name),
		}))
	}

	input := strings.NewReader("rom help\nrom run -h\n?rom\nexit\n'rom run' a\n")
	assert.NoError(t, sh.Run(t.Context(), input, io.Discard, io.Discard))
	assert.Equal(t, []string{"rom help:", "rom run:-h", "help:rom", "exit:", "fallback:rom run,a"}, calls)
	insert, _ := sh.Complete("other")
	assert.Equal(t, "fallback other", insert)
	insert, _ = sh.Complete("rom run other")
	assert.Empty(t, insert)
}

// An implicit group could become an unrelated command after a handler error.
func TestSuggestionKeepsCommandGroup(t *testing.T) {
	sh := shell.New(shell.Config{})
	for _, name := range []string{"rom run", "rm"} {
		assert.NoError(t, sh.Register(shell.Command{
			Name: name,
			Run: func(context.Context, []string, func() (string, error)) (bool, error) {
				return false, errors.New("read failed")
			},
		}))
	}

	var diagnostics bytes.Buffer
	input := strings.NewReader("rom run test\nrom rnu test\nROM RUN game\nROM\n")
	err := sh.Run(t.Context(), input, io.Discard, &diagnostics)
	assert.ErrorContains(t, err, "4 shell command")
	assert.NotContains(t, diagnostics.String(), "Did you mean rm")
	assert.Contains(t, diagnostics.String(), "Did you mean rom run test?")
	assert.Contains(t, diagnostics.String(), "Did you mean rom run game?")
	assert.Equal(t, 2, strings.Count(diagnostics.String(), "Did you mean"))
}

// Suggestions lost quotes and empty arguments. Check the arguments when the user enters the hint.
func TestSuggestionPreservesOperands(t *testing.T) {
	_, diagnostics, _ := runRegistryLine(t, "DEL 'my game.nes' '' \"can't\" 'end\\'", true)
	_, hint, ok := strings.Cut(diagnostics, "Did you mean ")
	assert.True(t, ok)
	hint, _, ok = strings.Cut(hint, "?\n")
	assert.True(t, ok)
	args, err := shell.Split(hint)
	assert.NoError(t, err)
	assert.Equal(t, []string{"rm", "my game.nes", "", "can't", "end\\"}, args)
}

type helpWriter struct {
	written bool
}

func (w *helpWriter) Write(p []byte) (int, error) {
	if w.written {
		return 0, io.ErrClosedPipe
	}
	w.written = true
	return len(p), nil
}

// A failed write of flag help could report success.
func TestHelpFlagWriteError(t *testing.T) {
	sh := shell.New(shell.Config{})
	flags := flag.NewFlagSet("read", flag.ContinueOnError)
	flags.Bool("verbose", false, "Show details.")
	assert.NoError(t, sh.Register(shell.Command{
		Name: "read",
		Arguments: shell.Arguments{
			Flags: flags,
		},
		Run: func(context.Context, []string, func() (string, error)) (bool, error) {
			return false, nil
		},
	}))

	var diagnostics bytes.Buffer
	err := sh.Run(t.Context(), strings.NewReader("help read\n"), &helpWriter{}, &diagnostics)
	assert.ErrorContains(t, err, "1 shell command")
	assert.Contains(t, diagnostics.String(), io.ErrClosedPipe.Error())
}

func TestRegistry(t *testing.T) {
	sh := shell.New(shell.Config{})
	flags := flag.NewFlagSet("set", flag.ContinueOnError)
	flags.Bool("force", false, "Replace the value.")
	var called []string
	cmd := shell.Command{
		Name:        "color set",
		Aliases:     []string{"paint"},
		Description: "Choose a color.",
		Arguments: shell.Arguments{
			Flags:      flags,
			Positional: []string{"color"},
			Values:     map[string]shell.ValueFunc{"color": shell.Choices("blue", "green")},
		},
		Run: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
			called = append(called, args...)
			return false, nil
		},
	}
	assert.NoError(t, sh.Register(cmd))
	cmd.Name = "other"
	assert.Error(t, sh.Register(cmd))
	tests := map[string]string{
		"color s":          "et ",
		"help color s":     "et ",
		"? color s":        "et ",
		"paint --fo":       "rce ",
		"paint --force=fa": "lse ",
		"paint --force bl": "ue ",
		"oth":              "",
	}
	for line, want := range tests {
		insert, _ := sh.Complete(line)
		assert.Equal(t, want, insert)
	}

	var out bytes.Buffer
	input := strings.NewReader("help paint\ncolor set blue\npaint green\nclear\nhistory\nexit\npaint red\n")
	assert.NoError(t, sh.Run(t.Context(), input, &out, io.Discard))
	assert.Equal(t, []string{"blue", "green"}, called)
	assert.Contains(t, out.String(), "Choose a color.")
	assert.Contains(t, out.String(), "-force")
	assert.NotContains(t, out.String(), "\x1b")
}

func TestRegistrationRejectsInvalidPaths(t *testing.T) {
	sh := shell.New(shell.Config{})
	assert.ErrorContains(t, sh.Register(shell.Command{}), "missing command handler")

	for _, alias := range []string{"", "two  words", "two\twords", "valid"} {
		err := sh.Register(shell.Command{
			Name:    "valid",
			Aliases: []string{alias},
			Run: func(context.Context, []string, func() (string, error)) (bool, error) {
				return false, nil
			},
		})
		assert.Error(t, err, alias)
		insert, _ := sh.Complete("val")
		assert.Empty(t, insert)
	}
}

func TestRegisterCLI(t *testing.T) {
	root := cli.NewCommand("demo", "Demo")
	var called []string
	root.AddSubcommandWithFlags("read", "Read input.", func(args []string) int {
		called = args
		return 2
	}, func() (*flag.FlagSet, error) {
		flags := flag.NewFlagSet("read", flag.ContinueOnError)
		flags.String("file", "", "Input file.")
		return flags, nil
	})
	root.AddAlias("r", "read")
	sh := shell.New(shell.Config{})
	assert.NoError(t, sh.RegisterCLI(root))
	insert, _ := sh.Complete("r --fi")
	assert.Equal(t, "le ", insert)
	var diagnostics bytes.Buffer
	assert.Error(t, sh.Run(t.Context(), strings.NewReader("r --file a\n"), io.Discard, &diagnostics))
	assert.Equal(t, []string{"--file", "a"}, called)
	assert.Contains(t, diagnostics.String(), "status 2")
	bad := cli.NewCommand("bad", "Invalid options.")
	bad.AddSubcommand("valid", "Valid command.", func([]string) int {
		return 0
	})
	bad.AddSubcommandWithFlags("broken", "", func([]string) int {
		return 0
	}, func() (*flag.FlagSet, error) {
		return nil, errors.New("bad flags")
	})
	assert.Error(t, sh.RegisterCLI(bad))
	for _, prefix := range []string{"bro", "val"} {
		insert, _ = sh.Complete(prefix)
		assert.Empty(t, insert)
	}

	insert, _ = sh.Complete("rea")
	assert.Equal(t, "d ", insert)
}

// ? is a short name for help.
func TestHelpAlias(t *testing.T) {
	sh := shell.New(shell.Config{})
	assert.NoError(t, sh.Register(shell.Command{
		Name:        "color set",
		Description: "Choose a color.",
		Run:         func(context.Context, []string, func() (string, error)) (bool, error) { return false, nil },
	}))
	var out bytes.Buffer
	assert.NoError(t, sh.Run(t.Context(), strings.NewReader("?\n? color\n"), &out, io.Discard))
	assert.Equal(t, 2, strings.Count(out.String(), "Choose a color."))
	assert.Contains(t, out.String(), "? does the same")
}
