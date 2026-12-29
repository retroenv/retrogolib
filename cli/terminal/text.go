package terminal

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text escapes control characters and invalid UTF-8 for display. It keeps printable characters,
// backslashes included, so that Windows paths display as they are.
func Text(value string) string {
	var text strings.Builder
	for index, char := range value {
		// The loop gives RuneError for an invalid byte and for a valid U+FFFD character.
		invalidByte := char == utf8.RuneError && !strings.HasPrefix(value[index:], "\uFFFD")

		switch {
		case invalidByte:
			fmt.Fprintf(&text, `\x%02x`, value[index])
		case strconv.IsPrint(char):
			text.WriteRune(char)

		default:
			// Use the escape sequence without the single quotes.
			quoted := strconv.QuoteRune(char)
			text.WriteString(quoted[1 : len(quoted)-1])
		}
	}

	return text.String()
}

// DisplayText replaces control characters with question marks, so that a file cannot send commands
// to the terminal. It keeps line breaks and tabs. Text that is not empty ends with a line break, so
// that the prompt starts on a new line.
func DisplayText(text string) string {
	safeChar := func(char rune) rune {
		if char == '\n' || char == '\t' {
			return char
		}
		return SafeRune(char)
	}

	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.Map(safeChar, text)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	return text
}

// PrintValue prints a decoded JSON value as indented text. It prints the keys of an object in
// alphabetical order, with spaces in place of underscores. Set align to align the keys in each
// object.
func PrintValue(output io.Writer, value any, align bool) error {
	var text strings.Builder
	formatValue(&text, value, "", align)

	if _, err := io.WriteString(output, text.String()); err != nil {
		return fmt.Errorf("writing value: %w", err)
	}
	return nil
}

// SafeRune replaces control characters with question marks.
func SafeRune(r rune) rune {
	if unicode.IsControl(r) {
		return '?'
	}
	return r
}

// formatValue adds a value of any type to the text. Each line starts with indent.
func formatValue(text *strings.Builder, value any, indent string, align bool) {
	switch item := value.(type) {
	case map[string]any:
		formatFields(text, item, indent, align)
	case []any:
		formatList(text, item, indent, align)
	default:
		fmt.Fprintf(text, "%s%s\n", indent, scalarText(item))
	}
}

// formatList adds each element after a dash. The fields of an object start on the next line.
func formatList(text *strings.Builder, elements []any, indent string, align bool) {
	if len(elements) == 0 {
		fmt.Fprintf(text, "%s(none)\n", indent)
		return
	}

	for _, element := range elements {
		elementIndent := indent + "- "
		if _, isObject := element.(map[string]any); isObject {
			fmt.Fprintf(text, "%s-\n", indent)
			elementIndent = indent + "  "
		}

		formatValue(text, element, elementIndent, align)
	}
}

// formatFields adds the fields of an object. A field with one value uses one line. The contents of
// an object or a list start on the next line.
func formatFields(text *strings.Builder, fields map[string]any, indent string, align bool) {
	if len(fields) == 0 {
		fmt.Fprintf(text, "%s(none)\n", indent)
		return
	}

	keys := slices.Sorted(maps.Keys(fields))
	labels := make([]string, len(keys))
	width := 0 // A width of zero does not add spaces before a label.
	for i, key := range keys {
		labels[i] = Text(strings.ReplaceAll(key, "_", " "))
		if align {
			// The format verb counts the width in characters.
			width = max(width, utf8.RuneCountInString(labels[i]))
		}
	}

	for i, key := range keys {
		fmt.Fprintf(text, "%s%*s:", indent, width, labels[i])

		switch value := fields[key].(type) {
		case map[string]any, []any:
			text.WriteByte('\n')
			formatValue(text, value, indent+"  ", align)

		default:
			fmt.Fprintf(text, " %s\n", scalarText(value))
		}
	}
}

// scalarText formats a value that is not an object or a list. It makes strings safe for display.
func scalarText(value any) string {
	if text, ok := value.(string); ok {
		return Text(text)
	}
	return fmt.Sprint(value)
}
