package apply

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stesting "k8s.io/client-go/testing"

	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// taskAndConfig is a render of the changed migration task and a ConfigMap.
func taskAndConfig(cluster *applyCluster, opts Options) Request {
	req := jobRequest(cluster, opts)
	req.Result.Resources = append(req.Result.Resources, renderedConfigMap("conf"))
	return req
}

func (c *applyCluster) answerConfigMap(dryRun bool, err error) {
	c.dyn.PrependReactor("patch", "configmaps", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if isDryRun(action) == dryRun {
			return true, nil, err
		}
		return false, nil, nil
	})
}

// A dry run that gets no answer proves nothing about the apply, so nothing is
// removed or written on the strength of it.
func TestExecute_NoAnswerToADryRunStopsBeforeTheFirstWrite(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"webhook fails": {apierrors.NewInternalError(errors.New("failed calling webhook")), opmexit.ExitGeneralError},
		"too many":      {apierrors.NewTooManyRequests("slow down", 1), opmexit.ExitGeneralError},
		"unavailable":   {apierrors.NewServiceUnavailable("down"), opmexit.ExitConnectivityError},
		"network":       {&net.OpError{Op: "dial", Err: errors.New("refused")}, opmexit.ExitConnectivityError},
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			cluster := jobCluster(t, migrationJob("v1", finishedConditions))
			cluster.answerConfigMap(true, tc.err)

			err := Execute(context.Background(), taskAndConfig(cluster, Options{Timeout: time.Second}))

			requireExitCode(t, err, tc.code)
			assert.Contains(t, err.Error(), "nothing was written")
			assert.Contains(t, err.Error(), "try again")
			assert.Empty(t, cluster.deletes())
			assert.Empty(t, cluster.stored())
		})
	}
}

// The task was replaced and another object then failed: the record of the
// unfinished apply holds the new digest, so the next apply leaves the Job.
func TestExecute_AReplacedTaskIsRecordedWhenTheApplyFails(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))
	recordingTasks(t, cluster, migrationJob("v1", nil))
	cluster.answerConfigMap(false, apierrors.NewInternalError(errors.New("failed calling webhook")))

	require.Error(t, Execute(context.Background(), taskAndConfig(cluster, Options{Timeout: time.Second})))

	tasks := writtenTasks(t, cluster)
	require.Len(t, tasks, 1)
	assert.Equal(t, taskDigest(migrationJob("v2", nil)), tasks[0].(map[string]any)["digest"])
}

// The Job was stored but the answer was lost: it was created by this apply
// all the same.
func TestExecute_ATaskCreatedWithoutAnAnswerIsRecorded(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))
	recordingTasks(t, cluster, migrationJob("v1", nil))
	jobs := schema.GroupVersionResource{Group: "batch", Version: "v1", Resource: "jobs"}
	cluster.dyn.PrependReactor("patch", "jobs", func(action k8stesting.Action) (bool, runtime.Object, error) {
		patch := action.(k8stesting.PatchAction)
		if isDryRun(action) || patch.GetName() != "migrate" {
			return false, nil, nil
		}
		stored := &unstructured.Unstructured{}
		require.NoError(t, json.Unmarshal(patch.GetPatch(), &stored.Object))
		require.NoError(t, cluster.dyn.Tracker().Create(jobs, stored, "default"))
		return true, nil, apierrors.NewTimeoutError("no answer", 1)
	})

	require.Error(t, Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second})))

	tasks := writtenTasks(t, cluster)
	require.Len(t, tasks, 1)
	assert.Equal(t, taskDigest(migrationJob("v2", nil)), tasks[0].(map[string]any)["digest"])
}

// A policy that acts on creation can refuse the new Job: that is asked before
// the old one is deleted.
func TestExecute_TheTaskStaysWhenTheNewOneWouldBeRefused(t *testing.T) {
	withReleasedCLIVersion(t)
	for name, tc := range map[string]struct {
		err  error
		code int
	}{
		"denied":    {apierrors.NewForbidden(schema.GroupResource{Group: "batch", Resource: "jobs"}, "x", errors.New("image not allowed")), opmexit.ExitGeneralError},
		"no answer": {apierrors.NewServiceUnavailable("webhook"), opmexit.ExitConnectivityError},
	} {
		t.Run(name, func(t *testing.T) {
			captureLog(t)
			cluster := jobCluster(t, migrationJob("v1", finishedConditions))
			cluster.dyn.PrependReactor("patch", "jobs", func(action k8stesting.Action) (bool, runtime.Object, error) {
				if strings.HasSuffix(action.(k8stesting.PatchAction).GetName(), "-opm-check") {
					return true, nil, tc.err
				}
				return false, nil, nil
			})

			err := Execute(context.Background(), jobRequest(cluster, Options{Timeout: time.Second}))

			requireExitCode(t, err, tc.code)
			assert.Empty(t, cluster.deletes())
			assert.Empty(t, cluster.stored())
		})
	}
}

// The old Job goes only when its own turn to be applied has come.
func TestExecute_TheTaskIsDeletedRightBeforeItIsCreated(t *testing.T) {
	withReleasedCLIVersion(t)
	captureLog(t)
	cluster := jobCluster(t, migrationJob("v1", finishedConditions))

	require.NoError(t, Execute(context.Background(), taskAndConfig(cluster, Options{Timeout: time.Second})))

	var writes []string
	for _, a := range cluster.dyn.Actions() {
		switch action := a.(type) {
		case k8stesting.DeleteAction:
			writes = append(writes, "delete "+action.GetName())
		case k8stesting.PatchAction:
			if !isDryRun(a) && a.GetResource().Resource != "moduleinstances" {
				writes = append(writes, "apply "+action.GetName())
			}
		}
	}
	at := slices.Index(writes, "delete migrate")
	require.GreaterOrEqual(t, at, 0, writes)
	assert.Equal(t, []string{"apply conf", "delete migrate", "apply migrate"}, writes)
}
