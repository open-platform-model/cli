package kubernetes

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"syscall"

	utilnet "k8s.io/apimachinery/pkg/util/net"
)

// UnreachableError is a request that got no answer from the cluster. Every
// command says it in the same words, after the request client-go names.
type UnreachableError struct {
	// Server is the address of the API server, as the kubeconfig names it.
	Server string
	Err    error
}

func (e *UnreachableError) Error() string {
	return "cannot reach the cluster at " + e.Server + ": " + cause(e.Err)
}

// UnreachableHint is the one line a command adds when it fails because the
// cluster gave no answer.
const UnreachableHint = "Hint: check the server address in the kubeconfig, or that the cluster runs"

// cause is why no answer came, without the addresses the dialer repeats.
func cause(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno.Error()
	}
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return dns.Err
	}
	return err.Error()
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
	if err != nil && !errors.Is(err, context.Canceled) && !comparedByCallers(err) {
		return resp, &UnreachableError{Server: t.server, Err: err}
	}
	return resp, err
}

// WrappedRoundTripper lets client-go reach the transport underneath, which it
// needs to cancel requests and to upgrade connections.
func (t unreachableTransport) WrappedRoundTripper() http.RoundTripper { return t.next }

// comparedByCallers reports an error that client-go or net/http looks at by
// its value, its type or its whole message: wrapping it would take away a
// retry. It stays as it is, and is still classified as no answer.
func comparedByCallers(err error) bool {
	var recordHeader tls.RecordHeaderError
	return utilnet.IsProbableEOF(err) || errors.As(err, &recordHeader)
}
