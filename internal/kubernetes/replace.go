package kubernetes

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
)

// Replaceable says what may happen to a live one-time task whose change the
// API server refuses because of a fixed field.
type Replaceable int

const (
	// ReplaceNever: not a batch/v1 Job this instance may delete.
	ReplaceNever Replaceable = iota
	// ReplaceRunning: the instance's Job has not finished, is suspended or
	// shows no clear state, so it is not touched.
	ReplaceRunning
	// ReplaceFinished: the instance's Job has finished and may be replaced.
	ReplaceFinished
)

// IsJob reports whether obj is a batch/v1 Job.
func IsJob(obj *unstructured.Unstructured) bool {
	gvk := obj.GroupVersionKind()
	return gvk.Group == "batch" && gvk.Version == "v1" && gvk.Kind == "Job"
}

// JudgeReplacement reads the live Job of rendered and says whether the
// instance, known by identities (the current one first), may replace it. An
// object that any instance has taken in with the adopt annotation is never
// deleted, and neither is one that is not the instance's own. The keep
// annotation does not hold a finished task: it holds nothing but its log.
func JudgeReplacement(ctx context.Context, client *Client, rendered *unstructured.Unstructured, identities ...string) (Replaceable, *unstructured.Unstructured, error) {
	if !IsJob(rendered) {
		return ReplaceNever, nil, nil
	}
	live, err := fetchLiveState(ctx, client, rendered)
	switch {
	case apierrors.IsNotFound(err):
		return ReplaceNever, nil, nil
	case err != nil:
		return ReplaceNever, nil, err
	}
	if live.GetAnnotations()[opmlabels.AnnotationAdopt] != "" || live.GetDeletionTimestamp() != nil || len(live.GetOwnerReferences()) > 0 {
		return ReplaceNever, live, nil
	}
	judged := live.DeepCopy()
	owner := ""
	if len(identities) > 0 {
		owner = identities[0]
		for _, also := range identities[1:] {
			AsOwnedBy(judged, also, owner)
		}
	}
	verdict := ownership.CanDelete(ownership.DeleteInput{
		Object:       ownership.Object{Group: "batch", Kind: "Job", Namespace: live.GetNamespace(), Name: live.GetName()},
		Live:         judged,
		InstanceUUID: owner,
	})
	switch {
	case !verdict.Owned():
		return ReplaceNever, live, nil
	case !finished(live):
		return ReplaceRunning, live, nil
	}
	return ReplaceFinished, live, nil
}

// JobFinished reports whether obj is a Job that is complete or failed for good,
// so that nothing applies it again.
func JobFinished(obj *unstructured.Unstructured) bool {
	return IsJob(obj) && finished(obj)
}

// finished reports a Job that is complete or failed for good. A suspended Job
// is not finished.
func finished(job *unstructured.Unstructured) bool {
	if suspended, _, _ := unstructured.NestedBool(job.Object, "spec", "suspend"); suspended { //nolint:errcheck // a wrong type reads as not suspended
		return false
	}
	conditions, _, _ := unstructured.NestedSlice(job.Object, "status", "conditions") //nolint:errcheck // none reads as unfinished
	for _, c := range conditions {
		condition, ok := c.(map[string]any)
		if ok && (condition["type"] == "Complete" || condition["type"] == "Failed") && condition["status"] == "True" {
			return true
		}
	}
	return false
}

// DeleteForReplace deletes the finished Job live, exactly as it was read, with
// its pods, and returns when it is gone or timeout passed. A Job that changed
// since the read is not deleted.
func DeleteForReplace(ctx context.Context, client *Client, live *unstructured.Unstructured, timeout time.Duration) error {
	resources, err := client.ResourceClientFor(ctx, live.GroupVersionKind(), live.GetNamespace())
	if err != nil {
		return err
	}
	uid, version := live.GetUID(), live.GetResourceVersion()
	preconditions := &metav1.Preconditions{}
	if uid != "" {
		preconditions.UID = &uid
	}
	if version != "" {
		preconditions.ResourceVersion = &version
	}
	propagation := metav1.DeletePropagationForeground
	err = resources.Delete(ctx, live.GetName(), metav1.DeleteOptions{PropagationPolicy: &propagation, Preconditions: preconditions})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("deleting the finished Job: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(WaitPollInterval)
	defer ticker.Stop()
	for {
		current, err := resources.Get(waitCtx, live.GetName(), metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			return nil
		case err == nil && uid != "" && current.GetUID() != uid:
			return fmt.Errorf("another Job %s was created while the old one was deleted", live.GetName())
		}
		select {
		case <-waitCtx.Done():
			return fmt.Errorf("the deleted Job %s is still there: %w", live.GetName(), waitCtx.Err())
		case <-ticker.C:
		}
	}
}
