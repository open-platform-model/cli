package publish

import (
	"context"
	"net/http"
	"sync/atomic"

	"cuelang.org/go/mod/modconfig"
	"cuelang.org/go/mod/modregistry"

	"github.com/open-platform-model/library/opm/helper/registryhttp"

	"github.com/open-platform-model/cli/internal/cuemod"
)

// ListingRefused reports whether the registry refuses (403) to list the
// versions of modulePath. CUE's client gives such an answer as an empty list,
// and a later fetch of the module as "not found", so a command asks this
// before it says that nothing is published. It asks only after a lookup came
// back empty or a fetch failed.
func ListingRefused(ctx context.Context, registry, modulePath string) bool {
	watch := &refusalWatch{next: registryhttp.Transport()}
	resolver, err := modconfig.NewResolver(&modconfig.Config{CUERegistry: registry, Transport: watch})
	if err != nil {
		return false
	}
	versions, err := modregistry.NewClientWithResolver(resolver).ModuleVersions(ctx, modulePath)
	return err == nil && len(versions) == 0 && watch.refused.Load()
}

// refusalWatch notes a 403 answer, of the registry or of its token endpoint.
type refusalWatch struct {
	next    http.RoundTripper
	refused atomic.Bool
}

func (w *refusalWatch) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := w.next.RoundTrip(req)
	if resp != nil && resp.StatusCode == http.StatusForbidden {
		w.refused.Store(true)
	}
	return resp, err
}

// ReadFailure names a failed registry read: a refused credential is a
// *RegistryError marked Unauthorized (exit 4), anything else a
// *ConnectivityError (exit 3), since nothing was judged.
func ReadFailure(op, host string, err error) error {
	if cuemod.IsUnauthorized(err) {
		return &RegistryError{Op: op, Unauthorized: true, Host: host, Err: err}
	}
	return &ConnectivityError{Op: op, Err: err}
}
