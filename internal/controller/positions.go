package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/encoding/yaml"

	liberrors "github.com/open-platform-model/library/opm/errors"

	"github.com/open-platform-model/cli/internal/findings"
)

// valuesLayer is one of the things the controller's values are made from: the
// values recorded on the instance, or one -f file.
type valuesLayer struct {
	// name is the file's path as given, or the words for the recorded values.
	name     string
	file     bool
	contents map[string]any
}

// relocate points the findings of a render at what the user wrote. The render
// reads the merged values as one source, whose lines no user has, so each
// finding is moved to the last layer that sets its field: the file and its
// line, or the recorded values.
func relocate(merged string, layers []valuesLayer) findings.Relocate {
	return func(f *liberrors.Finding) {
		kept := make([]liberrors.Position, 0, len(f.Positions))
		for _, p := range f.Positions {
			if p.File != merged {
				kept = append(kept, p)
			}
		}
		f.Positions = kept
		path := cue.ParsePath(f.Path)
		if path.Err() != nil {
			return
		}
		selectors := path.Selectors()
		if len(selectors) < 2 || selectors[0].String() != "values" {
			return
		}
		selectors = selectors[1:]
		// The longest part of the path that some layer sets.
		for n := len(selectors); n > 0; n-- {
			for i := len(layers) - 1; i >= 0; i-- {
				if !sets(layers[i].contents, selectors[:n]) {
					continue
				}
				f.Positions = append([]liberrors.Position{layers[i].position(selectors[:n])}, f.Positions...)
				return
			}
		}
	}
}

// sets reports whether contents holds a value at path.
func sets(contents any, path []cue.Selector) bool {
	for _, selector := range path {
		switch node := contents.(type) {
		case map[string]any:
			label := selector.String()
			if selector.IsString() {
				label = selector.Unquoted()
			}
			next, ok := node[label]
			if !ok {
				return false
			}
			contents = next
		case []any:
			if selector.Type() != cue.IndexLabel || selector.Index() >= len(node) {
				return false
			}
			contents = node[selector.Index()]
		default:
			return false
		}
	}
	return true
}

// position is where the layer sets path: the line in its file, the file alone
// when the line cannot be told, and the words for the recorded values.
func (l valuesLayer) position(path []cue.Selector) liberrors.Position {
	at := liberrors.Position{File: l.name}
	if !l.file {
		return at
	}
	if abs, err := filepath.Abs(l.name); err == nil {
		at.File = abs
	}
	data, err := os.ReadFile(l.name)
	if err != nil {
		return at
	}
	ctx := cuecontext.New()
	var v cue.Value
	switch strings.ToLower(filepath.Ext(l.name)) {
	case ".yaml", ".yml":
		file, err := yaml.Extract(l.name, data)
		if err != nil {
			return at
		}
		v = ctx.BuildFile(file)
	default:
		// JSON is CUE.
		v = ctx.CompileBytes(data, cue.Filename(l.name))
	}
	if wrapped := v.LookupPath(cue.ParsePath("values")); wrapped.Exists() {
		v = wrapped
	}
	pos := v.LookupPath(cue.MakePath(path...)).Pos()
	if pos.IsValid() && pos.Line() > 0 {
		at.Line, at.Column = pos.Line(), pos.Column()
	}
	return at
}

// recordedName names the recorded values where a finding points at them.
func recordedName() string {
	return fmt.Sprintf("values recorded on %s/%s", ControllerNamespace, ControllerInstanceName)
}
