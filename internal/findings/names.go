package findings

import (
	"strings"

	liberrors "github.com/open-platform-model/library/opm/errors"
)

// unquoted is said of a value that CUE read as the name of something that does
// not exist. CUE's own sentence quotes that name, which is the value itself
// when the quotes of a secret were forgotten.
const unquoted = "a word without quotes is read as a name, and nothing has that name: put text in quotes"

// withoutName leaves the name of the user's file out of a finding about a
// value. It goes when the library does this itself.
func withoutName(f *liberrors.Finding) {
	if !underValues(f.Path) {
		return
	}
	if strings.HasPrefix(f.Message, `reference "`) || strings.HasPrefix(f.Message, "undefined field") {
		f.Message = unquoted
	}
}

// underValues reports a path to a value of the user's: of the values of an
// instance, or of the debugValues of a module.
func underValues(path string) bool {
	for _, root := range []string{"values", "debugValues"} {
		if path == root || strings.HasPrefix(path, root+".") || strings.HasPrefix(path, root+"[") {
			return true
		}
	}
	return false
}
