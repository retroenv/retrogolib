// Package shell reads and edits interactive command lines.
package shell

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"golang.org/x/term"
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
}

func (config Config) prompt() string {
	if config.Prompt == nil {
		return "> "
	}
	return config.Prompt()
}

// Run writes prompts and errors to diagnostics. It continues after command errors
// and reports a failure count for scripts. Cancellation closes input if possible.
func Run(ctx context.Context, input io.Reader, diagnostics io.Writer, config Config) error {
	return run(ctx, input, diagnostics, config, newShellEditor(input, diagnostics))
}

// Split parses a command line into arguments.
func Split(line string) ([]string, error) {
	var args []string
	var word strings.Builder
	var quote rune
	var started, escaped bool
	for _, char := range line {
		switch {
		case escaped:
			if !escapable(char) {
				word.WriteRune('\\')
			}

			word.WriteRune(char)
			escaped = false

		case char == '\\' && quote != '\'':
			escaped = true
			started = true

		case quote != 0:
			if char == quote {
				quote = 0
			} else {
				word.WriteRune(char)
			}

		case strings.ContainsRune(`"'`, char):
			quote = char
			started = true

		case unicode.IsSpace(char):
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}

		default:
			word.WriteRune(char)
			started = true
		}
	}

	if quote != 0 {
		return nil, errors.New("unfinished quote")
	}
	if escaped {
		word.WriteRune('\\')
	}

	if started {
		args = append(args, word.String())
	}

	return args, nil
}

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
	lines, readNext := scanShellInput(ctx, input, diagnostics, editor)
	confirm := shellConfirmation(ctx, input, lines, readNext)
	defer stopShellInput(ctx, input, editor)()
	failures := shellFailures{interactive: editor != nil}

	for {
		select {
		case readNext <- shellReadRequest{
			prompt:   config.prompt(),
			history:  true,
			complete: config.Complete,
		}:
		case <-ctx.Done():
			return failures.cancelled(ctx)
		}

		var result scanResult
		select {
		case <-ctx.Done():
			return failures.cancelled(ctx)
		case result = <-lines:
		}

		if ctx.Err() != nil {
			return failures.cancelled(ctx)
		}
		if errors.Is(result.err, errTerminalOverflow) {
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

		if done {
			return failures.err()
		}
	}
}

func stopShellInput(ctx context.Context, input io.Reader, editor *shellTerminal) func() {
	closer, ok := input.(io.ReadCloser)
	if !ok {
		return func() {}
	}
	restored := make(chan struct{})
	cleanup := func() {
		if editor != nil {
			editor.cancel(closer, restored)
		} else {
			close(restored)
			_ = closer.Close()
		}
	}
	stop := context.AfterFunc(ctx, cleanup)

	// The context closes Done before it starts the AfterFunc function. A shell that sees Done
	// can thus call stop before cleanup starts. Then stop prevents cleanup, and this function
	// must restore the terminal and close the input.
	return func() {
		if !stop() {
			<-restored
			return
		}
		if ctx.Err() != nil {
			cleanup()
		}
	}
}

func shellConfirmation(ctx context.Context, input io.Reader, lines <-chan scanResult,
	readNext chan<- shellReadRequest) func() (string, error) {

	file, ok := input.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return nil
	}

	return func() (string, error) {
		select {
		case readNext <- shellReadRequest{}:
		case <-ctx.Done():
			return "", ctx.Err()
		}

		select {
		case result := <-lines:
			if result.eof && result.err == nil {
				return "", io.EOF
			}
			return result.line, result.err

		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

func scanShellInput(ctx context.Context, input io.Reader, diagnostics io.Writer,
	editor *shellTerminal) (<-chan scanResult, chan<- shellReadRequest) {

	lines := make(chan scanResult)
	readNext := make(chan shellReadRequest)
	go func() {
		scanner := bufio.NewScanner(input)
		scanner.Buffer(make([]byte, 4096), 256<<10)
		for {
			var request shellReadRequest
			select {
			case request = <-readNext:
			case <-ctx.Done():
				return
			}

			result := scanResult{}
			if editor != nil {
				result.line, result.err = editor.read(request)
				if errors.Is(result.err, io.EOF) {
					result.err = nil
					result.eof = true
				}
			} else if _, err := fmt.Fprint(diagnostics, request.prompt); err != nil {
				result.err = fmt.Errorf("writing shell prompt: %w", err)
			} else if scanner.Scan() {
				result.line = scanner.Text()
			} else {
				result.err = scanner.Err()
				result.eof = true
			}

			select {
			case lines <- result:
			case <-ctx.Done():
				return
			}
		}
	}()

	return lines, readNext
}

func escapable(char rune) bool {
	return unicode.IsSpace(char) || strings.ContainsRune(`"'`, char)
}
