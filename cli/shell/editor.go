package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

// x/term v0.49.0 drops printable keys at maxLineLength in Terminal.handleKey.
const terminalLineLimit = 4096

var errTerminalOverflow = errors.New("terminal line too long")

// errInterrupt reports Ctrl-C at the command prompt, which ends the shell like Ctrl-D.
var errInterrupt = errors.New("interrupted")

// Translate terminal key sequences to keys that x/term accepts.
var terminalKeys = map[string]string{
	"\x1b\x7f":  "\x17", // Alt-Backspace sends DEL or BS.
	"\x1b\x08":  "\x17",
	"\x1bb":     "\x1b[1;3D",
	"\x1bf":     "\x1b[1;3C",
	"\x1b[1;5D": "\x1b[1;3D",
	"\x1b[1;5C": "\x1b[1;3C",
	"\x1bOA":    "\x1b[A",
	"\x1bOB":    "\x1b[B",
	"\x1bOC":    "\x1b[C",
	"\x1bOD":    "\x1b[D",
	"\x1bOH":    "\x01",
	"\x1bOF":    "\x05",
	"\x1b[1~":   "\x01",
	"\x1b[4~":   "\x05",
}

type shellTerminal struct {
	file     *os.File
	terminal *term.Terminal
	history  *shellHistory
	cycle    completionCycle
	stream   *shellTerminalIO
}

type terminalReader func([]byte) (int, error)

type shellTerminalIO struct {
	io.Reader
	io.Writer
	pending []byte
	skipLF  bool
	// interruptQuits makes Ctrl-C end the read with errInterrupt.
	interruptQuits bool
}

type shellHistory struct {
	term.History
	enabled bool
}

type historySearch struct {
	draft    string
	match    string
	next     int
	position int
}

func newShellEditor(input io.Reader, diagnostics io.Writer) *shellTerminal {
	file := terminalFile(input)
	if file == nil {
		return nil
	}
	output := terminalFile(diagnostics)
	if output == nil {
		return nil
	}

	stream := &shellTerminalIO{
		Reader: file,
		Writer: output,
	}
	editor := term.NewTerminal(stream, "")
	if width, height, err := term.GetSize(int(output.Fd())); err == nil {
		_ = editor.SetSize(width, height)
	}

	history := &shellHistory{
		History: editor.History,
	}
	editor.History = history

	return &shellTerminal{
		file:     file,
		terminal: editor,
		history:  history,
		stream:   stream,
	}
}

func (read terminalReader) Read(data []byte) (int, error) {
	return read(data)
}

func (stream *shellTerminalIO) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if len(stream.pending) > 0 {
		data[0] = stream.pending[0]
		stream.pending = stream.pending[1:]
		return 1, nil
	}

	for {
		key, err := stream.readKey()
		if err != nil {
			return 0, fmt.Errorf("reading terminal: %w", err)
		}
		// A CR can end a command before the LF of the same pair arrives.
		if stream.skipLF && key == "\n" {
			stream.skipLF = false
			continue
		}

		stream.skipLF = key == "\r"
		count := copy(data, key)
		stream.pending = []byte(key[count:])

		return count, nil
	}
}

// Read only one key. The next line can be a confirmation.
func (stream *shellTerminalIO) readKey() (string, error) {
	var buf [6]byte
	for i := range buf {
		if _, err := io.ReadFull(stream.Reader, buf[i:i+1]); err != nil {
			return "", fmt.Errorf("reading key: %w", err)
		}
		if buf[i] == '\x03' {
			if stream.interruptQuits {
				return "", errInterrupt
			}
			// At a confirmation, Ctrl-C moves to the end, clears the line and submits the
			// empty line, which declines.
			return "\x05\x15\r", nil
		}

		key := string(buf[:i+1])
		if buf[0] != '\x1b' {
			return key, nil
		}
		if replacement, ok := terminalKeys[key]; ok {
			return replacement, nil
		}

		if !partialKey(key) {
			return key, nil
		}
	}

	return string(buf[:]), nil
}

func (history *shellHistory) Len() int {
	if !history.enabled {
		return 0
	}
	return history.History.Len()
}

func (history *shellHistory) Add(line string) {
	if !history.enabled || utf8.RuneCountInString(line) > terminalLineLimit || strings.TrimSpace(line) == "" {
		return
	}
	if history.Len() == 0 || history.At(0) != line {
		history.History.Add(line)
	}
}

func (editor *shellTerminal) scan(request shellReadRequest) scanResult {
	line, err := editor.read(request)
	if errors.Is(err, io.EOF) {
		return scanResult{
			eof: true,
		}
	}
	return scanResult{
		line: line,
		err:  err,
	}
}

func (editor *shellTerminal) read(request shellReadRequest) (line string, err error) {
	fd := int(editor.file.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return "", fmt.Errorf("setting terminal mode: %w", err)
	}

	defer func() {
		if restoreErr := term.Restore(fd, state); restoreErr != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}

			err = errors.Join(err, fmt.Errorf("restoring terminal mode: %w", restoreErr))
		}
	}()

	editor.history.enabled = request.history
	// Only the command prompt keeps history. Ctrl-C there ends the shell.
	editor.stream.interruptQuits = request.history
	overflow := false
	editor.cycle = completionCycle{}
	var search historySearch
	// Check before the editor discards a key. The returned line alone can look complete.
	editor.terminal.AutoCompleteCallback = func(line string, position int, key rune) (string, int, bool) {
		if request.history {
			if result, cursor, ok := search.edit(editor.history, line, position, key); ok {
				return result, cursor, true
			}
		}

		if key == '\t' && request.complete != nil {
			completed, cursor := editor.complete(line, position, request.complete)
			return completed, cursor, true
		}
		if key >= ' ' && len(line) >= terminalLineLimit && utf8.RuneCountInString(line) == terminalLineLimit {
			overflow = true
			editor.history.enabled = false
		}

		return "", 0, false
	}
	editor.terminal.SetPrompt(request.prompt)
	line, err = editor.terminal.ReadLine()
	if errors.Is(err, errInterrupt) {
		_, _ = io.WriteString(editor.terminal, "\n")
		return "", fmt.Errorf("reading terminal line: %w", io.EOF)
	}
	if err != nil {
		return line, fmt.Errorf("reading terminal line: %w", err)
	}
	// A bracketed paste can add text without a call to AutoCompleteCallback.
	if overflow || utf8.RuneCountInString(line) > terminalLineLimit {
		return "", errTerminalOverflow
	}
	return line, nil
}

// complete inserts the text for the word before the cursor, or prints the names that fit. Further
// Tabs cycle through those names.
func (editor *shellTerminal) complete(line string, position int, find CompleteFunc) (string, int) {
	completed, cursor, names := editor.cycle.tab(line, position, find)
	if len(names) > 0 {
		_, _ = io.WriteString(editor.terminal, completionList(names))
	}

	if utf8.RuneCountInString(completed) > terminalLineLimit {
		editor.cycle = completionCycle{}
		return line, position
	}
	return completed, cursor
}

func (search *historySearch) edit(history *shellHistory, line string, position int, key rune) (string, int, bool) {
	if line != search.match || position != len(line) {
		*search = historySearch{}
	}

	if key == '\x07' && search.next > 0 {
		draft := search.draft
		cursor := search.position
		*search = historySearch{}

		return draft, cursor, true
	}
	if key != '\x12' {
		*search = historySearch{}
		return "", 0, false
	}

	if search.next == 0 {
		search.draft = line
		search.position = position
	}

	for search.next < history.Len() {
		entry := history.At(search.next)
		search.next++
		if strings.Contains(entry, search.draft) {
			search.match = entry
			return entry, len(entry), true
		}
	}

	return line, position, true
}

func terminalFile(stream any) *os.File {
	file, ok := stream.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return nil
	}
	return file
}

func partialKey(key string) bool {
	for sequence := range terminalKeys {
		if strings.HasPrefix(sequence, key) {
			return true
		}
	}

	return false
}
