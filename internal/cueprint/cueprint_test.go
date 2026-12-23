package cueprint

import (
	"fmt"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A field may carry any name, in values and in a schema.
func TestNode_KeywordFieldNamesParseAgain(t *testing.T) {
	ctx := cuecontext.New()
	names := []string{
		"try", "else", "fallback", "if", "for", "in", "let", "func", "package",
		"import", "true", "false", "null", "or", "and", "div", "mod", "__x", "a-b",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			v := ctx.CompileString(fmt.Sprintf(`{
	%[1]q: ["x"]
	nested: {%[1]q: on: true}
	#schema: {%[1]q?: [...string], list: [{%[1]q: int | *1}]}
}`, name))
			require.NoError(t, v.Err())

			out, err := Node(v.Syntax(cue.Final(), cue.Concrete(false), cue.Definitions(true)))
			require.NoError(t, err)
			back := ctx.CompileBytes(out)
			require.NoError(t, back.Err(), "%s", out)

			key := cue.Str(name)
			for _, p := range []cue.Path{
				cue.MakePath(key, cue.Index(0)),
				cue.MakePath(cue.Str("nested"), key, cue.Str("on")),
				cue.MakePath(cue.Def("schema"), cue.Str("list"), cue.Index(0), key),
			} {
				assert.True(t, back.LookupPath(p).Equals(v.LookupPath(p)), "%s differs:\n%s", p, out)
			}
		})
	}
}
