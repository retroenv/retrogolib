package shell_test

import (
	"flag"
	"os"
	"testing"

	"github.com/retroenv/retrogolib/assert"
	"github.com/retroenv/retrogolib/cli/shell"
)

func TestArgumentCompletion(t *testing.T) {
	flags := flag.NewFlagSet("paint", flag.ContinueOnError)
	flags.String("color", "", "Color name.")
	flags.Bool("v", false, "Show details.")
	spec := shell.Arguments{
		Flags:      flags,
		Positional: []string{"color"},
		Rest:       shell.Choices("wall", "-floor"),
		Values:     map[string]shell.ValueFunc{"color": shell.Choices("green", "blue")},
	}

	for _, test := range []struct {
		args []string
		word string
		want string
	}{
		{nil, "-v", " "},
		{nil, "--color=gr", "een "},
		{nil, "--missing=a", ""},
		{[]string{"--color"}, "b", "lue "},
		{[]string{"--color"}, "-v", ""},
		{[]string{"--color", "blue"}, "gr", ""},
		{[]string{"--color=green"}, "--co", ""},
		{[]string{"-v"}, "b", "lue "},
		{[]string{"blue"}, "--co", ""},
		{[]string{"blue", "-v"}, "w", "all "},
		{[]string{"--", "green"}, "-f", "loor "},
		{[]string{"-"}, "w", "all "},
		{[]string{"--missing"}, "gr", ""},
	} {
		insert, names := spec.Complete(test.args, test.word, 0)
		assert.Equal(t, test.want, insert, test.args, test.word)
		assert.Nil(t, names)
	}

	insert, _ := (shell.Arguments{}).Complete(nil, "--h", 0)
	assert.Equal(t, "elp ", insert)
}

func TestCompletionSkipsUnsafeNames(t *testing.T) {
	for _, name := range []string{"--yes", "bad\x1b", "bad\n", "bad\xff", "one\u2028two"} {
		assert.Empty(t, shell.AppendPath(nil, name, false, true))
	}
	assert.Len(t, shell.AppendPath(nil, "--yes", false, false), 1)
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

func TestFilesWithExtensions(t *testing.T) {
	t.Chdir(t.TempDir())
	assert.NoError(t, os.Mkdir("games", 0o700))
	for _, name := range []string{"game.nes", "GAME2.NES", "disk.fds", "game.txt", ".hidden.nes"} {
		assert.NoError(t, os.WriteFile(name, nil, 0o600))
	}
	complete := shell.FilesWithExtensions(".nes", ".fds")
	_, names := complete("", 0)
	assert.Equal(t, []string{"GAME2.NES", "disk.fds", "game.nes", "games/"}, names)
	insert, _ := complete("game.", 0)
	assert.Equal(t, "nes ", insert)
	insert, _ = complete(".h", 0)
	assert.Equal(t, "idden.nes ", insert)
	insert, names = complete("missing/g", 0)
	assert.Empty(t, insert)
	assert.Nil(t, names)
}
