package shell

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/retroenv/retrogolib/set"
)

// ValueFunc completes a value. The quote is zero for an unquoted word.
type ValueFunc func(word string, quote rune) (string, []string)

// Arguments describes command options and positional arguments.
// Use the same name for an option and its positional form.
type Arguments struct {
	Flags      *flag.FlagSet
	Positional []string
	Rest       ValueFunc
	Values     map[string]ValueFunc
}

// Complete matches the current word after the preceding arguments.
func (spec Arguments) Complete(args []string, word string, quote rune) (string, []string) {
	if spec.Flags == nil {
		spec.Flags = &flag.FlagSet{}
	}

	used := set.New[string]()
	position, name, literal := spec.scan(args, used)
	if position < 0 {
		return "", nil
	}

	if name == "" && !literal && strings.HasPrefix(word, "-") {
		option, value, inline := strings.Cut(word, "=")
		if !inline {
			return Match(word, quote, spec.flagCandidates(used))
		}

		name = strings.TrimLeft(option, "-")
		f := spec.Flags.Lookup(name)
		if f == nil {
			return "", nil
		}
		if booleanFlag(f) {
			return Choices("false", "true")(value, quote)
		}

		word = value
	}

	complete := spec.Rest

	switch {
	case name != "":
		complete = spec.Values[name]

	case position < len(spec.Positional):
		name = spec.Positional[position]
		if used.Contains(name) {
			return "", nil
		}

		complete = spec.Values[name]
	}

	if complete != nil {
		return complete(word, quote)
	}
	return "", nil
}

// scan counts operands and identifies an option that still needs a value.
func (spec Arguments) scan(args []string, used set.Set[string]) (position int, value string, literal bool) {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" {
			return position + len(args), "", true
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if position < len(spec.Positional) {
				used.Add(spec.Positional[position])
			}

			position++
			continue
		}

		name, _, inline := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		f := spec.Flags.Lookup(name)
		if f == nil {
			return -1, "", false
		}
		used.Add(name)
		if inline || booleanFlag(f) {
			continue
		}
		if len(args) == 0 {
			return position, name, false
		}

		args = args[1:]
	}

	return position, "", false
}

func (spec Arguments) flagCandidates(used set.Set[string]) []Candidate {
	names := []Candidate{{Name: "--help"}}
	spec.Flags.VisitAll(func(f *flag.Flag) {
		if used.Contains(f.Name) {
			return
		}
		prefix := "--"
		if len(f.Name) == 1 {
			prefix = "-"
		}

		names = append(names, Candidate{Name: prefix + f.Name})
	})

	return names
}

// Files completes a local path.
func Files(word string, quote rune) (string, []string) {
	return files(word, quote, false, nil)
}

// FilesWithExtensions completes a local directory or a file with one of the
// extensions, such as .nes. The extensions match in any case.
func FilesWithExtensions(extensions ...string) ValueFunc {
	return func(word string, quote rune) (string, []string) {
		return files(word, quote, false, extensions)
	}
}

// Directories completes a local directory.
func Directories(word string, quote rune) (string, []string) {
	return files(word, quote, true, nil)
}

// Choices completes a value from a fixed list.
func Choices(values ...string) ValueFunc {
	entries := make([]Candidate, 0, len(values))
	for _, v := range values {
		entries = append(entries, Candidate{Name: v})
	}

	return func(word string, quote rune) (string, []string) {
		return Match(word, quote, entries)
	}
}

// AppendPath adds a safe file name. Set first for the first path component.
func AppendPath(found []Candidate, name string, directory, first bool) []Candidate {
	if first && strings.HasPrefix(name, "-") || !utf8.ValidString(name) || !printableName(name) {
		return found
	}
	if directory {
		name += "/"
	}

	return append(found, Candidate{
		Name:      name,
		Continues: directory,
	})
}

type boolFlag interface {
	IsBoolFlag() bool
}

func files(word string, quote rune, dirsOnly bool, extensions []string) (string, []string) {
	folder, base := filepath.Split(word)
	entries, err := os.ReadDir(filepath.Clean(folder))
	if err != nil {
		return "", nil
	}

	showHidden := strings.HasPrefix(base, ".")
	var candidates []Candidate

	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && (dirsOnly || !hasExtension(name, extensions)) {
			continue
		}
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}

		candidates = AppendPath(candidates, name, entry.IsDir(), folder == "")
	}

	return Match(base, quote, candidates)
}

// An empty list of extensions accepts all files.
func hasExtension(name string, extensions []string) bool {
	if len(extensions) == 0 {
		return true
	}
	ext := filepath.Ext(name)
	for _, want := range extensions {
		if strings.EqualFold(ext, want) {
			return true
		}
	}

	return false
}

func printableName(name string) bool {
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return false
		}
	}

	return true
}

func booleanFlag(f *flag.Flag) bool {
	value, ok := f.Value.(boolFlag)
	return ok && value.IsBoolFlag()
}
