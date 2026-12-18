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

// Words splits the line. The last word is the one to complete and can be empty. The quote
// is the open quote character of that word, or zero.
func Words(line string) ([]string, rune, bool) {
	// The marker shows if the line ends in a word or in a space between words.
	const marker = "x"

	for _, quote := range []rune{0, '"', '\''} {
		end := ""
		if quote != 0 {
			end = string(quote)
		}

		words, err := Split(line + marker + end)
		if err != nil || len(words) == 0 {
			continue
		}
		last := len(words) - 1
		words[last] = strings.TrimSuffix(words[last], marker)

		return words, quote, !strings.HasSuffix(line, `\`)
	}

	return nil, 0, false
}

// Match finds the candidates that start with the word.
func Match(word string, quote rune, candidates []Candidate) (string, []string) {
	return match(word, quote, candidates, false)
}

// MatchFold matches names without regard to case.
func MatchFold(word string, quote rune, candidates []Candidate) (string, []string) {
	return match(word, quote, candidates, true)
}

func match(word string, quote rune, candidates []Candidate, fold bool) (string, []string) {
	var matches []Candidate
	for _, entry := range candidates {
		if strings.HasPrefix(entry.Name, word) ||
			fold && len(entry.Name) >= len(word) && strings.EqualFold(entry.Name[:len(word)], word) {

			matches = append(matches, entry)
		}
	}

	if len(matches) == 0 {
		return "", nil
	}

	rest := sharedExtension(matches, len(word), fold)
	insert, ok := quoteCompletion(rest, quote)
	if !ok {
		return "", nil
	}
	if len(matches) == 1 {
		if !matches[0].Continues {
			if quote != 0 {
				insert += string(quote)
			}

			insert += " "
		}

		return insert, nil
	}
	if insert != "" {
		return insert, nil
	}

	names := make([]string, 0, len(matches))
	for _, entry := range matches {
		names = append(names, entry.Name)
	}

	slices.Sort(names)

	return "", names
}

// sharedExtension returns the part after the typed prefix that all matches share.
func sharedExtension(matches []Candidate, offset int, fold bool) string {
	rest := []rune(matches[0].Name[offset:])
	for _, entry := range matches[1:] {
		other := []rune(entry.Name[offset:])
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

// quoteCompletion writes the text so that Split reads it back unchanged.
func quoteCompletion(text string, quote rune) (string, bool) {
	switch quote {
	case '\'':
		return text, !strings.ContainsRune(text, '\'')
	case '"':
		return strings.ReplaceAll(text, `"`, `\"`), true
	default:
		return strings.NewReplacer(" ", `\ `, `"`, `\"`, "'", `\'`).Replace(text), true
	}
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
