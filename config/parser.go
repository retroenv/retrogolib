package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/retroenv/retrogolib/set"
)

// parser handles parsing configuration data with structure tracking.
type parser struct {
	data           []byte
	line           int
	config         *Config
	currentSection string
	seenItems      set.Set[string] // Track seen sections and keys using composite keys
	itemLines      map[string]int  // Track line numbers for sections and keys
}

func newValue(raw string, parsed any, valueType ValueType) Value {
	return Value{
		Raw:    raw,
		parsed: parsed,
		vtype:  valueType,
	}
}

// parse parses the configuration data.
func (p *parser) parse() error {
	content := string(p.data)
	p.config.noFinalNewline = content != "" && !strings.HasSuffix(content, "\n")
	lines := strings.Split(content, "\n")
	// The last line terminator does not start a new line.
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) > maxLines {
		return fmt.Errorf("%w: %d exceeds limit of %d", ErrTooManyLines, len(lines), maxLines)
	}

	for i, line := range lines {
		p.line = i + 1
		// Accept a UTF-8 byte order mark only at the start of the input.
		if i == 0 {
			var found bool
			line, found = strings.CutPrefix(line, "\uFEFF")
			p.config.byteOrderMark = found
		}

		if err := p.parseLine(line); err != nil {
			return &ParseError{
				Line: p.line,
				Pos:  0,
				Msg:  err.Error(),
				Err:  err,
			}
		}
	}

	return nil
}

// parseLine parses a single line and tracks structure.
func (p *parser) parseLine(line string) error {
	original := line
	trimmed := strings.TrimSpace(line)
	// Ignore trailing header comments when parsing; keep the original line for Save.
	if strings.HasPrefix(trimmed, "[") && p.config.options.InlineComments {
		trimmed = stripInlineComment(trimmed, p.config.options.CommentPrefixes)
	}

	// Track original structure element
	element := StructureElement{
		Line:    p.line,
		Content: original,
		Section: p.currentSection,
	}

	// A comment character can have more than one byte.
	first, size := utf8.DecodeRuneInString(trimmed)

	switch {
	case trimmed == "":
		element.Type = emptyLineElement

	case strings.ContainsRune(p.config.options.CommentPrefixes, first):
		element.Type = commentElement
		comment := Comment{
			Line:    p.line,
			Text:    strings.TrimSpace(trimmed[size:]),
			Section: p.currentSection,
		}
		p.config.comments = append(p.config.comments, comment)

	case strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]"):
		element.Type = sectionElement
		if err := p.parseSection(trimmed, &element); err != nil {
			return err
		}

	case strings.Contains(trimmed, "="):
		element.Type = keyValueElement
		if err := p.parseKeyValue(trimmed, &element); err != nil {
			return err
		}

	default:
		return fmt.Errorf("invalid line format: %s", trimmed)
	}

	p.config.structure = append(p.config.structure, element)

	return nil
}

// parseSection parses a section header and validates it.
func (p *parser) parseSection(trimmed string, element *StructureElement) error {
	sectionName := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
	if sectionName == "" {
		return errors.New("empty section name")
	}
	// A bracket in the name is usually the rest of a comment, for example in
	// "[a] # see [b]" without InlineComments.
	if strings.ContainsAny(sectionName, "[]") {
		return fmt.Errorf("invalid section name %q: a section name cannot contain [ or ]", sectionName)
	}

	if len(sectionName) > maxNameLength {
		return fmt.Errorf("%w: %d characters exceeds limit of %d", ErrSectionNameTooLong, len(sectionName), maxNameLength)
	}

	normalizedSection := p.config.normalizeName(sectionName)
	sectionKey := "section:" + normalizedSection
	if p.seenItems.Contains(sectionKey) && !p.config.options.AllowRepeatedSections {
		firstLine := p.itemLines[sectionKey]
		return fmt.Errorf("%w: section '%s' first defined at line %d", ErrDuplicateSection, sectionName, firstLine)
	}

	// Track this section using normalized name
	p.seenItems.Add(sectionKey)
	p.itemLines[sectionKey] = p.line

	p.currentSection = normalizedSection
	element.Section = normalizedSection
	// Reopened sections share their existing values and duplicate-key tracking.
	if p.config.sections[normalizedSection] == nil {
		p.config.sections[normalizedSection] = make(Section)
	}

	return nil
}

// parseKeyValue parses a key-value pair. The line must contain "=".
func (p *parser) parseKeyValue(line string, element *StructureElement) error {
	keyStr, valueStr, _ := strings.Cut(line, "=")
	key := strings.TrimSpace(keyStr)
	valueStr = strings.TrimSpace(valueStr)

	if key == "" {
		return errors.New("empty key name")
	}

	// Root-level keys have the empty section name.
	sectionName := p.currentSection

	// The limit applies to the stored name, because Save writes this name.
	normalizedKey := p.config.normalizeName(key)
	if len(normalizedKey) > maxNameLength {
		return fmt.Errorf("%w: %d characters exceeds limit of %d", ErrKeyNameTooLong, len(normalizedKey), maxNameLength)
	}
	// A name cannot contain a newline, so it is a safe separator.
	keyItem := "key:" + sectionName + "\n" + normalizedKey
	if p.seenItems.Contains(keyItem) {
		firstLine := p.itemLines[keyItem]
		if sectionName == "" {
			return fmt.Errorf("%w: key '%s' at root level first defined at line %d", ErrDuplicateKey, key, firstLine)
		}
		return fmt.Errorf("%w: key '%s' in section '%s' first defined at line %d", ErrDuplicateKey, key, sectionName, firstLine)
	}

	// Track this key using normalized name
	p.seenItems.Add(keyItem)
	p.itemLines[keyItem] = p.line

	element.Key = normalizedKey
	element.Section = sectionName

	// Literal sections keep comment characters in values, using the configured case policy.
	if p.config.stripsInlineComments(sectionName) {
		clean := stripInlineComment(valueStr, p.config.options.CommentPrefixes)
		// Retain the removed suffix so Save can restore the trailing comment.
		element.InlineComment = strings.TrimSpace(valueStr[len(clean):])
		valueStr = clean
	}

	value, err := p.parseValue(valueStr)
	if err != nil {
		return fmt.Errorf("parsing value for key %s: %w", key, err)
	}

	if p.config.sections[sectionName] == nil {
		p.config.sections[sectionName] = make(Section)
	}

	p.config.sections[sectionName][normalizedKey] = value
	element.value = value

	return nil
}

// parseValue parses a configuration value and determines its type.
func (p *parser) parseValue(valueStr string) (Value, error) {
	if p.config.options.RawValues {
		return newValue(valueStr, valueStr, stringType), nil
	}
	if valueStr == "" {
		return newValue("", "", stringType), nil
	}

	// Check for quoted string
	if strings.HasPrefix(valueStr, `"`) {
		unquoted, err := strconv.Unquote(valueStr)
		if err != nil {
			return Value{}, fmt.Errorf("invalid quoted string: %w", err)
		}
		return newValue(unquoted, unquoted, stringType), nil
	}

	// Check for boolean
	if valueStr == "true" || valueStr == "false" {
		parsed, _ := strconv.ParseBool(valueStr)
		return newValue(valueStr, parsed, boolType), nil
	}

	// Check for hexadecimal
	if strings.HasPrefix(valueStr, "0x") || strings.HasPrefix(valueStr, "0X") {
		parsed, err := strconv.ParseInt(valueStr, 0, 64)
		if err != nil {
			return Value{}, fmt.Errorf("invalid hex value: %w", err)
		}
		return newValue(valueStr, int(parsed), hexType), nil
	}

	// Check for integer
	if intVal, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
		return newValue(valueStr, int(intVal), intType), nil
	}

	// Check for float
	if floatVal, err := strconv.ParseFloat(valueStr, 64); err == nil {
		return newValue(valueStr, floatVal, floatType), nil
	}

	// Default to string
	return newValue(valueStr, valueStr, stringType), nil
}

// stripInlineComment trims whitespace and removes comments outside double quotes.
// Within quotes, a backslash escapes the next character, including another quote.
func stripInlineComment(value, prefixes string) string {
	quoted := false
	escaped := false
	for i, ch := range value {
		if escaped {
			escaped = false
			continue
		}
		if quoted && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			quoted = !quoted
		}

		if !quoted && strings.ContainsRune(prefixes, ch) {
			return strings.TrimSpace(value[:i])
		}
	}

	return strings.TrimSpace(value)
}
