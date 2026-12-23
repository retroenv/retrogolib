// Package shell reads and edits interactive command lines.
package shell

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// Config defines the behavior of one session. The caller owns the command state.
type Config struct {
	// Complete receives the line up to the cursor. Leave it nil to disable Tab.
	Complete CompleteFunc
	// Execute handles a nonempty argument list. Return true to end the session.
	// Read an answer only during this call. For nonterminal input, readAnswer is nil.
	Execute func(ctx context.Context, args []string, readAnswer func() (string, error)) (done bool, err error)
	// Prompt returns the prompt before each command. The default is "> ".
	Prompt func() string
	// Repeat permits an empty terminal line to repeat a successful command.
	Repeat func(args []string) bool
}

func (config Config) prompt() string {
	if config.Prompt == nil {
		return "> "
	}
	return config.Prompt()
}

func (config Config) repeatArgs(args []string, interactive bool, err error) []string {
	if interactive && err == nil && config.Repeat != nil && config.Repeat(args) {
		return args
	}
	return nil
}

// Run writes prompts and errors to diagnostics. It continues after command errors
// and reports a failure count for scripts. Cancellation closes input if possible.
func Run(ctx context.Context, input io.Reader, diagnostics io.Writer, config Config) error {
	return run(ctx, input, diagnostics, config, newShellEditor(input, diagnostics))
}

type lineReader func(shellReadRequest) scanResult

type scanResult struct {
	line string
	err  error
	eof  bool
}

type shellReadRequest struct {
	prompt  string
	history bool

	// complete finishes the word at the end of the line on Tab. It is nil for a confirmation.
	complete CompleteFunc
}

// shellFailures counts the failed lines of a shell session. Piped input gives an error at the
// end when a line failed, so that a script sees a nonzero status. At a terminal, the user sees
// each error and the session ends with status zero.
type shellFailures struct {
	interactive bool
	count       int
}

func (f *shellFailures) report(diagnostics io.Writer, err error) {
	f.count++
	_, _ = fmt.Fprintln(diagnostics, "ERROR:", err)
}

func (f *shellFailures) err() error {
	if f.interactive || f.count == 0 {
		return nil
	}
	return fmt.Errorf("%d shell command(s) failed", f.count)
}

func (f *shellFailures) cancelled(ctx context.Context) error {
	if f.interactive {
		return nil
	}
	return errors.Join(f.err(), ctx.Err())
}

func run(ctx context.Context, input io.Reader, diagnostics io.Writer, config Config, editor *shellTerminal) error {
	if config.Execute == nil {
		return errors.New("shell requires an execution callback")
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	file := terminalFile(input)
	read, stop, err := shellInput(ctx, input, file, diagnostics, editor)
	if err != nil {
		return err
	}
	defer stop()

	var confirm func() (string, error)
	if file != nil {
		confirm = shellConfirmation(read)
	}

	return runLines(ctx, diagnostics, config, read, confirm, editor != nil)
}

func runLines(ctx context.Context, diagnostics io.Writer, config Config, read lineReader,
	confirm func() (string, error), interactive bool) error {

	failures := shellFailures{
		interactive: interactive,
	}

	var previous []string
	for {
		result := read(shellReadRequest{
			prompt:   config.prompt(),
			history:  true,
			complete: config.Complete,
		})
		if ctx.Err() != nil {
			return failures.cancelled(ctx)
		}
		if errors.Is(result.err, errTerminalOverflow) {
			previous = nil
			failures.report(diagnostics, result.err)
			continue
		}
		if result.err != nil {
			return fmt.Errorf("reading shell input: %w", result.err)
		}
		if result.eof {
			return failures.err()
		}

		args, err := Split(result.line)
		if interactive && result.line == "" {
			args = previous
		}

		previous = nil
		if err != nil {
			failures.report(diagnostics, err)
			continue
		}
		if len(args) == 0 {
			continue
		}

		done, err := config.Execute(ctx, args, confirm)
		if err != nil {
			failures.report(diagnostics, err)
		}

		previous = config.repeatArgs(args, interactive, err)

		if done {
			return failures.err()
		}
	}
}

// Read terminal input in the session goroutine. Finish each callback and restore
// the terminal before the session closes the file.
func shellInput(ctx context.Context, input io.Reader, file *os.File, diagnostics io.Writer,
	editor *shellTerminal) (lineReader, func(), error) {

	if file == nil {
		return scanShellInput(ctx, input, diagnostics), stopScriptInput(ctx, input), nil
	}

	reader, stop, err := newTerminalInput(ctx, file)
	if err != nil {
		return nil, nil, err
	}
	closeInput := func() {
		stop()
		if ctx.Err() != nil {
			_ = file.Close()
		}
	}

	if editor != nil {
		editor.stream.Reader = reader
		return editor.scan, closeInput, nil
	}

	scanner := scriptScanner(reader)

	return func(request shellReadRequest) scanResult {
		return scanLine(request, scanner, diagnostics)
	}, closeInput, nil
}

func stopScriptInput(ctx context.Context, input io.Reader) func() {
	closer, ok := input.(io.Closer)
	if !ok {
		return func() {}
	}
	closeInput := func() {
		_ = closer.Close()
	}
	stop := context.AfterFunc(ctx, closeInput)

	// The session can see cancellation before the callback starts.
	return func() {
		if stop() && ctx.Err() != nil {
			closeInput()
		}
	}
}

// A terminal can supply answers even when diagnostics go to a file.
func shellConfirmation(read lineReader) func() (string, error) {
	return func() (string, error) {
		result := read(shellReadRequest{})
		if result.eof && result.err == nil {
			return "", io.EOF
		}
		return result.line, result.err
	}
}

func scriptScanner(input io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 256<<10)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		// ScanLines treats all read errors as EOF. Only clean EOF can end a line without LF.
		if atEOF && scanner.Err() != nil && !bytes.ContainsRune(data, '\n') {
			return 0, nil, nil
		}
		return bufio.ScanLines(data, atEOF)
	})

	return scanner
}

// A script reader can block even when it has no Close method.
func scanShellInput(ctx context.Context, input io.Reader, diagnostics io.Writer) lineReader {
	requests := make(chan shellReadRequest)
	lines := make(chan scanResult)

	go func() {
		scanner := scriptScanner(input)

		for {
			var request shellReadRequest
			select {
			case request = <-requests:
			case <-ctx.Done():
				return
			}

			result := scanLine(request, scanner, diagnostics)

			select {
			case lines <- result:
			case <-ctx.Done():
				return
			}
		}
	}()

	return func(request shellReadRequest) scanResult {
		select {
		case requests <- request:
		case <-ctx.Done():
			return scanResult{
				err: ctx.Err(),
			}
		}

		select {
		case result := <-lines:
			return result

		case <-ctx.Done():
			return scanResult{
				err: ctx.Err(),
			}
		}
	}
}

func scanLine(request shellReadRequest, scanner *bufio.Scanner, diagnostics io.Writer) scanResult {
	var result scanResult
	if _, err := fmt.Fprint(diagnostics, request.prompt); err != nil {
		result.err = fmt.Errorf("writing shell prompt: %w", err)
		return result
	}

	if scanner.Scan() {
		result.line = scanner.Text()
	} else {
		result.err = scanner.Err()
		result.eof = true
	}

	return result
}
