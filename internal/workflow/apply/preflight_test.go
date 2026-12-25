package apply

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// A refusal of the dry run stops the apply before anything is written.
func TestExecute_ARefusedObjectStopsBeforeTheFirstWrite(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := newApplyCluster(renderedConfigMap("bad"))
	cluster.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if action.(k8stesting.PatchAction).GetName() == "bad" {
			return true, nil, apierrors.NewForbidden(configMapGR, "bad", assert.AnError)
		}
		return false, nil, nil
	})

	err := Execute(context.Background(), cluster.request(Options{}, "one", "bad", "two"))

	requireExitCode(t, err, opmexit.ExitGeneralError)
	assert.Contains(t, err.Error(), "apply stopped before any change")
	assert.Contains(t, logBuf.String(), "ConfigMap/bad")
	assert.Empty(t, cluster.stored(), "nothing was written, the record included")
}

func migrationJob(image string, status []any) *unstructured.Unstructured {
	j := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]any{"name": "migrate", "namespace": "default", "labels": map[string]any{
			"app.kubernetes.io/managed-by": "opm-cli", "module-instance.opmodel.dev/uuid": "uuid-1",
		}},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"image": image}}},
	}}
	if status != nil {
		j.Object["status"] = map[string]any{"conditions": status}
	}
	return j
}

// jobCluster holds the live Job and refuses, as the API server does, an apply
// that changes its pod template while it exists.
func jobCluster(t *testing.T, live *unstructured.Unstructured) *applyCluster {
	t.Helper()
	cluster := newApplyCluster(cliOwnedInstance("demo", "default"), live)
	jobs := schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	cluster.dyn.PrependReactor("patch", "jobs", func(action k8stesting.Action) (bool, runtime.Object, error) {
		// An apply under another name creates, and so is accepted.
		name := action.(k8stesting.PatchAction).GetName()
		if _, err := cluster.dyn.Tracker().Get(jobs, "default", "migrate"); err == nil && name == "migrate" {
			return true, nil, apierrors.NewInvalid(schema.GroupKind{Group: "batch", Kind: "Job"}, "migrate", field.ErrorList{
				field.Invalid(field.NewPath("spec", "template"), "x", "field is immutable"),
			})
		}
		return true, migrationJob("v2", nil), nil
	})
	return cluster
}

func jobRequest(cluster *applyCluster, opts Options) Request {
	req := cluster.request(opts)
	req.Result.Resources = []*unstructured.Unstructured{migrationJob("v2", nil)}
	return req
}

var finishedConditions = []any{map[string]any{"type": "Complete", "status": "True"}}

func TestExecute_AFinishedTaskThatChangedIsReplaced(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))

	require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second})))

	assert.Equal(t, []string{"jobs/migrate"}, cluster.deletes())
	assert.Contains(t, cluster.stored(), "patch jobs migrate")
	assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "replaced", ReplacedReason), logBuf.String())
}

func TestExecute_DryRunSaysItWouldReplace(t *testing.T) {
	withReleasedCLIVersion(t)
	logBuf := captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))

	require.NoError(t, Execute(context.Background(), jobRequest(cluster, Options{DryRun: true})))

	assert.Empty(t, cluster.deletes())
	assert.NotEmpty(t, logLine(logBuf.String(), "Job/default/migrate", "would replace"), logBuf.String())
	assert.Contains(t, logBuf.String(), "1 resources would be applied, 1 of them as a replaced task")
}

func TestExecute_ARunningTaskThatChangedIsNeverTouched(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, dryRun := range map[string]bool{"apply": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			logBuf := captureLog(t)
			cluster := jobCluster(t, migrationJob("v1", nil))

			err := Execute(context.Background(), jobRequest(cluster, Options{DryRun: dryRun}))

			requireExitCode(t, err, opmexit.ExitGeneralError)
			assert.Contains(t, logBuf.String(), "the task still runs")
			assert.Contains(t, logBuf.String(), "kubectl delete job migrate -n default")
			assert.NotContains(t, logBuf.String(), "cannot be changed on an existing object", "one remedy, not two")
			assert.Empty(t, cluster.deletes())
			assert.Empty(t, cluster.stored())
		})
	}
}

func TestSelectorChanges(t *testing.T) {
	workload := func(labels map[string]any) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"selector": map[string]any{"matchLabels": labels}}}}
	}
	assert.Equal(t, "added team=shop", selectorChanges(workload(map[string]any{"a": "b"}), workload(map[string]any{"a": "b", "team": "shop"})))
	assert.Empty(t, selectorChanges(workload(map[string]any{"a": "b"}), workload(map[string]any{"a": "b"})))
}
