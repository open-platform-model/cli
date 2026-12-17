package modref

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCoreMajors_SameResultInEveryOrder(t *testing.T) {
	coreFirst := []string{
		"opmodel.dev/core@v2",
		"opmodel.dev/catalogs/opm@v4",
		"opmodel.dev/core-extra@v1",
		"opmodel.dev/core@v1",
	}
	coreLast := slices.Clone(coreFirst)
	slices.Reverse(coreLast)

	assert.Equal(t, []string{"v1", "v2"}, CoreMajors(slices.Values(coreFirst)))
	assert.Equal(t, []string{"v1", "v2"}, CoreMajors(slices.Values(coreLast)))
}

func TestCoreMajors_VersionOrderNotTextOrder(t *testing.T) {
	paths := []string{
		"opmodel.dev/core@v10",
		"opmodel.dev/core@v2",
		"opmodel.dev/core@v3",
		"opmodel.dev/core@v1",
	}
	assert.Equal(t, []string{"v1", "v2", "v3", "v10"}, CoreMajors(slices.Values(paths)))
}

func TestCoreMajors_NoCorePath(t *testing.T) {
	paths := []string{"opmodel.dev/catalogs/opm@v4", "opmodel.dev/core-extra@v1"}
	assert.Empty(t, CoreMajors(slices.Values(paths)))
}
