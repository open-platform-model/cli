// Package kubernetes provides Kubernetes cluster operations for OPM modules.
// It handles server-side apply, label-based resource discovery, and deletion.
package kubernetes

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// ClientOptions configures Kubernetes client creation.
// All fields must be pre-resolved by the caller (via config.ResolveKubernetes).
// No further precedence resolution is performed inside the client.
type ClientOptions struct {
	// Kubeconfig is the pre-resolved path to the kubeconfig file.
	// Empty string means use the default discovery (KUBECONFIG env / ~/.kube/config / in-cluster).
	Kubeconfig string

	// Context is the pre-resolved Kubernetes context name.
	// Empty string means use the current-context from kubeconfig.
	Context string

	// APIWarnings controls how K8s API warnings are handled.
	// Valid values: "warn", "debug", "suppress". Default: "warn"
	APIWarnings string
}

// Client wraps Kubernetes API clients for OPM operations.
type Client struct {
	// Dynamic is used for server-side apply and resource operations.
	Dynamic dynamic.Interface

	// Clientset is used for discovery and API group listing.
	Clientset kubernetes.Interface

	// RestConfig is the underlying REST configuration.
	RestConfig *rest.Config

	// Resources resolves the resource that serves a kind. NewClient sets the
	// resolver backed by the cluster's API discovery; ResourceFor fails on a
	// Client without one.
	Resources ResourceResolver
}

// cachedClient stores the singleton client for reuse within a command.
var (
	cachedClient *Client
	clientMu     sync.Mutex
)

// NewClient creates a Kubernetes client with the given options.
// The client is cached for reuse within the same command invocation.
func NewClient(opts ClientOptions) (*Client, error) {
	clientMu.Lock()
	defer clientMu.Unlock()

	if cachedClient != nil {
		return cachedClient, nil
	}

	restConfig, err := buildRestConfig(opts)
	if err != nil {
		// The cause stays in the chain (same text as oerrors.Wrap) so a
		// caller can tell a missing or empty kubeconfig from a broken one.
		return nil, fmt.Errorf("building kubernetes config: %w",
			fmt.Errorf("%w: %w", err, oerrors.ErrConnectivity))
	}

	// Set custom warning handler based on config
	warningLevel := opts.APIWarnings
	if warningLevel == "" {
		warningLevel = "warn" // default
	}
	restConfig.WarningHandler = &opmWarningHandler{level: warningLevel, logger: outputWarningLogger{}}

	server := restConfig.Host
	restConfig.Wrap(func(next http.RoundTripper) http.RoundTripper {
		return unreachableTransport{server: server, next: next}
	})

	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("creating dynamic client: %w",
			oerrors.Wrap(oerrors.ErrConnectivity, err.Error()))
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("creating clientset: %w",
			oerrors.Wrap(oerrors.ErrConnectivity, err.Error()))
	}

	cachedClient = &Client{
		Dynamic:    dynamicClient,
		Clientset:  clientset,
		RestConfig: restConfig,
		Resources:  NewDiscoveryResolver(clientset.Discovery()),
	}

	return cachedClient, nil
}

// EnsureNamespace checks if a namespace exists and creates it if missing.
// Returns true if the namespace was created, false if it already existed.
// When dryRun is true, the namespace is not actually created.
func (c *Client) EnsureNamespace(ctx context.Context, name string, dryRun bool) (bool, error) {
	_, err := c.Clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return false, nil // already exists
	}

	if !apierrors.IsNotFound(err) {
		return false, fmt.Errorf("checking namespace %q: %w", name, err)
	}

	if dryRun {
		return true, nil
	}

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
	}
	_, err = c.Clientset.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		// Handle race condition: another process may have created it
		if apierrors.IsAlreadyExists(err) {
			return false, nil
		}
		return false, fmt.Errorf("creating namespace %q: %w", name, err)
	}

	return true, nil
}

// ResetClient clears the cached client. Used for testing.
func ResetClient() {
	clientMu.Lock()
	defer clientMu.Unlock()
	cachedClient = nil
}

// buildRestConfig builds a REST config from pre-resolved options.
// Kubeconfig and Context must already be resolved by the caller (via config.ResolveKubernetes).
// When Kubeconfig is empty, client-go's default discovery applies: the KUBECONFIG
// env var, then ~/.kube/config, then the in-cluster service account.
func buildRestConfig(opts ClientOptions) (*rest.Config, error) {
	var loadingRules *clientcmd.ClientConfigLoadingRules
	if opts.Kubeconfig != "" {
		loadingRules = &clientcmd.ClientConfigLoadingRules{
			ExplicitPath: opts.Kubeconfig,
		}
	} else {
		// Default discovery: KUBECONFIG env var or ~/.kube/config; the deferred
		// client config below falls back to in-cluster config when neither yields one.
		loadingRules = clientcmd.NewDefaultClientConfigLoadingRules()
	}

	overrides := &clientcmd.ConfigOverrides{}
	if opts.Context != "" {
		overrides.CurrentContext = opts.Context
	}

	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		overrides,
	)

	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, err
	}

	// client-go defaults to QPS=5/Burst=10. Read-heavy commands issue one GET
	// per inventory entry, so that token bucket — not the API server — sets the
	// command's latency: `instance list -A` over 176 entries took 33s, almost
	// exactly the (176-10)/5 the limiter permits. A negative QPS disables the
	// client-side limiter (see rest.RESTClientForConfigAndClient, which only
	// installs one when qps > 0), which is what kubectl does: servers have
	// enforced API Priority and Fairness since 1.29, so client-side throttling
	// is redundant back pressure. Real back pressure comes from the bounded
	// worker pools at the call sites, which cap concurrent in-flight requests.
	//
	// Only defaults are overridden — an explicit QPS/Burst from the kubeconfig
	// or a caller-supplied rest.Config still wins.
	if restConfig.QPS == 0 {
		restConfig.QPS = -1
	}
	if restConfig.Burst == 0 {
		restConfig.Burst = -1
	}

	return restConfig, nil
}
