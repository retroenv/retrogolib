package shell

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/retroenv/retrogolib/cli"
	"golang.org/x/term"
)

// helpAlias is a short name for help.
const helpAlias = "?"

var builtinDescriptions = map[string]string{
	"exit":    "Close the session.",
	"help":    "List commands or show command help. ? does the same.",
	"clear":   "Clear the terminal screen.",
	"history": "List commands from this terminal session.",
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
	names := slices.Concat([]string{cmd.Name}, cmd.Aliases)
	slices.Sort(names)
	for i, name := range names {
		if name == "" || strings.Join(strings.Fields(name), " ") != name {
			return fmt.Errorf("invalid command path %q", name)
		}
		if _, ok := r.commands[name]; ok || i > 0 && names[i-1] == name {
			return fmt.Errorf("duplicate command %q", name)
		}
	}

	for _, name := range names {
		r.commands[name] = cmd
		r.depth = max(r.depth, len(strings.Fields(name)))
	}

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
	if err == nil {
		*r = next
	}

	return err
}

// Run starts a session. Register help, exit, clear or history to override a default.
func (r *Registry) Run(ctx context.Context, input io.Reader, output, diagnostics io.Writer) error {
	editor := newShellEditor(input, diagnostics)
	config := r.config
	config.Complete = r.Complete
	config.Execute = func(ctx context.Context, args []string, answer func() (string, error)) (bool, error) {
		if args[0] == helpAlias {
			args = slices.Concat([]string{"help"}, args[1:])
		}
		cmd, n := r.lookup(args)
		if n > 0 {
			if _, custom := r.commands["help"]; !custom && len(args) == n+1 && (args[n] == "--help" || args[n] == "-h") {
				return false, r.help(output, args[:n])
			}
			return cmd.Run(ctx, args[n:], answer)
		}
		if _, ok := builtinDescriptions[args[0]]; ok {
			return r.builtin(output, editor, args)
		}
		if r.config.Execute != nil {
			return r.config.Execute(ctx, args, answer)
		}
		return false, fmt.Errorf("unknown command %q", args[0])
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
	help := len(before) > 0 && (before[0] == "help" || before[0] == helpAlias)
	if help {
		before = before[1:]
	}

	var names []string
	for path := range r.commands {
		parts := strings.Fields(path)
		if len(parts) > len(before) && slices.Equal(parts[:len(before)], before) {
			names = append(names, parts[len(before)])
		}
	}

	if len(before) == 0 {
		names = slices.AppendSeq(names, maps.Keys(builtinDescriptions))
	}

	slices.Sort(names)
	insert, list := Choices(slices.Compact(names)...)(word, quote)
	if insert != "" || len(list) > 0 {
		return insert, list
	}
	if cmd, n := r.lookup(before); n > 0 && !help {
		return cmd.Arguments.Complete(before[n:], word, quote)
	}
	if r.config.Complete != nil {
		return r.config.Complete(line)
	}
	return "", nil
}

func (r *Registry) builtin(out io.Writer, editor *shellTerminal, args []string) (bool, error) {
	if args[0] == "help" {
		return false, r.help(out, args[1:])
	}
	if len(args) > 1 {
		return false, fmt.Errorf("%s takes no arguments", args[0])
	}
	switch args[0] {
	case "history":
		if editor == nil {
			return false, nil
		}
		for i := editor.history.Len() - 1; i >= 0; i-- {
			if _, err := fmt.Fprintln(out, editor.history.At(i)); err != nil {
				return false, fmt.Errorf("writing history: %w", err)
			}
		}

	case "clear":
		if f, ok := out.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
			if _, err := io.WriteString(out, "\x1b[2J\x1b[H"); err != nil {
				return false, fmt.Errorf("clearing screen: %w", err)
			}
		}
	}

	return args[0] == "exit", nil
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
			flags := *cmd.Arguments.Flags
			flags.SetOutput(out)
			flags.PrintDefaults()
		}
	}

	if !found && prefix != "" {
		return fmt.Errorf("unknown command %q", prefix)
	}
	return nil
}
