package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/retroenv/retrogolib/set"
)

// Save saves the configuration to the original file, preserving comments.
func (c *Config) Save() error {
	if c.filename == "" {
		return ErrWriteOnly
	}
	return c.SaveAs(c.filename)
}

// SaveAs saves the configuration to a new file, preserving comments.
//
// SaveAs writes a temporary file in the same directory and then renames it to
// filename. Thus a failed save keeps the old file, and the directory must
// allow the creation of files. An existing file keeps its permission bits. A
// new file gets the permissions 0644 without the bits of the umask. When
// filename is a symbolic link, SaveAs replaces the file that the link points
// to and keeps the link.
func (c *Config) SaveAs(filename string) error {
	data, err := c.SaveBytes()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filename, data); err != nil {
		return fmt.Errorf("writing config file: %w", err)
	}
	return nil
}

// SaveBytes returns the configuration as bytes with preserved comments.
// A loaded line whose value is unchanged keeps its bytes. Thus a load and a
// save without changes give the same bytes.
func (c *Config) SaveBytes() ([]byte, error) {
	// Estimate buffer size based on structure elements
	estimatedSize := len(c.structure) * avgElementSize
	var buf strings.Builder
	buf.Grow(estimatedSize)

	if c.byteOrderMark {
		buf.WriteString("\uFEFF")
	}

	additions := c.newKeys()
	c.writeKeys(&buf, "", additions[-1])

	for i, element := range c.structure {
		switch element.Type {
		case commentElement, emptyLineElement, sectionElement:
			// Preserve comments, empty lines, and section headers as-is
			buf.WriteString(element.Content)
			buf.WriteByte('\n')

		case keyValueElement:
			c.writeElement(&buf, element)
		}

		c.writeKeys(&buf, element.Section, additions[i])
	}

	c.appendNewSections(&buf)

	data := buf.String()
	if c.noFinalNewline {
		data = strings.TrimSuffix(data, "\n")
	}

	return []byte(data), nil
}

// writeElement writes a loaded key line with its current value.
// It writes nothing if the key was removed. It writes the original line if
// the value is unchanged.
func (c *Config) writeElement(buf *strings.Builder, element StructureElement) {
	value, exists := c.sections[element.Section][element.Key]
	if !exists {
		return
	}

	if sameValue(value, element.value) {
		buf.WriteString(element.Content)
		buf.WriteByte('\n')
		return
	}

	buf.WriteString(c.formatKeyValue(element.Key, value))
	if element.InlineComment != "" {
		buf.WriteByte(' ')
		buf.WriteString(element.InlineComment)
	}

	// Keep the line ending of files that use CRLF.
	if strings.HasSuffix(element.Content, "\r") {
		buf.WriteByte('\r')
	}

	buf.WriteByte('\n')
}

// writeKeys writes the given keys of a section.
func (c *Config) writeKeys(buf *strings.Builder, section string, keys []string) {
	for _, key := range keys {
		buf.WriteString(c.formatKeyValue(key, c.sections[section][key]))
		buf.WriteString(c.lineEnding())
	}
}

// lineEnding returns the line ending for new lines. It is CRLF if the first
// line of the loaded file uses CRLF.
func (c *Config) lineEnding() string {
	if len(c.structure) > 0 && strings.HasSuffix(c.structure[0].Content, "\r") {
		return "\r\n"
	}
	return "\n"
}

// formatKeyValue formats a key-value pair matching original style.
func (c *Config) formatKeyValue(key string, value Value) string {
	if c.options.RawValues {
		return key + " = " + value.Raw
	}
	switch value.vtype {
	case stringType:
		// Always quote strings to maintain consistency and handle spaces
		return fmt.Sprintf("%s = %q", key, value.Raw)

	case hexType:
		if val, ok := value.parsed.(int); ok {
			return fmt.Sprintf("%s = 0x%X", key, val)
		}

	case boolType:
		return fmt.Sprintf("%s = %t", key, value.parsed.(bool))
	case intType:
		return fmt.Sprintf("%s = %d", key, value.parsed.(int))
	case floatType:
		// The raw text has the precision of the source type. The parsed
		// float64 of a float32 value has digits that the value does not need.
		return key + " = " + value.Raw
	}

	return key + " = " + value.Raw
}

// newKeys returns the keys that are not in the loaded file but belong to a
// loaded section or to the root level. The map key is the index of the structure
// element after which the keys must be written. Index -1 is the start of the file.
func (c *Config) newKeys() map[int][]string {
	loaded := make(map[string]set.Set[string], len(c.sections))
	anchors := make(map[string]int, len(c.sections))
	for i, element := range c.structure {
		if element.Type != sectionElement && element.Type != keyValueElement {
			continue
		}
		if loaded[element.Section] == nil {
			loaded[element.Section] = set.New[string]()
		}

		if element.Type == keyValueElement {
			loaded[element.Section].Add(element.Key)
		}

		anchors[element.Section] = i
	}

	if _, ok := anchors[""]; !ok {
		anchors[""] = c.rootAnchor()
	}

	additions := make(map[int][]string)
	for name, anchor := range anchors {
		for _, key := range slices.Sorted(maps.Keys(c.sections[name])) {
			if !loaded[name].Contains(key) {
				additions[anchor] = append(additions[anchor], key)
			}
		}
	}

	return additions
}

// rootAnchor returns the position for new root keys in a file without root keys.
// Root keys must come before the first section header and its comment lines.
func (c *Config) rootAnchor() int {
	header := slices.IndexFunc(c.structure, func(element StructureElement) bool {
		return element.Type == sectionElement
	})
	if header < 0 {
		return len(c.structure) - 1
	}
	for header > 0 && c.structure[header-1].Type == commentElement {
		header--
	}

	return header - 1
}

// appendNewSections adds the sections that were not in the loaded file.
func (c *Config) appendNewSections(buf *strings.Builder) {
	existing := set.New[string]()
	existing.Add("") // The root level has no header.
	for _, element := range c.structure {
		if element.Type == sectionElement {
			existing.Add(element.Section)
		}
	}

	for _, name := range slices.Sorted(maps.Keys(c.sections)) {
		if existing.Contains(name) {
			continue
		}
		if buf.Len() > 0 {
			buf.WriteString(c.lineEnding())
		}

		_, _ = fmt.Fprintf(buf, "[%s]%s", name, c.lineEnding())
		c.writeKeys(buf, name, slices.Sorted(maps.Keys(c.sections[name])))
	}
}

// sameValue reports whether the current value is the loaded value. Marshal
// can give a different text for the same value, for example "0xA" for
// "0x0a". The parsed value of a float32 field is not the loaded float64
// value, thus a float compares the value that its text gives.
func sameValue(current, loaded Value) bool {
	if current.vtype != loaded.vtype {
		return false
	}
	if current.Raw == loaded.Raw {
		return true
	}

	if current.vtype == floatType {
		f, err := strconv.ParseFloat(current.Raw, 64)
		return err == nil && f == loaded.parsed
	}
	return current.parsed == loaded.parsed
}

// writeFileAtomic writes data to a temporary file in the directory of the
// target and then renames the temporary file to the target.
func writeFileAtomic(filename string, data []byte) error {
	target, perm, existing, err := resolveSaveTarget(filename)
	if err != nil {
		return err
	}

	tmp, err := createTempFile(filepath.Dir(target), filepath.Base(target), perm)
	if err != nil {
		return err
	}

	tmpName := tmp.Name()
	if err := writeAndClose(tmp, data, perm, existing); err != nil {
		_ = os.Remove(tmpName)
		return err
	}

	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("replacing file: %w", err)
	}
	return nil
}

// resolveSaveTarget returns the file to replace and its permission bits. It
// follows symbolic links. For a file that does not exist, it returns the
// default permissions and false.
func resolveSaveTarget(filename string) (string, fs.FileMode, bool, error) {
	target, err := filepath.EvalSymlinks(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return filename, configFilePermissions, false, nil
	}
	if err != nil {
		return "", 0, false, fmt.Errorf("resolving file path: %w", err)
	}

	info, err := os.Stat(target)
	if err != nil {
		return "", 0, false, fmt.Errorf("reading file information: %w", err)
	}
	return target, info.Mode().Perm(), true, nil
}

// createTempFile creates a new file with a random name in dir. The operating
// system applies the umask to perm.
func createTempFile(dir, base string, perm fs.FileMode) (*os.File, error) {
	const attempts = 100

	for range attempts {
		name := filepath.Join(dir, "."+base+"."+strconv.FormatUint(rand.Uint64(), 36)+".tmp")
		file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("creating temporary file: %w", err)
		}
		return file, nil
	}

	return nil, errors.New("creating temporary file: all names exist")
}

// writeAndClose writes data to the file, flushes it to the storage, and
// closes it. For the replacement of an existing file, it sets perm without
// the umask.
func writeAndClose(file *os.File, data []byte, perm fs.FileMode, existing bool) error {
	_, err := file.Write(data)
	if err == nil && existing {
		err = file.Chmod(perm)
	}

	if err == nil {
		err = file.Sync()
	}

	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return fmt.Errorf("writing temporary file: %w", err)
	}
	return nil
}
