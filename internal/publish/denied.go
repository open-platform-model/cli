package publish

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync"

	"cuelang.org/go/mod/modconfig"
	"cuelang.org/go/mod/modregistry"

	"github.com/open-platform-model/library/opm/helper/registryhttp"

	"github.com/open-platform-model/cli/internal/cuemod"
)

// Listing is what a registry answered to a request to list a module's
// versions.
type Listing struct {
	// Refused says that it answered 403 and listed nothing.
	Refused bool
	// RateLimited says that the 403 was a rate limit, not a verdict on the
	// caller.
	RateLimited bool
	// Answer is the registry's own answer to the refused request.
	Answer string
}

// ProbeListing lists modulePath and reports a refusal. CUE's client gives a
// 403 to a listing as an empty list, and a later fetch of the module as "not
// found", so a command asks this before it says that nothing is published. It
// asks only after a lookup came back empty or a fetch failed.
func ProbeListing(ctx context.Context, registry, modulePath string) Listing {
	watch := &refusalWatch{next: registryhttp.Transport()}
	resolver, err := modconfig.NewResolver(&modconfig.Config{CUERegistry: registry, Transport: watch})
	if err != nil {
		return Listing{}
	}
	versions, err := modregistry.NewClientWithResolver(resolver).ModuleVersions(ctx, modulePath)
	if err != nil || len(versions) > 0 {
		return Listing{}
	}
	watch.mu.Lock()
	defer watch.mu.Unlock()
	return watch.seen
}

// refusalWatch notes a 403 answer, of the registry or of its token endpoint.
type refusalWatch struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen Listing
}

// answerLimit bounds the part of a refusing answer that is read and shown.
const answerLimit = 1024

func (w *refusalWatch) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := w.next.RoundTrip(req)
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		return resp, err
	}
	head, readErr := io.ReadAll(io.LimitReader(resp.Body, answerLimit))
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), resp.Body), resp.Body}
	if readErr != nil {
		head = nil
	}
	body := strings.Join(strings.Fields(string(head)), " ")

	w.mu.Lock()
	defer w.mu.Unlock()
	w.seen = Listing{
		Refused: true,
		RateLimited: resp.Header.Get("Retry-After") != "" || resp.Header.Get("X-Ratelimit-Remaining") == "0" ||
			strings.Contains(strings.ToLower(body), "rate limit"),
		Answer: strings.TrimSpace(resp.Status + " " + body),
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

// RefusesListing reports whether the registry of modulePath refuses the
// caller's credentials (401) or its access (403) when it is listed. It says
// which of several registries to log in to after a fetch was refused.
func RefusesListing(ctx context.Context, registry, modulePath string) bool {
	if ProbeListing(ctx, registry, modulePath).Refused {
		return true
	}
	resolver, err := modconfig.NewResolver(&modconfig.Config{CUERegistry: registry})
	if err != nil {
		return false
	}
	_, err = modregistry.NewClientWithResolver(resolver).ModuleVersions(ctx, modulePath)
	return err != nil && cuemod.IsUnauthorized(err)
}
