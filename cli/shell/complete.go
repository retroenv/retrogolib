package shell

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// maxCompletionNames limits the names that Tab prints for an unclear word.
const maxCompletionNames = 60

// CompleteFunc returns the text to insert at the end of the line. If more than one name fits and
// there is nothing to insert, it returns the names.
type CompleteFunc func(line string) (insert string, names []string)

// Candidate is one name that fits the word. A name that can continue, such as a directory, gets no space after it.
type Candidate struct {
	Name      string
	Continues bool
}

// Match finds the candidates that start with the word.
func Match(word string, quote rune, candidates []Candidate) (string, []string) {
	return match(word, quote, candidates, false)
}

// MatchFold matches names without regard to case.
func MatchFold(word string, quote rune, candidates []Candidate) (string, []string) {
	return match(word, quote, candidates, true)
}

// completionCycle steps through the names of an unclear word. A Tab that lists the names starts
// a cycle. Each further Tab puts the next name in place of the word, and after the last name the
// typed word comes back. A Tab continues the cycle only if the line and cursor did not change,
// because the terminal reports only some keys to the editor.
type completionCycle struct {
	line     string // line after the last Tab
	position int
	before   string // line before the cursor when the cycle started
	after    string // line after the cursor
	names    []string
	index    int // -1 selects the typed word
	quote    rune
	offset   int // length of the typed part of each name
}

// tab returns the line and cursor after a Tab, and the names to print.
func (cycle *completionCycle) tab(line string, position int, find CompleteFunc) (string, int, []string) {
	if cycle.names != nil && line == cycle.line && position == cycle.position {
		cycle.next()
		return cycle.line, cycle.position, nil
	}

	*cycle = completionCycle{}
	insert, names := find(line[:position])
	completed := line[:position] + insert + line[position:]
	cursor := position + len(insert)
	if len(names) > 1 {
		words, quote, _ := Words(completed[:cursor])
		word := words[len(words)-1]
		*cycle = completionCycle{
			line:     completed,
			position: cursor,
			before:   completed[:cursor],
			after:    completed[cursor:],
			names:    names,
			index:    -1,
			quote:    quote,
			offset:   completionOffset(word, names),
		}
	}

	return completed, cursor, names
}

// next skips names that cannot be quoted. After the last name, restore the typed text.
func (cycle *completionCycle) next() {
	var text string

	for cycle.index++; cycle.index < len(cycle.names); cycle.index++ {
		name := cycle.names[cycle.index]
		if cycle.offset > len(name) {
			continue
		}

		if suffix, ok := quoteCompletion(name[cycle.offset:], cycle.quote); ok {
			text = suffix
			break
		}
	}

	if cycle.index == len(cycle.names) {
		cycle.index = -1
	}

	cycle.line = cycle.before + text + cycle.after
	cycle.position = len(cycle.before) + len(text)
}

func match(word string, quote rune, candidates []Candidate, fold bool) (string, []string) {
	var names []string
	var continues bool

	for _, entry := range candidates {
		if strings.HasPrefix(entry.Name, word) ||
			fold && len(entry.Name) >= len(word) && strings.EqualFold(entry.Name[:len(word)], word) {

			names = append(names, entry.Name)
			continues = entry.Continues
		}
	}

	if len(names) == 0 {
		return "", nil
	}

	rest := sharedExtension(names, len(word), fold)
	insert, ok := quoteCompletion(rest, quote)
	if !ok {
		return "", nil
	}

	if len(names) == 1 && !continues {
		if quote != 0 {
			insert += string(quote)
		}

		return insert + " ", nil
	}
	if len(names) == 1 || insert != "" {
		return insert, nil
	}

	slices.Sort(names)

	return "", names
}

// Only skip a prefix that is already in the word. The word can start with a path or an option.
func completionOffset(word string, names []string) int {
	prefix := sharedExtension(names, 0, true)
	for n := min(len(word), len(prefix)); n > 0; n-- {
		if strings.EqualFold(word[len(word)-n:], prefix[:n]) {
			return n
		}
	}

	return 0
}

// sharedExtension returns the part after the typed prefix that all matches share.
func sharedExtension(names []string, offset int, fold bool) string {
	rest := []rune(names[0][offset:])

	for _, name := range names[1:] {
		other := []rune(name[offset:])
		length := 0
		for length < min(len(rest), len(other)) {
			if rest[length] != other[length] && (!fold || unicode.ToLower(rest[length]) != unicode.ToLower(other[length])) {
				break
			}
			length++
		}

		rest = rest[:length]
	}

	return string(rest)
}

// quoteCompletion protects separators and quotes. A backslash is always literal in single quotes.
func quoteCompletion(text string, quote rune) (string, bool) {
	if quote == '\'' {
		return text, !strings.ContainsRune(text, '\'')
	}

	var result strings.Builder
	for _, char := range text {
		switch {
		case char == '\\' && quote == '"':
			result.WriteString(`"'\'"`)
		case char == '\\':
			result.WriteString(`'\'`)

		case char == '"' || quote == 0 && escapable(char):
			result.WriteRune('\\')
			result.WriteRune(char)

		default:
			result.WriteRune(char)
		}
	}

	return result.String(), true
}

// completionList formats the names for the terminal.
func completionList(names []string) string {
	more := ""
	if len(names) > maxCompletionNames {
		more = fmt.Sprintf("  ... and %d more", len(names)-maxCompletionNames)
		names = names[:maxCompletionNames]
	}

	return strings.Join(names, "  ") + more + "\n"
}
