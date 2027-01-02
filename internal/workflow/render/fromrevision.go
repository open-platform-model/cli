package render

import (
	"context"
	"fmt"

	utiljson "k8s.io/apimachinery/pkg/util/json"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
)

// FromRevision builds what version holds of the instance of files, as the CLI
// applies it. It uses the catalogs that version notes, or the platform of files
// when it notes none, and asks no cluster. Of opts it reads K8sConfig, Config
// and SkipUnprovided.
func FromRevision(ctx context.Context, files *Result, version revisions.Revision, opts RecordOpts) (*Result, error) {
	// Never nil: without values the build would take those of the record.
	values := map[string]any{}
	if len(version.Values) > 0 {
		if err := utiljson.Unmarshal(version.Values, &values); err != nil || values == nil {
			return nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("the values of %s cannot be read", files.Instance.Name)}
		}
	}
	build := RecordOpts{
		Record: &inventory.Record{
			Name: files.Instance.Name, Namespace: files.Instance.Namespace,
			ModulePath: version.ModulePath, ModuleVersion: version.ModuleVersion, SpecValues: values,
		},
		Values: values, Catalogs: version.Catalogs, SkipUnprovided: opts.SkipUnprovided, K8sConfig: opts.K8sConfig, Config: opts.Config,
		sameAs: files,
	}
	if len(version.Catalogs) > 0 {
		deps, err := platform.RevisionDeps(version.Catalogs)
		if err != nil {
			return nil, &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
		}
		// The user has read about a platform already, so this one is not named.
		found, err := findPlatform(ctx, opts.Config, platform.ResolveOptions{Deps: deps, DepsKind: platform.DepsRevision})
		if err != nil {
			return nil, err
		}
		build.sameAs = &Result{Platform: found}
	}
	return FromRecord(ctx, build)
}
