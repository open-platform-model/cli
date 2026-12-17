package modref

import "iter"

// CoreMajors returns the majors of opmodel.dev/core among the dependency
// paths of a module file, lowest first. The order of depPaths never changes
// the result.
func CoreMajors(depPaths iter.Seq[string]) []string {
	panic("not implemented")
}
