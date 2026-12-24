package publish

import (
	"context"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanRender_DryRunDoesNotSayPushing(t *testing.T) {
	p := &Plan{Kind: KindModule, RegistryRepo: "example.com/modules/demo", Tag: "v1.2.0", RegistryChecked: true, DryRun: true}

	out := p.Render()

	assert.Contains(t, out, "GO (dry run): a publish would push example.com/modules/demo:v1.2.0; nothing was pushed")
	assert.NotContains(t, out, "pushing")
}

func TestRegistryCheck_NamesTheVersionFormItWants(t *testing.T) {
	for _, coordinate := range []string{"example.com/catalogs/demo@v0", "example.com/catalogs/demo@v1.2", "example.com/catalogs/demo@latest"} {
		_, err := RegistryCheck(context.Background(), CheckOptions{Coordinate: coordinate, Context: cuecontext.New()})

		require.Error(t, err, coordinate)
		assert.Contains(t, err.Error(), "write example.com/catalogs/demo@X.Y.Z", coordinate)
	}
}
