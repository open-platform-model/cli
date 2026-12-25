package apply

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// webhookApp is a render that brings a webhook configuration, a Deployment
// and an object the webhook judges, whose writes fail while it is down.
func webhookApp(cluster *applyCluster, judged error) Request {
	object := func(apiVersion, kind, name string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": apiVersion, "kind": kind,
			"metadata": map[string]any{"name": name, "namespace": "default", "labels": map[string]any{"app.kubernetes.io/managed-by": "opm-cli"}},
		}}
	}
	cluster.dyn.PrependReactor("patch", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		switch action.GetResource().Resource {
		case "deployments":
			return true, object("apps/v1", "Deployment", "webhook"), nil
		case "validatingwebhookconfigurations":
			return true, object("admissionregistration.k8s.io/v1", "ValidatingWebhookConfiguration", "webhook"), nil
		}
		return false, nil, nil
	})
	cluster.dyn.PrependReactor("patch", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, judged
	})
	req := cluster.request(Options{})
	webhook := object("admissionregistration.k8s.io/v1", "ValidatingWebhookConfiguration", "webhook")
	webhook.SetNamespace("")
	req.Result.Resources = []*unstructured.Unstructured{webhook, object("apps/v1", "Deployment", "webhook"), renderedConfigMap("judged")}
	return req
}

// An app whose own webhook is down can still be repaired: the server error is
// no verdict, the Deployment gets through, and the object the webhook judges
// fails as before and stays on record.
func TestExecute_AnAppRepairsItsOwnWebhook(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(cliOwnedInstance("demo", "default", "judged"), renderedConfigMap("judged"))

	err := Execute(context.Background(), webhookApp(cluster, apierrors.NewInternalError(errors.New("failed calling webhook"))))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, cluster.stored(), "patch deployments webhook")
	assert.Contains(t, logBuf.String(), "ConfigMap/judged")
	entries, written := cluster.writtenInventory(t)
	require.True(t, written, logBuf.String())
	assert.ElementsMatch(t, []string{"judged", "webhook", "webhook"}, entryNames(entries))
}

// No answer at all, too many requests and refused credentials still stop it.
func TestExecute_AnAppWithAWebhookStopsWithoutAnAnswer(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, judged := range map[string]error{
		"no response":  &net.OpError{Op: "dial", Err: errors.New("refused")},
		"too many":     apierrors.NewTooManyRequests("slow down", 1),
		"unauthorized": apierrors.NewUnauthorized("token expired"),
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			cluster := newApplyCluster()

			err := Execute(context.Background(), webhookApp(cluster, judged))

			require.Error(t, err)
			assert.Contains(t, err.Error(), "nothing was written")
			assert.Empty(t, cluster.stored())
		})
	}
}
