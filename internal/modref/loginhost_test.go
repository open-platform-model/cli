package modref

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The login command of a route keeps +insecure, also behind a repository
// prefix.
func TestLoginHost(t *testing.T) {
	for route, want := range map[string]string{
		"ghcr.io/open-platform-model":    "ghcr.io",
		"127.0.0.1:5068+insecure":        "127.0.0.1:5068+insecure",
		"127.0.0.1:5068/prefix+insecure": "127.0.0.1:5068+insecure",
		"a.example=b,c":                  "",
	} {
		assert.Equal(t, want, loginHost(route), route)
	}
}
