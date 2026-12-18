// Package cli provides utilities for building command-line interface applications.
// It supports subcommand routing, flag parsing with struct tags, positional arguments,
// environment variable integration, and organized usage output.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Command represents a command with subcommands.
type Command struct {
	name        string
	description string
	version     string

	aliases     map[string]string
	subcommands map[string]*Subcommand
}

// Subcommand represents a registered subcommand.
type Subcommand struct {
	name        string
	description string

	handler    SubcommandHandler
	localFlags func() (*flag.FlagSet, error)
}

// SubcommandHandler is called when a subcommand is executed.
// It receives the remaining arguments after the subcommand name
// and returns an exit code.
type SubcommandHandler func(args []string) int

// ExecuteOptions specifies the global flags and streams for one execution.
type ExecuteOptions struct {
	// GlobalFlags must use flag.ContinueOnError.
	GlobalFlags *flag.FlagSet

	Diagnostics io.Writer
	Output      io.Writer
}

// NewCommand creates a new Command with subcommands.
func NewCommand(name, description string) *Command {
	return &Command{
		name:        name,
		description: description,

		aliases:     make(map[string]string),
		subcommands: make(map[string]*Subcommand),
	}
}

// AddSubcommand registers a subcommand with its handler.
func (cmd *Command) AddSubcommand(name, description string, handler SubcommandHandler) {
	cmd.subcommands[name] = &Subcommand{
		name:        name,
		description: description,

		handler: handler,
	}
}

// AddSubcommandWithFlags registers a handler that accepts global flags after its name.
// The localFlags function supplies the local flag definitions for each execution.
// Return a nil flag set when the subcommand has no local flags.
// Global flags take precedence over local flags with the same name.
func (cmd *Command) AddSubcommandWithFlags(name, description string, handler SubcommandHandler,
	localFlags func() (*flag.FlagSet, error)) {

	cmd.AddSubcommand(name, description, handler)
	cmd.subcommands[name].localFlags = localFlags
}

// AddAlias adds an alternate name for a subcommand. Help lists the primary name.
func (cmd *Command) AddAlias(alias, name string) {
	cmd.aliases[alias] = name
}

// SetVersion sets the version string for --version flag.
func (cmd *Command) SetVersion(version string) {
	cmd.version = version
}

// Execute routes to the appropriate subcommand and returns an exit code.
func (cmd *Command) Execute(args []string) int {
	return cmd.ExecuteWithOptions(args, ExecuteOptions{})
}

// ExecuteWithOptions parses global flags before the subcommand and returns its exit code.
// Nil streams use standard output and standard error.
func (cmd *Command) ExecuteWithOptions(args []string, opts ExecuteOptions) int {
	if opts.Output == nil {
		opts.Output = os.Stdout
	}

	if opts.Diagnostics == nil {
		opts.Diagnostics = os.Stderr
	}

	if len(args) > 0 && isVersionFlag(args[0]) {
		return cmd.writeVersion(opts)
	}

	if flags := opts.GlobalFlags; flags != nil {
		if flags.ErrorHandling() != flag.ContinueOnError {
			_, _ = fmt.Fprintln(opts.Diagnostics, "global flags must use flag.ContinueOnError")
			return 1
		}

		remaining, err := parseGlobalFlags(flags, args, opts.Diagnostics)
		switch {
		case errors.Is(err, flag.ErrHelp):
			return cmd.showExecutionUsage(opts)
		case err != nil:
			return 1
		}

		args = remaining
	}

	if len(args) == 0 {
		_ = cmd.showExecutionUsage(opts)
		return 1
	}

	switch args[0] {
	case "--help", "-help", "-h", "help":
		return cmd.showExecutionUsage(opts)
	}

	if isVersionFlag(args[0]) {
		return cmd.writeVersion(opts)
	}

	name := args[0]
	subcmd := cmd.subcommands[name]
	if subcmd == nil {
		subcmd = cmd.subcommands[cmd.aliases[name]]
	}

	if subcmd == nil {
		_, _ = fmt.Fprintf(opts.Diagnostics, "Unknown subcommand: %s\n\n", name)
		_ = cmd.showExecutionUsage(opts)
		return 1
	}

	return subcmd.execute(args[1:], opts)
}

// ShowUsage prints the main usage message with all subcommands.
func (cmd *Command) ShowUsage() {
	_ = cmd.WriteUsage(os.Stdout, nil)
}

// WriteUsage writes the command help to output. Pass nil if the command has no additional global flags.
func (cmd *Command) WriteUsage(output io.Writer, globalFlags *flag.FlagSet) error {
	var usage strings.Builder
	fmt.Fprintf(&usage, "%s - %s\n\nUsage:\n", cmd.name, cmd.description)
	globalOptions := ""
	if globalFlags != nil {
		globalOptions = " [global options]"
	}

	fmt.Fprintf(&usage, "  %s%s <subcommand> [options]\n\n", cmd.name, globalOptions)
	cmd.writeSubcommands(&usage)

	usage.WriteString("Global Flags:\n")
	usage.WriteString("  --version     Show version information\n")
	usage.WriteString("  --help        Show this help message\n")
	if globalFlags != nil {
		flags := *globalFlags
		flags.SetOutput(&usage)
		flags.PrintDefaults()
	}

	fmt.Fprintf(&usage, "\nRun '%s <subcommand> --help' for subcommand-specific options.\n", cmd.name)

	if _, err := io.WriteString(output, usage.String()); err != nil {
		return fmt.Errorf("writing usage: %w", err)
	}
	return nil
}

// VisitSubcommands visits each primary command and its aliases.
// The handler and flag factory are the functions that the caller registered.
func (cmd *Command) VisitSubcommands(visit func(name, description string, aliases []string,
	handler SubcommandHandler, flags func() (*flag.FlagSet, error))) {

	for name, sub := range cmd.subcommands {
		var aliases []string
		for alias, target := range cmd.aliases {
			if target == name {
				aliases = append(aliases, alias)
			}
		}

		visit(name, sub.description, aliases, sub.handler, sub.localFlags)
	}
}

func (subcmd *Subcommand) execute(args []string, opts ExecuteOptions) int {
	if opts.GlobalFlags == nil || subcmd.localFlags == nil {
		return subcmd.handler(args)
	}

	local, err := subcmd.localFlags()
	if err != nil {
		_, _ = fmt.Fprintf(opts.Diagnostics, "Preparing %s flags: %v\n", subcmd.name, err)
		return 1
	}

	globals, rest := extractFlags(args, opts.GlobalFlags, local)
	if len(globals) > 0 {
		if _, err := parseGlobalFlags(opts.GlobalFlags, globals, opts.Diagnostics); err != nil {
			return 1
		}
	}

	return subcmd.handler(rest)
}

func (cmd *Command) writeSubcommands(usage *strings.Builder) {
	if len(cmd.subcommands) == 0 {
		return
	}
	usage.WriteString("Subcommands:\n")
	names := make([]string, 0, len(cmd.subcommands))
	maxWidth := 0
	for name := range cmd.subcommands {
		names = append(names, name)
		maxWidth = max(maxWidth, len(name))
	}

	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(usage, "  %-*s  %s\n", maxWidth, name, cmd.subcommands[name].description)
	}

	usage.WriteByte('\n')
}

func (cmd *Command) writeVersion(opts ExecuteOptions) int {
	version := cmd.version
	if version == "" {
		version = "version not set"
	}

	if _, err := fmt.Fprintln(opts.Output, version); err != nil {
		_, _ = fmt.Fprintln(opts.Diagnostics, err)
		return 1
	}

	return 0
}

func (cmd *Command) showExecutionUsage(opts ExecuteOptions) int {
	if err := cmd.WriteUsage(opts.Output, opts.GlobalFlags); err != nil {
		_, _ = fmt.Fprintln(opts.Diagnostics, err)
		return 1
	}

	return 0
}

func parseGlobalFlags(flags *flag.FlagSet, args []string, diagnostics io.Writer) ([]string, error) {
	output := flags.Output()
	usage := flags.Usage
	defer func() {
		flags.SetOutput(output)
		flags.Usage = usage
	}()
	flags.SetOutput(diagnostics)
	flags.Usage = func() {}
	if err := flags.Parse(args); err != nil {
		return nil, fmt.Errorf("parsing global flags: %w", err)
	}

	return flags.Args(), nil
}

func isVersionFlag(arg string) bool {
	return arg == "--version" || arg == "-version"
}
