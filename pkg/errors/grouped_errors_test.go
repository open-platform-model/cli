package errors_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/cue/token"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

func messages(groups []oerrors.GroupedError) []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.Message)
	}
	return out
}

func TestGroupedErrors_Messages(t *testing.T) {
	cause := errors.New("open data.json: no such file or directory")
	other := errors.New("open other.json: no such file or directory")

	for _, tc := range []struct {
		name string
		err  error
		want []string
	}{
		{
			"a wrapped error keeps its cause",
			cueerrors.Wrapf(cause, token.NoPos, "@%s", "embed"),
			[]string{"@embed: open data.json: no such file or directory"},
		},
		{
			"every level of the chain is kept once",
			cueerrors.Wrapf(cueerrors.Wrapf(cause, token.NoPos, "read %s", "data.json"), token.NoPos, "@%s", "embed"),
			[]string{"@embed: read data.json: open data.json: no such file or directory"},
		},
		{
			"each wrapped error in a list keeps its own cause",
			cueerrors.Append(
				cueerrors.Wrapf(cause, token.NoPos, "@embed"),
				cueerrors.Wrapf(other, token.NoPos, "@embed"),
			),
			[]string{
				"@embed: open data.json: no such file or directory",
				"@embed: open other.json: no such file or directory",
			},
		},
		{
			"a wrapper with no message of its own shows the cause alone",
			cueerrors.Wrapf(cause, token.NoPos, ""),
			[]string{"open data.json: no such file or directory"},
		},
		{
			"an error that wraps nothing is unchanged",
			cueerrors.Newf(token.NoPos, "field %s not allowed", "a"),
			[]string{"field a not allowed"},
		},
		{
			"a message that states its cause does not get it again",
			cueerrors.Wrapf(cause, token.NoPos, "failed to stat %s: %v", "data.json", cause),
			[]string{"failed to stat data.json: open data.json: no such file or directory"},
		},
		{
			"a cause that states its own cause does not get it again",
			cueerrors.Wrapf(cueerrors.Wrapf(cause, token.NoPos, "%v", cause), token.NoPos, "@%s", "embed"),
			[]string{"@embed: open data.json: no such file or directory"},
		},
		{
			"a disjunction summary in a cause does not drop the error",
			cueerrors.Wrapf(errors.New("2 errors in empty disjunction"), token.NoPos, "invalid value"),
			[]string{"invalid value: 2 errors in empty disjunction"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, messages(oerrors.GroupedErrorsFromError(fmt.Errorf("loading: %w", tc.err))))
		})
	}
}

func TestGroupedErrors_MissingEmbedFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	write("cue.mod/module.cue", "module: \"test.example/embed@v0\"\nlanguage: version: \"v0.17.0\"\n")
	write("x.cue", "@extern(embed)\n\npackage x\n\ndata: _ @embed(file=\"data.json\")\n")

	instances := load.Instances([]string{"."}, &load.Config{Dir: dir})
	require.Len(t, instances, 1)
	require.NoError(t, instances[0].Err)
	err := cuecontext.New().BuildInstance(instances[0]).Err()
	require.Error(t, err)

	groups := oerrors.GroupedErrorsFromError(err)
	require.Len(t, groups, 1)
	assert.Contains(t, groups[0].Message, "@embed: ")
	assert.Contains(t, groups[0].Message, "data.json")
	assert.Contains(t, groups[0].Message, "no such file or directory")
	require.Len(t, groups[0].Locations, 1)
	assert.Equal(t, "x.cue", groups[0].Locations[0].File)
}
