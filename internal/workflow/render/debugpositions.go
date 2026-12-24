package render

import (
	"os"
	"path/filepath"

	"cuelang.org/go/cue"

	liberrors "github.com/open-platform-model/library/opm/errors"
	"github.com/open-platform-model/library/opm/module"

	"github.com/open-platform-model/cli/internal/findings"
)

// RelocateFor is how to point the findings about the values of a module: given
// holds the caller's own relocation, and ownValues says that the caller gave
// values. Without them the findings are about the module's debugValues, read
// under origin. dir is the module's own directory, "" for a published module.
func RelocateFor(mod *module.Module, origin, dir string, ownValues bool, given findings.Relocate) findings.Relocate {
	if ownValues {
		return given
	}
	return DebugValuesRelocate(mod, filepath.Join(origin, "debugValues"), dir)
}

// DebugValuesRelocate points the findings about a module's debugValues at the
// field in the module's own file. They are checked as a source printed from
// the module, under the name origin, which is no file the author has. A
// position there is moved to the field, when the field is written in a file
// inside dir, and dropped otherwise. A published module has no dir: its files,
// and those of the modules it imports, are in the CUE cache.
func DebugValuesRelocate(mod *module.Module, origin, dir string) findings.Relocate {
	return func(f *liberrors.Finding) {
		kept := make([]liberrors.Position, 0, len(f.Positions))
		printed := false
		for _, p := range f.Positions {
			if p.File == origin {
				printed = true
				continue
			}
			kept = append(kept, p)
		}
		f.Positions = kept
		if !printed || dir == "" {
			return
		}
		path := cue.ParsePath(f.Path)
		if path.Err() != nil {
			return
		}
		selectors := path.Selectors()
		if len(selectors) == 0 {
			return
		}
		// The longest part of the path that the module writes out.
		for n := len(selectors); n > 0; n-- {
			at := mod.DebugValues().LookupPath(cue.MakePath(selectors[1:n]...)).Pos()
			if !at.IsValid() {
				continue
			}
			file, ok := fileInside(dir, at.Filename())
			if !ok {
				continue
			}
			f.Positions = append([]liberrors.Position{{File: file, Line: at.Line(), Column: at.Column()}}, f.Positions...)
			return
		}
	}
}

// fileInside is the absolute path of file, when it is a file inside dir.
func fileInside(dir, file string) (string, bool) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return "", false
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	if _, err := os.Stat(abs); err != nil {
		return "", false
	}
	return abs, true
}
