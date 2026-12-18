//go:build linux

package shell

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/retroenv/retrogolib/assert"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func TestShellTerminalHistoryAndEditing(t *testing.T) {
	master, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	assert.NotNil(t, editor)
	before, err := term.GetState(int(slave.Fd()))
	assert.NoError(t, err)

	assert.Equal(t, "ls sd:/games", terminalLine(t, master, editor, "ls sd:/games\r", true))
	assert.Equal(t, "yes", terminalLine(t, master, editor, "yes\r", false))
	assert.Equal(t, "ls sd:/games", terminalLine(t, master, editor, "\x1b[A\r", true))
	assert.Equal(t, "ls sd:/game", terminalLine(t, master, editor, "\x1b[A\x7f\r", true))
	assert.Equal(t, "draft", terminalLine(t, master, editor, "draft\x1b[A\x1b[B\r", true))
	// At a confirmation, Ctrl-C clears the answer.
	assert.Equal(t, "", terminalLine(t, master, editor, "delete\x1b[D\x03", false))
	after, err := term.GetState(int(slave.Fd()))
	assert.NoError(t, err)
	assert.Equal(t, before, after)
}

// Ctrl-C at the command prompt ends the shell like Ctrl-D, also with text on the line.
func TestShellTerminalInterruptEndsInput(t *testing.T) {
	master, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	assert.NotNil(t, editor)
	before, err := term.GetState(int(slave.Fd()))
	assert.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		_, err := editor.read(shellReadRequest{prompt: "test> ", history: true})
		done <- err
	}()
	waitTerminalPrompt(t, master, "test> ")
	_, err = io.WriteString(master, "ls\x03")
	assert.NoError(t, err)

	select {
	case err := <-done:
		assert.ErrorIs(t, err, io.EOF)
	case <-time.After(2 * time.Second):
		t.Fatal("terminal read timed out")
	}
	after, err := term.GetState(int(slave.Fd()))
	assert.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestShellTerminalTab(t *testing.T) {
	master, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	assert.NotNil(t, editor)
	complete := func(line string) (string, []string) {
		words, quote, _ := Words(line)
		return Match(words[len(words)-1], quote, []Candidate{
			{Name: "games/", Continues: true},
			{Name: "gallery/", Continues: true},
		})
	}

	done := make(chan string, 1)
	go func() {
		line, err := editor.read(shellReadRequest{
			prompt:   "test> ",
			history:  true,
			complete: complete,
		})
		assert.NoError(t, err)
		done <- line
	}()
	waitTerminalPrompt(t, master, "test> ")
	_, err := io.WriteString(master, "cd g\t\t")
	assert.NoError(t, err)
	waitTerminalPrompt(t, master, "gallery/  games/")
	_, err = io.WriteString(master, "m\t\r")
	assert.NoError(t, err)

	select {
	case line := <-done:
		assert.Equal(t, "cd games/", line)
	case <-time.After(2 * time.Second):
		t.Fatal("terminal read timed out")
	}
}

// The editor dropped characters after 4096 runes. The prefix could still be a valid write.
// Reject the line and keep it out of history. Accept the next complete command.
func TestShellTerminalOverflow(t *testing.T) {
	_, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	assert.NotNil(t, editor)
	command := "write-file sd:/xx --hex " + strings.Repeat("ab", 2048)
	limit := strings.Repeat("é", 4096)
	input := strings.NewReader(command + "\r" + limit + "\r" + "pwd\r")
	editor.terminal = term.NewTerminal(&shellTerminalIO{
		Reader: input,
		Writer: io.Discard,
	}, "")
	editor.terminal.History = editor.history
	request := shellReadRequest{
		history: true,
	}
	line, err := editor.read(request)
	assert.ErrorContains(t, err, "too long")
	assert.Empty(t, line)
	assert.Equal(t, 0, editor.history.Len())
	line, err = editor.read(request)
	assert.NoError(t, err)
	assert.Equal(t, limit, line)
	line, err = editor.read(request)
	assert.NoError(t, err)
	assert.Equal(t, "pwd", line)
}

func TestShellConfirmation(t *testing.T) {
	_, slave := openTestTerminal(t)
	lines := make(chan scanResult, 1)
	requests := make(chan shellReadRequest, 1)
	confirm := shellConfirmation(t.Context(), slave, lines, requests)
	assert.NotNil(t, confirm)
	lines <- scanResult{
		line: "yes",
	}
	answer, err := confirm()
	assert.NoError(t, err)
	assert.Equal(t, "yes", answer)
	assert.Len(t, requests, 1)
	assert.False(t, (<-requests).history)

	lines <- scanResult{
		eof: true,
	}
	_, err = confirm()
	assert.ErrorIs(t, err, io.EOF)
}

func TestShellTerminalCancellationRestoresMode(t *testing.T) {
	master, slave := openTestTerminal(t)
	control, err := os.OpenFile(slave.Name(), os.O_RDWR, 0)
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = control.Close()
	})
	before, err := term.GetState(int(control.Fd()))
	assert.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	config := Config{
		Execute: func(context.Context, []string, func() (string, error)) (bool, error) {
			return true, errors.New("unexpected input")
		},
	}
	go func() { done <- Run(ctx, slave, slave, config) }()
	waitTerminalPrompt(t, master, "> ")
	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("shell did not stop after cancellation")
	}
	after, err := term.GetState(int(control.Fd()))
	assert.NoError(t, err)
	assert.Equal(t, before, after)
}

func openTestTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	fd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	assert.NoError(t, err)
	master := os.NewFile(uintptr(fd), "/dev/ptmx")
	t.Cleanup(func() {
		_ = master.Close()
	})
	assert.NoError(t, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	assert.NoError(t, err)
	name := fmt.Sprintf("/dev/pts/%d", number)
	slave, err := os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = slave.Close()
	})
	assert.NoError(t, unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{
		Row: 24,
		Col: 80,
	}))
	return master, slave
}

func terminalLine(t *testing.T, master *os.File, editor *shellTerminal, input string, history bool) string {
	t.Helper()
	type result struct {
		line string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		line, err := editor.read(shellReadRequest{
			prompt:  "test> ",
			history: history,
		})
		done <- result{line, err}
	}()
	waitTerminalPrompt(t, master, "test> ")
	_, err := io.WriteString(master, input)
	assert.NoError(t, err)
	select {
	case result := <-done:
		assert.NoError(t, result.err)
		return result.line

	case <-time.After(2 * time.Second):
		t.Fatal("terminal read timed out")
		return ""
	}
}

func waitTerminalPrompt(t *testing.T, master *os.File, text string) {
	t.Helper()
	assert.NoError(t, master.SetReadDeadline(time.Now().Add(2*time.Second)))
	buffer := make([]byte, 1)
	var prompt string
	for !strings.Contains(prompt, text) {
		_, err := master.Read(buffer)
		assert.NoError(t, err)
		prompt += string(buffer)
	}
}

// Alt-Backspace could consume the next key. Delete only the word before the cursor.
func TestTerminalWordEditing(t *testing.T) {
	master, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	for _, test := range []struct{ input, want string }{
		{"ls café\x1b\x7fgames", "ls games"},
		{"ls café  \x1b\x08games", "ls games"},
		{"cp old dest\x1bb\x1b\x7fnew ", "cp new dest"},
		{"cp old dest\x1b[1;5D\x17new ", "cp new dest"},
		{"ls games\x01\x1bf./", "ls ./games"},
		{"ls games\x01\x1b[1;5C./", "ls ./games"},
		{"ls games\x1bOH#\x1bOF/", "#ls games/"},
		{"\x1b\x7fpwd", "pwd"},
	} {
		assert.Equal(t, test.want, terminalLine(t, master, editor, test.input+"\r", true))
	}
}

// Confirmation prompts could recall commands. Only the command prompt can read history.
func TestTerminalHistoryNavigation(t *testing.T) {
	master, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	for _, line := range []string{"ls old", "pwd", "ls new", "ls new"} {
		assert.Equal(t, line, terminalLine(t, master, editor, line+"\r", true))
	}
	assert.Equal(t, 3, editor.history.Len())
	assert.Equal(t, "", terminalLine(t, master, editor, "\x1b[A\x12\r", false))
	assert.Equal(t, "draft", terminalLine(t, master, editor, "draft\x1bOA\x1bOB\r", true))
	assert.Equal(t, "pwd", terminalLine(t, master, editor, "\x10\x10\x10\x0e\x10\r", true))
	assert.Equal(t, "ls old", terminalLine(t, master, editor, "ls\x12\x12\r", true))
	assert.Equal(t, "new", terminalLine(t, master, editor, "new\x12\x07\r", true))
	assert.Equal(t, "missing", terminalLine(t, master, editor, "missing\x12\r", true))
}
