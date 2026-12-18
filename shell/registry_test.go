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
	"github.com/retroenv/retrogolib/shell"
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

// The forms of help and the mistakes that users try. Help runs. A mistake gets a suggestion.
func TestRegistryHelpFormsAndSuggestions(t *testing.T) {
	run := func(line string) (string, string, []string) {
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
		_ = sh.Run(context.Background(), strings.NewReader(line+"\n"), &output, &diagnostics)
		return output.String(), diagnostics.String(), called
	}

	for _, line := range []string{"rom ?", "rom help", "?rom", "rom /?", "rom -?", "help rom ?", "? rom"} {
		output, _, called := run(line)
		assert.Contains(t, output, "rom deploy", line)
		assert.Empty(t, called, line)
	}
	output, _, called := run("rom run --json ?")
	assert.Contains(t, output, "Command rom run.")
	assert.NotContains(t, output, "rom deploy")
	assert.Empty(t, called)
	output, _, _ = run("help ?")
	assert.Contains(t, output, "exit")

	// A command without subcommands takes help as an operand, such as a file name.
	_, _, called = run("rom run help")
	assert.Equal(t, []string{"rom run:help"}, called)

	tests := map[string]string{
		"romm":      "Did you mean rom?",
		"rom rnu x": "Did you mean rom run x?",
		"ROM RUN a": "Did you mean rom run a?",
		"DEL a":     "Did you mean rm a?",
		"dir":       "Did you mean ls?",
		"man rom":   "Did you mean help rom?",
		"q":         "Did you mean exit?",
	}
	for line, want := range tests {
		_, diagnostics, _ := run(line)
		assert.Contains(t, diagnostics, want, line)
	}
	// An operand of a correct command gets no suggestion.
	_, diagnostics, _ := run("rom run rm")
	assert.Contains(t, diagnostics, "rom run failed")
	assert.NotContains(t, diagnostics, "Did you mean")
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
	bad.AddSubcommandWithFlags("broken", "", func([]string) int {
		return 0
	}, func() (*flag.FlagSet, error) {
		return nil, errors.New("bad flags")
	})
	assert.Error(t, sh.RegisterCLI(bad))
	insert, _ = sh.Complete("bro")
	assert.Empty(t, insert)
}

func TestDirectories(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.Mkdir("a folder", 0o700))
	assert.NoError(t, os.WriteFile("a file", nil, 0o600))
	insert, _ := shell.Directories("a", 0)
	assert.Equal(t, "\\ folder/", insert)
	insert, _ = shell.Files("a", 0)
	assert.Equal(t, "\\ f", insert)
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

func TestFilesWithExtensions(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.Mkdir("games", 0o700))
	for _, name := range []string{"game.nes", "GAME2.NES", "disk.fds", "game.txt"} {
		assert.NoError(t, os.WriteFile(name, nil, 0o600))
	}
	complete := shell.FilesWithExtensions(".nes", ".fds")
	_, names := complete("", 0)
	assert.Equal(t, []string{"GAME2.NES", "disk.fds", "game.nes", "games/"}, names)
	insert, _ := complete("game.", 0)
	assert.Equal(t, "nes ", insert)
}