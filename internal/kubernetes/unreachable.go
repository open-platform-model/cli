package kubernetes

import (
	"context"
	"errors"
	"net/http"
)

// UnreachableError is a request that got no answer from the cluster. Every
// command says it in the same words, after the request client-go names.
type UnreachableError struct {
	// Server is the address of the API server, as the kubeconfig names it.
	Server string
	Err    error
}

func (e *UnreachableError) Error() string {
	return "cannot reach the cluster at " + e.Server + ": " + e.Err.Error()
}

// Unwrap returns the cause.
func (e *UnreachableError) Unwrap() error { return e.Err }

// Timeout and Temporary make the error a net.Error, so that it is classified
// as no answer from the cluster.
func (e *UnreachableError) Timeout() bool {
	var t interface{ Timeout() bool }
	return errors.As(e.Err, &t) && t.Timeout()
}

// Temporary is false: the CLI does not retry an unreachable cluster.
func (e *UnreachableError) Temporary() bool { return false }

// unreachableTransport words a round trip that got no answer.
type unreachableTransport struct {
	server string
	next   http.RoundTripper
}

func (t unreachableTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil && !errors.Is(err, context.Canceled) {
		return resp, &UnreachableError{Server: t.server, Err: err}
	}
	return resp, err
}

// WrappedRoundTripper lets client-go reach the transport underneath, which it
// needs to cancel requests and to upgrade connections.
func (t unreachableTransport) WrappedRoundTripper() http.RoundTripper { return t.next }
