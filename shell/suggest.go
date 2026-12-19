package shell

import (
	"slices"
	"strings"
)

// A unique match at this distance still qualifies for a suggestion.
const maxEditDistance = 3

// These names affect suggestions only. They do not replace registered commands.
var commandHabits = map[string]string{
	"bye":    exitCommand,
	"q":      exitCommand,
	"logout": exitCommand,
	"cls":    clearCommand,
	"copy":   "cp",
	"del":    "rm",
	"delete": "rm",
	"remove": "rm",
	"rd":     "rm",
	"rmdir":  "rm",
	"dir":    "ls",
	"ll":     "ls",
	"list":   "ls",
	"man":    helpCommand,
	"h":      helpCommand,
	"md":     "mkdir",
	"move":   "mv",
	"ren":    "mv",
	"rename": "mv",
	"type":   "cat",
}

// suggest changes only command words. Keep all arguments after the first word
// that does not match a command or a correction.
func (r *Registry) suggest(args []string) string {
	path := slices.Clone(args)
	lastChange := 0

	for i, word := range args {
		choices := r.commandWords(path[:i])
		if slices.Contains(choices, word) {
			continue
		}
		if strings.HasPrefix(word, "-") {
			break
		}

		best := closestWord(word, choices)
		if best == "" {
			break
		}

		path[i] = best
		lastChange = i + 1
	}

	if lastChange == 0 {
		return ""
	}
	// A corrected group must lead to a command that can run.
	_, builtin := builtinDescriptions[path[0]]
	if _, n := r.lookup(path); n >= lastChange || builtin && lastChange == 1 {
		return formatSuggestion(path)
	}

	return ""
}

func formatSuggestion(path []string) string {
	for i, word := range path {
		if word == "" {
			path[i] = "''"
			continue
		}
		if !printableName(word) {
			return ""
		}

		path[i], _ = quoteCompletion(word, 0)
	}

	return strings.Join(path, " ")
}

// closestWord prefers a lowercase match, a familiar command name, a unique
// prefix and then a unique nearest match, in that order.
func closestWord(word string, choices []string) string {
	lower := strings.ToLower(word)
	if slices.Contains(choices, lower) {
		return lower
	}
	if habit, ok := commandHabits[lower]; ok && slices.Contains(choices, habit) {
		return habit
	}

	var prefix, nearest string
	prefixes := 0
	closest := maxEditDistance + 1

	for _, choice := range choices {
		if strings.HasPrefix(choice, lower) {
			prefix = choice
			prefixes++
		}

		switch distance := editDistance(lower, choice); {
		case distance < closest:
			closest = distance
			nearest = choice

		case distance == closest:
			nearest = ""
		}
	}

	if prefixes == 1 {
		return prefix
	}
	if len(lower) > 2 {
		return nearest
	}

	return ""
}

// editDistance counts the insertions, deletions, substitutions and swaps of neighbors that
// change a into b.
func editDistance(a, b string) int {
	x := []rune(a)
	y := []rune(b)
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
