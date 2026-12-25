package cmdutiltest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

type recorded struct{ said []string }

func (r *recorded) Helper() {}
func (r *recorded) Fatalf(format string, a ...any) {
	r.said = append(r.said, "fatal: "+fmt.Sprintf(format, a...))
}
func (r *recorded) Skipf(format string, a ...any) {
	r.said = append(r.said, "skip: "+fmt.Sprintf(format, a...))
}

// Without the registry a run in CI fails, and a run elsewhere is skipped.
func TestUnavailable(t *testing.T) {
	for ci, want := range map[string]string{"true": "fatal: ", "": "skip: "} {
		t.Setenv("CI", ci)
		r := &recorded{}

		unavailable(r, errors.New("no network"))

		assert.Len(t, r.said, 1)
		assert.Contains(t, r.said[0], want)
	}
}
