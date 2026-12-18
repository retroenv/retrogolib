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
		done, err := r.execute(ctx, output, editor, r.helpRequest(args), answer)
		if err != nil {
			if hint := r.suggest(args); hint != "" {
				err = fmt.Errorf("%w\nDid you mean %s?", err, hint)
			}
		}
		return done, err
	}

	return run(ctx, input, diagnostics, config, editor)
}

func (r *Registry) execute(ctx context.Context, output io.Writer, editor *shellTerminal, args []string,
	answer func() (string, error)) (bool, error) {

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

// helpWords ask for help when they end a command. A FAT or POSIX path cannot be only a question
// mark, so these words never hide an operand.
var helpWords = []string{helpAlias, "-?", "/?"}

// helpRequest rewrites the forms of a help request that users try into help and a command path:
// "rom ?", "rom run --json ?", "?rom", "help ?" and "rom help" for a command with subcommands.
func (r *Registry) helpRequest(args []string) []string {
	last := len(args) - 1
	switch {
	case args[0] == "help" && len(args) == 2 && slices.Contains(helpWords, args[1]):
		return []string{"help"}

	case last > 0 && slices.Contains(helpWords, args[last]):
		path := args[:last]
		if path[0] == "help" || path[0] == helpAlias {
			path = path[1:]
		}
		// Flags and operands before the question mark do not belong to the path.
		if _, n := r.lookup(path); n > 0 {
			path = path[:n]
		}
		return slices.Concat([]string{"help"}, path)

	case args[0] == helpAlias || slices.Contains(helpWords, args[0]):
		return slices.Concat([]string{"help"}, args[1:])

	case strings.HasPrefix(args[0], helpAlias) && len(args[0]) > 1:
		return slices.Concat([]string{"help", args[0][1:]}, args[1:])
	}

	// help in place of a subcommand. A command without subcommands gets the word as an operand,
	// because it can be a file name.
	if _, n := r.lookup(args); n > 0 && n == last && args[last] == "help" && r.hasSubcommands(args[:n]) {
		if _, ok := r.commands[strings.Join(args, " ")]; !ok {
			return slices.Concat([]string{"help"}, args[:n])
		}
	}
	return args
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

// commandHabits maps names from other shells to the command that does the same. They only
// produce suggestions, so a command named like a habit is not hidden.
var commandHabits = map[string]string{
	"bye": "exit", "q": "exit", "logout": "exit",
	"cls":  "clear",
	"copy": "cp", "del": "rm", "delete": "rm", "remove": "rm", "rd": "rm", "rmdir": "rm",
	"dir": "ls", "ll": "ls", "list": "ls",
	"man": "help", "h": "help",
	"md":   "mkdir",
	"move": "mv", "ren": "mv", "rename": "mv",
	"type": "cat",
}

// suggest corrects the words of the command path that no command has, and returns the line that
// the user probably meant, or an empty string. Flags and operands stay as typed.
func (r *Registry) suggest(args []string) string {
	known := make(map[string]bool, len(r.commands)+len(builtinDescriptions))
	for name := range r.commands {
		known[name] = true
	}
	for name := range builtinDescriptions {
		known[name] = true
	}

	var path []string
	changed := false
	for i, word := range args {
		if known[strings.Join(append(slices.Clone(path), word), " ")] {
			path = append(path, word)
			continue
		}

		// Collect the words that can follow the path.
		prefix := strings.Join(path, " ")
		var choices []string
		for name := range known {
			parts := strings.Fields(name)
			if len(parts) == len(path)+1 && strings.Join(parts[:len(path)], " ") == prefix {
				choices = append(choices, parts[len(path)])
			}
		}
		best := ""
		if !strings.HasPrefix(word, "-") && len(choices) > 0 {
			best = closestWord(word, choices)
		}
		if best == "" {
			if !changed {
				// Nothing to correct, or a flag or operand follows a correct command.
				return ""
			}
			// Keep the flags and operands after a corrected command.
			path = append(path, args[i:]...)
			break
		}
		path = append(path, best)
		changed = true
	}
	if !changed {
		return ""
	}
	return strings.Join(path, " ")
}

// closestWord returns the choice that the word probably means: the same word in another case,
// a known habit, a unique prefix, or the only choice within two edits.
func closestWord(word string, choices []string) string {
	slices.Sort(choices)
	lower := strings.ToLower(word)
	if slices.Contains(choices, lower) {
		return lower
	}
	if habit, ok := commandHabits[lower]; ok && slices.Contains(choices, habit) {
		return habit
	}

	var prefixed, near []string
	closest := 3
	for _, choice := range choices {
		if strings.HasPrefix(choice, lower) {
			prefixed = append(prefixed, choice)
		}
		switch distance := editDistance(lower, choice); {
		case distance < closest:
			closest, near = distance, []string{choice}
		case distance == closest:
			near = append(near, choice)
		}
	}
	switch {
	case len(prefixed) == 1:
		return prefixed[0]
	case len(near) == 1 && len(lower) > 2:
		return near[0]
	}
	return ""
}

// editDistance counts the insertions, deletions, substitutions and swaps of neighbors that
// change a into b.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	rows := make([][]int, len(x)+1)
	for i := range rows {
		rows[i] = make([]int, len(y)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(x); i++ {
		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}
			rows[i][j] = min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+cost)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(x)][len(y)]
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
