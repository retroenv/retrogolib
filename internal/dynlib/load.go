package dynlib

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/ebitengine/purego"
)

// LoadFunctions opens a dynamic library and registers functions from it.
func LoadFunctions(name string, imports map[string]any) (uintptr, error) {
	entry, _ := libraries.LoadOrStore(name, sync.OnceValues(func() (uintptr, error) {
		return open(name)
	}))
	lib, err := entry.(func() (uintptr, error))()
	if err != nil {
		return 0, err
	}

	if err := registerFunctions(lib, imports); err != nil {
		return 0, fmt.Errorf("registering functions: %w", err)
	}
	return lib, nil
}

// ErrNoLibraryNames is returned by LoadFirst for an empty list of names.
var ErrNoLibraryNames = errors.New("no library names")

// LoadFirst registers the functions from the first library in names that
// supplies all of them. If all libraries fail, the error contains the error of
// each library. For an empty list, LoadFirst returns ErrNoLibraryNames.
func LoadFirst(names []string, imports map[string]any) error {
	if len(names) == 0 {
		return ErrNoLibraryNames
	}

	var errs []error

	for _, name := range names {
		_, err := LoadFunctions(name, imports)
		if err == nil {
			return nil
		}
		errs = append(errs, fmt.Errorf("library %q: %w", name, err))
	}

	return errors.Join(errs...)
}

// Libraries stay loaded for the lifetime of their registered Go functions.
var libraries sync.Map

func registerFunction(lib uintptr, name string, ptr any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("registering function %q: %v", name, r)
		}
	}()

	purego.RegisterLibFunc(ptr, lib, name)
	return nil
}

func registerFunctions(lib uintptr, imports map[string]any) error {
	names := make([]string, 0, len(imports))
	for name := range imports {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		if err := registerFunction(lib, name, imports[name]); err != nil {
			return err
		}
	}

	return nil
}
