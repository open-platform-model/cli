// Package cueprint prints CUE syntax that was exported from an evaluated
// value, so that the output parses again.
package cueprint

import (
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/format"
)

// Node formats n, the result of cue.Value.Syntax, as CUE source. It quotes
// every field label "try" in n, in place: CUE 0.17.1 exports the label as a
// bare identifier, and the parser reads that as the start of a try clause.
// CUE 0.18.1 exports it quoted, so format.Node is enough from there on.
func Node(n ast.Node) ([]byte, error) {
	ast.Walk(n, func(n ast.Node) bool {
		if field, ok := n.(*ast.Field); ok {
			if label, ok := field.Label.(*ast.Ident); ok && label.Name == "try" {
				field.Label = ast.NewString(label.Name)
			}
		}
		return true
	}, nil)
	return format.Node(n)
}
