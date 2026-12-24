package render

import (
	"path/filepath"

	cueerrors "cuelang.org/go/cue/errors"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/output"
)

// valuesOverrideHint is the line added to a conflict between a -f file and the
// instance package's values.cue.
const valuesOverrideHint = "values files add to values.cue and cannot override it: to change a value there, remove it from values.cue."

// printAcquireError prints why an instance package was not acquired, with the
// override hint when that is the reason.
func printAcquireError(err error, instanceDir string, sources []kernel.Source) {
	printValidationError(err)
	if overridesPackageValues(err, instanceDir, sources) {
		output.Info(valuesOverrideHint)
	}
}

// renderedValuesFile is the file the library writes the merged -f values into,
// beside the package's own files. A conflict it cannot attribute to a source
// is positioned there.
const renderedValuesFile = "opm-values.cue"

// overridesPackageValues reports that one of err's errors has a position both
// in the package's values.cue and in the values of the -f sources: the user
// tried to override a value, which CUE's unification refuses as a conflict.
func overridesPackageValues(err error, instanceDir string, sources []kernel.Source) bool {
	packageValues := absPath(filepath.Join(instanceDir, "values.cue"))
	files := make(map[string]bool, len(sources)+1)
	if len(sources) > 0 {
		files[absPath(filepath.Join(instanceDir, renderedValuesFile))] = true
	}
	for _, s := range sources {
		files[absPath(s.Origin)] = true
	}
	delete(files, packageValues)

	for _, e := range cueerrors.Errors(err) {
		var inPackage, inFile bool
		for _, pos := range cueerrors.Positions(e) {
			name := absPath(pos.Filename())
			inPackage = inPackage || name == packageValues
			inFile = inFile || files[name]
		}
		if inPackage && inFile {
			return true
		}
	}
	return false
}

// absPath is path made absolute, or path itself when that fails.
func absPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return abs
}
