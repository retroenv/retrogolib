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

	_, err = readTerminal(t, master, editor, "ls\x03", shellReadRequest{
		history: true,
	})
	assert.ErrorIs(t, err, io.EOF)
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

	line, err := readTerminal(t, master, editor, "cd g\t\tm\t\r", shellReadRequest{
		history:  true,
		complete: complete,
	})
	assert.NoError(t, err)
	assert.Equal(t, "cd games/", line)
	waitTerminalPrompt(t, master, "gallery/  games/")

	// A completion that exceeds the limit must leave the typed line intact.
	line, err = readTerminal(t, master, editor, "x\t\r", shellReadRequest{
		history: true,
		complete: func(string) (string, []string) {
			return strings.Repeat("é", 4096), nil
		},
	})
	assert.NoError(t, err)
	assert.Equal(t, "x", line)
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
	for _, test := range []struct {
		input    string
		want     string
		eof      bool
		redirect bool
	}{
		{input: "ask\ryes\r", want: "yes"},
		// The LF of a CRLF pair supplied an empty answer. Read the next line instead.
		{input: "ask\r\nyes\r\n", want: "yes"},
		{input: "ask\r\x1b[A\r"},
		{input: "ask\r\x04", eof: true},
		{input: "ask\nyes\n", want: "yes", redirect: true},
	} {
		master, slave := openTestTerminal(t)
		var answer string
		var answerErr error
		config := Config{
			Execute: func(_ context.Context, _ []string, readAnswer func() (string, error)) (bool, error) {
				if readAnswer == nil {
					answerErr = errors.New("missing confirmation callback")
					return true, answerErr
				}
				answer, answerErr = readAnswer()
				return true, nil
			},
		}
		var diagnostics io.Writer = slave
		if test.redirect {
			diagnostics = io.Discard
		}

		done := make(chan error, 1)
		go func() { done <- Run(t.Context(), slave, diagnostics, config) }()

		if !test.redirect {
			waitTerminalPrompt(t, master, "> ")
		}

		_, err := io.WriteString(master, test.input)
		assert.NoError(t, err)
		waitSession(t, done)
		assert.Equal(t, test.want, answer)
		if test.eof {
			assert.ErrorIs(t, answerErr, io.EOF)
		} else {
			assert.NoError(t, answerErr)
		}
	}
}

func TestRegistryHistory(t *testing.T) {
	master, slave := openTestTerminal(t)
	sh := New(Config{})
	assert.NoError(t, sh.Register(Command{
		Name: "ask",
		Run: func(_ context.Context, _ []string, answer func() (string, error)) (bool, error) {
			_, err := answer()
			return false, err
		},
	}))

	var output strings.Builder
	done := make(chan error, 1)
	go func() { done <- sh.Run(t.Context(), slave, &output, slave) }()
	waitTerminalPrompt(t, master, "> ")
	_, err := io.WriteString(master, "ask\ryes\rclear\rclear\rhistory\rexit\r")
	assert.NoError(t, err)
	waitSession(t, done)
	assert.Equal(t, "ask\nclear\nhistory\n", output.String())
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
	waitSession(t, done)
	after, err := term.GetState(int(control.Fd()))
	assert.NoError(t, err)
	assert.Equal(t, before, after)
}

// A cancelled reader could take the next key from the terminal after Run returned.
func TestShellTerminalCancellationReleasesInput(t *testing.T) {
	master, slave := openTestTerminal(t)
	control, err := os.OpenFile(slave.Name(), os.O_RDWR|unix.O_NONBLOCK, 0)
	assert.NoError(t, err)
	t.Cleanup(func() {
		_ = control.Close()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	config := Config{
		Execute: func(context.Context, []string, func() (string, error)) (bool, error) {
			return false, errors.New("unexpected input")
		},
	}
	go func() { done <- Run(ctx, slave, slave, config) }()
	waitTerminalPrompt(t, master, "> ")
	cancel()
	waitSession(t, done)

	_, err = io.WriteString(master, "next\n")
	assert.NoError(t, err)
	assert.NoError(t, control.SetReadDeadline(time.Now().Add(2*time.Second)))
	var buf [16]byte
	n, err := control.Read(buf[:])
	assert.NoError(t, err)
	assert.Equal(t, "next\n", string(buf[:n]))
}

// The editor did not check the length of a bracketed paste. Reject it before the history changes.
func TestShellTerminalPasteOverflow(t *testing.T) {
	_, slave := openTestTerminal(t)
	editor := newShellEditor(slave, slave)
	editor.stream.Reader = strings.NewReader("\x1b[200~" + strings.Repeat("a", 4097) + "\x1b[201~\rpwd\r")
	editor.stream.Writer = io.Discard
	request := shellReadRequest{
		history: true,
	}
	line, err := editor.read(request)
	assert.ErrorIs(t, err, errTerminalOverflow)
	assert.Empty(t, line)
	assert.Equal(t, 0, editor.history.Len())
	line, err = editor.read(request)
	assert.NoError(t, err)
	assert.Equal(t, "pwd", line)
}

func waitSession(t *testing.T, done <-chan error) {
	t.Helper()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("shell did not stop")
	}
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
	line, err := readTerminal(t, master, editor, input, shellReadRequest{
		history: history,
	})
	assert.NoError(t, err)
	return line
}

func readTerminal(t *testing.T, master *os.File, editor *shellTerminal, input string,
	request shellReadRequest) (string, error) {

	t.Helper()
	request.prompt = "test> "
	var line string
	done := make(chan error, 1)
	go func() {
		var err error
		line, err = editor.read(request)
		done <- err
	}()

	waitTerminalPrompt(t, master, request.prompt)
	_, err := io.WriteString(master, input)
	assert.NoError(t, err)

	select {
	case err := <-done:
		return line, err

	case <-time.After(2 * time.Second):
		t.Fatal("terminal read timed out")
		return "", nil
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
