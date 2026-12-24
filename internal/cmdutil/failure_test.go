package cmdutil

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNamedIn(t *testing.T) {
	modules := []string{"example.com/dep@v0", "example.com/dep2@v0", "opmodel.dev/catalogs/opm@v4"}
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"cannot fetch example.com/dep@v0.2.0: 403", []string{"example.com/dep@v0"}},
		{`cannot find package "example.com/dep2"`, []string{"example.com/dep2@v0"}},
		{"cannot find module providing package opmodel.dev/catalogs/opm/resources@v4", []string{"opmodel.dev/catalogs/opm@v4"}},
		{`Get "http://r/v2/example.com/dep/blobs/x": refused`, []string{"example.com/dep@v0"}},
		{`cannot find package "example.org/typo@v0"`, nil},
		{"my-example.com/dep-x is something else", nil},
	} {
		assert.Equal(t, tc.want, namedIn(errors.New(tc.text), modules), tc.text)
	}
}
