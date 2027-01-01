package render

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/platform"
)

// revisionOf is what the list of versions holds of files.
func revisionOf(t *testing.T, files *Result) revisions.Revision {
	t.Helper()
	path, version := CanonicalModuleRef(files.Module)
	values, err := json.Marshal(files.Values)
	require.NoError(t, err)
	return revisions.Revision{ModulePath: path, ModuleVersion: version, Values: values, RenderDigest: files.RenderDigest, Catalogs: files.Platform.Pins}
}

func fromRevision(t *testing.T, files *Result, version revisions.Revision) (*Result, error) {
	t.Helper()
	return FromRevision(context.Background(), files, version, RecordOpts{
		ClusterPlatform: func(context.Context) (*platform.ClusterPlatform, string, error) {
			t.Error("the Platform of the cluster is read a second time")
			return nil, "", errors.New("read twice")
		},
		Config:    &config.GlobalConfig{ConfigPath: filepath.Join(t.TempDir(), "config.cue"), Registry: instanceDepsRegistry},
		K8sConfig: &config.ResolvedKubernetesConfig{},
	})
}

// Files that set values and nothing else give what the revision gives, and what
// else they set is missing there. --platform is not noted in a revision, so its
// platform is that of the files.
func TestFromRevision(t *testing.T) {
	flag, err := filepath.Abs(filepath.Join("..", "..", "..", "hack", "platform"))
	require.NoError(t, err)
	for name, platformFlag := range map[string]string{"pinned by the package": "", "of --platform": flag} {
		t.Run(name, func(t *testing.T) {
			files, plain := filesAndPlain(t, platformFlag)

			got, err := fromRevision(t, files, revisionOf(t, files))

			require.NoError(t, err)
			assert.Equal(t, plain.RenderDigest, got.RenderDigest)
			assert.Equal(t, plain.Resources, got.Resources)
			assert.Equal(t, files.Instance.UUID, got.Instance.UUID)
			assert.Equal(t, files.Platform.Catalogs, got.Platform.Catalogs)
			for _, obj := range got.Resources {
				assert.Equal(t, opmlabels.ManagedByCLI, obj.GetLabels()[opmlabels.ManagedBy])
			}
		})
	}
}

// Whatever the revision lacks has to be missed now, so nothing comes from the
// files in its place.
func TestFromRevision_TakesWhatTheRevisionHolds(t *testing.T) {
	files, plain := filesAndPlain(t, "")

	t.Run("the values", func(t *testing.T) {
		version := revisionOf(t, files)
		version.Values = json.RawMessage(`{"replicas":4}`)

		got, err := fromRevision(t, files, version)

		require.NoError(t, err)
		assert.NotEqual(t, plain.RenderDigest, got.RenderDigest)
		assert.EqualValues(t, 4, got.Values["replicas"])
	})
	t.Run("the version", func(t *testing.T) {
		version := revisionOf(t, files)
		version.ModuleVersion = "v0.0.999"

		_, err := fromRevision(t, files, version)

		assertExitCode(t, err, opmexit.ExitNotFound)
	})
	t.Run("the catalogs", func(t *testing.T) {
		version := revisionOf(t, files)
		version.Catalogs = []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.9.0"}}

		got, err := fromRevision(t, files, version)

		require.NoError(t, err)
		assert.Equal(t, version.Catalogs, got.Platform.Pins)
	})
	t.Run("a catalog that is gone", func(t *testing.T) {
		version := revisionOf(t, files)
		version.Catalogs = []revisions.Catalog{{Path: "opmodel.dev/catalogs/opm@v4", Version: "v4.0.999"}}

		_, err := fromRevision(t, files, version)

		assertExitCode(t, err, opmexit.ExitNotFound)
	})
}
