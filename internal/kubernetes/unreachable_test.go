package kubernetes

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// A dropped connection is retried by client-go, which finds it by the value of
// the error, so the wording of unreachable clusters leaves it alone.
func TestClient_ADroppedConnectionIsRetried(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"kind":"Namespace","apiVersion":"v1","metadata":{"name":"a"}}`)
	}))
	t.Cleanup(srv.Close)

	_, err := clientFor(t, srv.URL).Clientset.CoreV1().Namespaces().Get(context.Background(), "a", metav1.GetOptions{})

	require.NoError(t, err)
	assert.Equal(t, int32(2), requests.Load())
}

func clientFor(t *testing.T, server string) *Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubeconfig")
	require.NoError(t, os.WriteFile(path, []byte(`apiVersion: v1
kind: Config
current-context: t
clusters: [{name: t, cluster: {server: "`+server+`"}}]
contexts: [{name: t, context: {cluster: t, user: t}}]
users: [{name: t, user: {}}]
`), 0o600))
	ResetClient()
	t.Cleanup(ResetClient)
	client, err := NewClient(ClientOptions{Kubeconfig: path})
	require.NoError(t, err)
	return client
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestUnreachableTransport(t *testing.T) {
	dial := &net.OpError{Op: "dial", Err: errors.New("connection refused")}
	for _, tc := range []struct {
		name    string
		cause   error
		wrapped bool
	}{
		{"no answer", dial, true},
		{"canceled by the caller", context.Canceled, false},
		{"end of file", io.EOF, false},
		{"unexpected end of file", io.ErrUnexpectedEOF, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := unreachableTransport{server: "https://c", next: failingTransport{tc.cause}}
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://c/api", http.NoBody)

			resp, err := transport.RoundTrip(req) //nolint:bodyclose // there is no response

			require.Nil(t, resp)
			assert.ErrorIs(t, err, tc.cause, "the cause stays in the chain")
			var unreachable *UnreachableError
			assert.Equal(t, tc.wrapped, errors.As(err, &unreachable))
			if !tc.wrapped {
				assert.Equal(t, tc.cause, err)
			}
		})
	}
}
