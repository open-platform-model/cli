package modref

import (
	"iter"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// CoreMajors returns the majors of opmodel.dev/core among the dependency
// paths of a module file, lowest first, in version order. The order of
// depPaths never changes the result. A path counts when its part before the
// "@" is exactly opmodel.dev/core. The result is empty when none counts.
func CoreMajors(depPaths iter.Seq[string]) []string {
	var majors []string
	for dep := range depPaths {
		if p, m, ok := strings.Cut(dep, "@"); ok && p == corePath {
			majors = append(majors, m)
		}
	}
	slices.SortFunc(majors, semver.Compare)
	return slices.Compact(majors)
}
