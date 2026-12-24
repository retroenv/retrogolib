package shell

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/retroenv/retrogolib/cli"
	"github.com/retroenv/retrogolib/set"
)

const (
	clearCommand   = "clear"
	exitCommand    = "exit"
	helpCommand    = "help"
	historyCommand = "history"

	helpAlias = "?"
)

var helpWords = []string{helpAlias, "-?", "/?"}

var builtinDescriptions = map[string]string{
	exitCommand:    "Close the session.",
	helpCommand:    "List commands or show command help. ? does the same.",
	clearCommand:   "Clear the terminal screen.",
	historyCommand: "List commands from this terminal session.",
}

// Command registers a space-separated path. Run receives the remaining
// arguments, including flags. The handler owns flag parsing.
type Command struct {
	Name string

	Aliases     []string
	Arguments   Arguments
	Description string
	Run         func(context.Context, []string, func() (string, error)) (bool, error)
}

// Registry routes commands by the longest matching path.
// Register commands before you start the session.
type Registry struct {
	commands map[string]Command
	config   Config
	depth    int
}

// New sets the prompt and optional fallback handlers for unregistered commands.
func New(config Config) *Registry {
	return &Registry{
		commands: make(map[string]Command),
		config:   config,
	}
}

// Register adds a command and its aliases. It rejects duplicate paths.
func (r *Registry) Register(cmd Command) error {
	if cmd.Run == nil {
		return errors.New("missing command handler")
	}

	depth := r.depth
	names := slices.Concat([]string{cmd.Name}, cmd.Aliases)
	slices.Sort(names)

	for i, name := range names {
		parts := strings.Fields(name)
		if name == "" || strings.Join(parts, " ") != name {
			return fmt.Errorf("invalid command path %q", name)
		}
		if _, ok := r.commands[name]; ok || i > 0 && names[i-1] == name {
			return fmt.Errorf("duplicate command %q", name)
		}

		depth = max(depth, len(parts))
	}

	for _, name := range names {
		r.commands[name] = cmd
	}

	r.depth = depth

	return nil
}

// RegisterCLI imports local command handlers, aliases and option definitions.
// Set global options before the session starts.
func (r *Registry) RegisterCLI(root *cli.Command) error {
	next := *r
	next.commands = maps.Clone(r.commands)
	var err error
	root.VisitSubcommands(func(name, description string, aliases []string, handler cli.SubcommandHandler,
		flags func() (*flag.FlagSet, error)) {

		if err != nil {
			return
		}
		cmd := Command{
			Name:        name,
			Aliases:     aliases,
			Description: description,
			Run: func(_ context.Context, args []string, _ func() (string, error)) (bool, error) {
				if code := handler(args); code != 0 {
					return false, fmt.Errorf("%s exited with status %d", name, code)
				}
				return false, nil
			},
		}
		if flags != nil {
			cmd.Arguments.Flags, err = flags()
			if err != nil {
				return
			}
		}

		err = next.Register(cmd)
	})
	if err != nil {
		return err
	}

	*r = next

	return nil
}

// Run starts a session. Register help, exit, clear or history to override a default.
func (r *Registry) Run(ctx context.Context, input io.Reader, output, diagnostics io.Writer) error {
	editor := newShellEditor(input, diagnostics)
	config := r.config
	config.Complete = r.Complete
	config.Execute = func(ctx context.Context, args []string, answer func() (string, error)) (bool, error) {
		done, err := r.execute(ctx, output, editor, r.helpRequest(args), answer)
		if err == nil {
			return done, nil
		}
		if hint := r.suggest(args); hint != "" {
			err = fmt.Errorf("%w\nDid you mean %s?", err, hint)
		}

		return done, err
	}

	return run(ctx, input, diagnostics, config, editor)
}

// Complete returns the next command word or argument at the cursor.
func (r *Registry) Complete(line string) (string, []string) {
	words, quote, ok := Words(line)
	if !ok {
		return "", nil
	}
	last := len(words) - 1
	before := words[:last]
	word := words[last]
	help := len(before) > 0 && (before[0] == helpCommand || before[0] == helpAlias)
	if help {
		before = before[1:]
	}

	insert, list := Choices(r.commandWords(before)...)(word, quote)
	if insert != "" || len(list) > 0 {
		return insert, list
	}
	if cmd, n := r.lookup(before); !help && n > 0 {
		return cmd.Arguments.Complete(before[n:], word, quote)
	}
	if r.config.Complete != nil {
		return r.config.Complete(line)
	}
	return "", nil
}

// commandWords includes each group on the path to a command.
func (r *Registry) commandWords(before []string) []string {
	names := set.New[string]()
	n := len(before)

	for path := range r.commands {
		parts := strings.Fields(path)
		if len(parts) <= n {
			continue
		}
		if slices.Equal(parts[:n], before) {
			names.Add(parts[n])
		}
	}

	if n == 0 {
		for name := range builtinDescriptions {
			names.Add(name)
		}
	}

	return set.Sorted(names)
}

func (r *Registry) execute(ctx context.Context, output io.Writer, editor *shellTerminal, args []string,
	answer func() (string, error)) (bool, error) {

	cmd, n := r.lookup(args)
	if n > 0 {
		if _, custom := r.commands[helpCommand]; !custom && len(args) == n+1 && isHelpFlag(args[n]) {
			return false, r.help(output, args[:n])
		}
		return cmd.Run(ctx, args[n:], answer)
	}
	if r.isBuiltin(args[0]) {
		return r.builtin(output, editor, args)
	}
	if r.config.Execute != nil {
		return r.config.Execute(ctx, args, answer)
	}
	return false, fmt.Errorf("unknown command %q", args[0])
}

// helpRequest converts question mark shortcuts and the help flag of a built-in command to a help command.
// A final "help" is an operand unless it follows a command with subcommands.
func (r *Registry) helpRequest(args []string) []string {
	last := len(args) - 1

	attached, hasAlias := strings.CutPrefix(args[0], helpAlias)
	switch {
	case last > 0 && slices.Contains(helpWords, args[last]):
		path := args[:last]
		if path[0] == helpCommand || path[0] == helpAlias {
			path = path[1:]
		}

		// Exclude flags and operands from the command path.
		if _, n := r.lookup(path); n > 0 {
			path = path[:n]
		}

		return slices.Concat([]string{helpCommand}, path)

	case slices.Contains(helpWords, args[0]):
		return slices.Concat([]string{helpCommand}, args[1:])

	case hasAlias:
		return slices.Concat([]string{helpCommand, attached}, args[1:])

	case last == 1 && r.isBuiltin(args[0]) && isHelpFlag(args[1]):
		return []string{helpCommand, args[0]}

	case last > 0 && args[last] == helpCommand:
		// An explicit "help" subcommand takes precedence.
		if _, n := r.lookup(args); n == last && r.hasSubcommands(args[:n]) {
			return slices.Concat([]string{helpCommand}, args[:n])
		}
	}

	return args
}

// isBuiltin reports whether the registry runs its own version of the command.
func (r *Registry) isBuiltin(name string) bool {
	_, builtin := builtinDescriptions[name]
	_, custom := r.commands[name]

	return builtin && !custom
}

func (r *Registry) hasSubcommands(path []string) bool {
	prefix := strings.Join(path, " ") + " "
	for name := range r.commands {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	return false
}

func (r *Registry) builtin(out io.Writer, editor *shellTerminal, args []string) (bool, error) {
	if args[0] == helpCommand {
		return false, r.help(out, args[1:])
	}
	if len(args) > 1 {
		return false, fmt.Errorf("%s takes no arguments", args[0])
	}
	switch args[0] {
	case historyCommand:
		if editor == nil {
			return false, nil
		}
		for i := editor.history.Len() - 1; i >= 0; i-- {
			if _, err := fmt.Fprintln(out, editor.history.At(i)); err != nil {
				return false, fmt.Errorf("writing history: %w", err)
			}
		}

	case clearCommand:
		if terminalFile(out) != nil {
			if _, err := io.WriteString(out, "\x1b[2J\x1b[H"); err != nil {
				return false, fmt.Errorf("clearing screen: %w", err)
			}
		}
	}

	return args[0] == exitCommand, nil
}

func (r *Registry) lookup(args []string) (Command, int) {
	for n := min(len(args), r.depth); n > 0; n-- {
		path := strings.Join(args[:n], " ")
		if cmd, ok := r.commands[path]; ok && slices.Equal(args[:n], strings.Fields(path)) {
			return cmd, n
		}
	}

	return Command{}, 0
}

func (r *Registry) help(out io.Writer, args []string) error {
	prefix := strings.Join(args, " ")
	if cmd, ok := r.commands[prefix]; ok {
		prefix = cmd.Name
	}

	all := maps.Clone(r.commands)
	for name, desc := range builtinDescriptions {
		if _, ok := all[name]; !ok {
			all[name] = Command{
				Name:        name,
				Description: desc,
			}
		}
	}

	found := false
	for _, name := range slices.Sorted(maps.Keys(all)) {
		cmd := all[name]
		if name != cmd.Name || prefix != "" && name != prefix && !strings.HasPrefix(name, prefix+" ") {
			continue
		}
		found = true
		if _, err := fmt.Fprintf(out, "%-16s %s\n", name, cmd.Description); err != nil {
			return fmt.Errorf("writing help: %w", err)
		}
		if name == prefix && cmd.Arguments.Flags != nil {
			var defaults strings.Builder
			flags := *cmd.Arguments.Flags
			flags.SetOutput(&defaults)
			flags.PrintDefaults()
			if _, err := io.WriteString(out, defaults.String()); err != nil {
				return fmt.Errorf("writing flag help: %w", err)
			}
		}
	}

	if !found && prefix != "" {
		return fmt.Errorf("unknown command %q", prefix)
	}
	return nil
}

func isHelpFlag(arg string) bool {
	return arg == "--help" || arg == "-h"
}
