package cli

import (
	"flag"
	"strings"
)

type argumentToken struct {
	count        int
	missingValue bool
	option       bool
	selected     bool
}

type boolFlag interface {
	IsBoolFlag() bool
}

// extractFlags separates selected flags from the remaining arguments.
// Other identifies flags whose values must stay with them in the remaining
// arguments. extractFlags keeps -- and all subsequent arguments in the remainder.
func extractFlags(args []string, selected, other *flag.FlagSet) (extracted, rest []string) {
	for len(args) > 0 {
		if args[0] == "--" {
			return extracted, append(rest, args...)
		}
		token := scanArgument(args, selected, other)
		if token.selected {
			extracted = append(extracted, args[:token.count]...)
		} else {
			rest = append(rest, args[:token.count]...)
		}

		args = args[token.count:]
	}

	return extracted, rest
}

// interspersedArgs moves options before operands for flag.FlagSet.Parse.
// Arguments after -- are operands. Unknown options go to Parse for validation.
func interspersedArgs(args []string, flags *flag.FlagSet) []string {
	var options, operands []string
	for len(args) > 0 {
		if args[0] == "--" {
			operands = append(operands, args[1:]...)
			break
		}

		token := scanArgument(args, flags, nil)
		if token.option {
			options = append(options, args[:token.count]...)
			if token.missingValue {
				return options
			}
		} else {
			operands = append(operands, args[0])
		}

		args = args[token.count:]
	}

	return append(append(options, "--"), operands...)
}

func scanArgument(args []string, selected, other *flag.FlagSet) argumentToken {
	token := argumentToken{
		count: 1,
	}
	name, option := strings.CutPrefix(args[0], "-")
	name = strings.TrimPrefix(name, "-")
	if !option || args[0] == "-" {
		return token
	}
	token.option = true
	if strings.HasPrefix(name, "-") || strings.HasPrefix(name, "=") {
		return token
	}
	name, _, inline := strings.Cut(name, "=")

	var definition *flag.Flag
	if selected != nil {
		definition = selected.Lookup(name)
	}

	token.selected = definition != nil
	if definition == nil && other != nil {
		definition = other.Lookup(name)
	}

	if inline || definition == nil {
		return token
	}
	if boolean, ok := definition.Value.(boolFlag); ok && boolean.IsBoolFlag() {
		return token
	}
	if len(args) == 1 {
		token.missingValue = true
		return token
	}

	token.count = 2

	return token
}
