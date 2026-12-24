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
// under origin.
func RelocateFor(mod *module.Module, origin string, ownValues bool, given findings.Relocate) findings.Relocate {
	if ownValues {
		return given
	}
	return DebugValuesRelocate(mod, filepath.Join(origin, "debugValues"))
}

// DebugValuesRelocate points the findings about a module's debugValues at the
// field in the module's own file. They are checked as a source printed from
// the module, under the name origin, which is no file the author has. A
// position there is moved to the field, and dropped where the file cannot be
// told, as for a published module.
func DebugValuesRelocate(mod *module.Module, origin string) findings.Relocate {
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
		if !printed {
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
			if _, err := os.Stat(at.Filename()); err != nil {
				continue
			}
			file, err := filepath.Abs(at.Filename())
			if err != nil {
				return
			}
			f.Positions = append([]liberrors.Position{{File: file, Line: at.Line(), Column: at.Column()}}, f.Positions...)
			return
		}
	}
}
