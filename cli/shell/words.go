package shell

import (
	"errors"
	"strings"
	"unicode"
)

// Split parses a command line into arguments.
func Split(line string) ([]string, error) {
	args, quote := splitLine(line, false)
	if quote != 0 {
		return nil, errors.New("unfinished quote")
	}
	return args, nil
}

// Words returns the words up to the cursor and the open quote, if any.
// The last word can be empty. A final backslash disables completion.
func Words(line string) ([]string, rune, bool) {
	words, quote := splitLine(line, true)
	return words, quote, !strings.HasSuffix(line, "\\")
}

func splitLine(line string, completing bool) ([]string, rune) {
	var args []string
	var word strings.Builder
	var quote rune
	var started, escaped bool

	for _, char := range line {
		switch {
		case escaped:
			// Keep path separators before ordinary characters.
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

	if escaped {
		word.WriteRune('\\')
	}

	if started || completing {
		args = append(args, word.String())
	}

	return args, quote
}

func escapable(char rune) bool {
	return unicode.IsSpace(char) || strings.ContainsRune(`"'`, char)
}
