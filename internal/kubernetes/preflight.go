package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/library/opm/k8s/object"
)

// preflightConcurrency bounds the dry-run requests Preflight has in flight.
const preflightConcurrency = 8

// Preflight sends every object of an apply as a server-side dry run, with the
// field manager and force of the apply, and returns the objects the API
// server refuses, so that the caller can stop before the first write. An
// object the server cannot judge alone is not returned: a custom resource
// whose CustomResourceDefinition this apply creates or changes, an object in
// a namespace this apply creates or changes (opts.NewNamespaces names one it
// creates and no rendered Namespace does), an object that does not exist yet
// and that an admission policy denies, a kind the cluster does not serve, an object a webhook
// without dry-run support guards, one the caller may not send, and any answer
// that is no verdict on the object. refused.Denied and refused.Unjudged hold
// those that a takeover has to wait for. sent is the number of objects asked about.
func Preflight(ctx context.Context, client *Client, resources []*unstructured.Unstructured, opts ApplyOptions) (refused *ApplyResult, sent int, err error) {
	sorted := append([]*unstructured.Unstructured(nil), resources...)
	SortObjects(sorted, object.Ascending)
	definitions, rest := splitClusterDefinitions(sorted)

	outcomes := make([]preflightOutcome, len(definitions))
	for i, obj := range definitions {
		outcomes[i] = preflightOne(ctx, client, obj, true)
	}

	skips := preflightSkips(definitions, outcomes, opts.NewNamespaces)

	var judged []*unstructured.Unstructured
	for _, obj := range rest {
		if skips.reason(obj) == "" {
			judged = append(judged, obj)
		}
	}
	restOutcomes := preflightAll(ctx, client, judged)
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}

	refused = &ApplyResult{bringsWebhook: bringsWebhook(resources)}
	all := append(append([]*unstructured.Unstructured(nil), definitions...), judged...)
	for i, o := range append(outcomes, restOutcomes...) {
		obj := all[i]
		if o.fatal != nil {
			return nil, 0, fmt.Errorf("checking %s/%s: %w", obj.GetKind(), obj.GetName(), o.fatal)
		}
		if o.unanswered && refused.NoVerdict(o.err) {
			output.Debug("dry run gave no verdict", "kind", obj.GetKind(), "name", obj.GetName(), "error", o.err)
			continue
		}
		if o.denied != nil {
			refused.Denied = append(refused.Denied, resourceError{
				Kind: obj.GetKind(), Name: obj.GetName(), Namespace: obj.GetNamespace(), Object: obj, Err: o.denied,
			})
		}
		if o.unjudged != nil {
			refused.Unjudged = append(refused.Unjudged, resourceError{
				Kind: obj.GetKind(), Name: obj.GetName(), Namespace: obj.GetNamespace(), Object: obj, Err: o.unjudged,
			})
		}
		if o.err != nil {
			refused.Errors = append(refused.Errors, resourceError{
				Kind: obj.GetKind(), Name: obj.GetName(), Namespace: obj.GetNamespace(), Object: obj, Err: o.err, Unanswered: o.unanswered,
			})
		}
	}
	return refused, len(all), nil
}

// preflightSkips is what the dry run of the definitions says about the rest:
// the kinds and namespaces the apply creates or changes.
func preflightSkips(definitions []*unstructured.Unstructured, outcomes []preflightOutcome, newNamespaces []string) dryRunSkips {
	skips := dryRunSkips{kinds: map[schema.GroupKind]string{}, namespaces: map[string]struct{}{}}
	for _, ns := range newNamespaces {
		skips.namespaces[ns] = struct{}{}
	}
	for i := range outcomes {
		o, obj := &outcomes[i], definitions[i]
		gvk := obj.GroupVersionKind()
		switch {
		case isCRD(gvk) && (o.absent || o.changed):
			group, _, _ := unstructured.NestedString(obj.Object, "spec", "group")        //nolint:errcheck // a malformed CRD is ignored
			kind, _, _ := unstructured.NestedString(obj.Object, "spec", "names", "kind") //nolint:errcheck // a malformed CRD is ignored
			skips.kinds[schema.GroupKind{Group: group, Kind: kind}] = obj.GetName()
		case gvk.Group == "" && gvk.Kind == "Namespace" && (o.absent || o.changed):
			// A policy may judge what is in a namespace by its labels.
			skips.namespaces[obj.GetName()] = struct{}{}
		}
	}
	return skips
}

// preflightAll asks about objs, preflightConcurrency at a time.
func preflightAll(ctx context.Context, client *Client, objs []*unstructured.Unstructured) []preflightOutcome {
	outcomes := make([]preflightOutcome, len(objs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, preflightConcurrency)
	for i, obj := range objs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			outcomes[i] = preflightOne(ctx, client, obj, false)
		}()
	}
	wg.Wait()
	return outcomes
}

// preflightOutcome is what the dry run of one object said.
type preflightOutcome struct {
	// err is the refusal, nil when the object is accepted or not judged, or,
	// with unanswered, why the cluster gave no answer.
	err        error
	unanswered bool
	// denied is why the caller may not write the object, which leaves it not
	// judged.
	denied error
	// unjudged is an answer that leaves open whether the apply of the object
	// goes through.
	unjudged error
	// fatal stops the check: the cluster cannot say where objects go.
	fatal error
	// absent and changed describe a definition, whose dependents are not
	// judged when this apply creates or changes it.
	absent, changed bool
}

// preflightOne asks the API server about obj as the apply sends it. The live
// object is read only when more than the verdict depends on it: a definition,
// a claim whose size the apply may keep, and an object whose module writes the
// keep annotation, which somebody may have set by hand.
func preflightOne(ctx context.Context, client *Client, obj *unstructured.Unstructured, definition bool) preflightOutcome {
	var live *unstructured.Unstructured
	var out preflightOutcome
	isClaim := IsDataClaim(obj.GroupVersionKind().Group, obj.GetKind())
	if definition || isClaim {
		existing, err := fetchLiveState(ctx, client, obj)
		switch {
		case err == nil:
			live = existing
		case apierrors.IsNotFound(err):
			out.absent = true
		}
	}
	if !out.absent {
		obj = asSent(ctx, client, obj, live)
	}
	if live != nil && isClaim {
		obj, _ = keepClaimSize(ctx, client, obj, live)
	}

	result, err := DryRunApply(ctx, client, obj, fieldManagerName)
	switch {
	case IsDiscoveryFailure(err):
		out.fatal = err
	case err != nil:
		if Unanswered(err) {
			out.err, out.unanswered = err, true
			break
		}
		verdict := DryRunVerdictOf(ctx, client, obj, err)
		if verdict == DryRunRefused && !mayBeCured(ctx, client, obj, live, err) {
			out.err = err
			break
		}
		out.leaveOpen(verdict, err)
		output.Debug("dry run gave no verdict", "kind", obj.GetKind(), "name", obj.GetName(), "error", err)
		// What it did not say about a definition leaves its dependents
		// unjudged.
		out.changed = true
	case live != nil && result != nil:
		out.changed = !dryRunUnchanged(live, result)
	}
	return out
}

// leaveOpen notes why an object got no verdict, for a takeover.
func (o *preflightOutcome) leaveOpen(verdict DryRunVerdict, err error) {
	switch {
	case verdict == DryRunDenied:
		o.denied = err
	case StopsTakeOver(err):
		o.unjudged = err
	}
}

// mayBeCured reports a refusal that an earlier object of the same apply can
// lift: an admission policy that denies an object that does not exist yet, for
// example for the lack of a label on its namespace or of a ConfigMap that
// comes first. A validation error stays one whatever is written before it
// (fieldError), and so does a namespace that does not exist and that the apply does not create.
func mayBeCured(ctx context.Context, client *Client, obj, live *unstructured.Unstructured, err error) bool {
	if live != nil || fieldError(err) || apierrors.IsNotFound(err) {
		return false
	}
	_, readErr := fetchLiveState(ctx, client, obj)
	return apierrors.IsNotFound(readErr)
}

// fieldError reports a validation error: a 422 with a cause that names a
// field or says what is wrong with it. An admission policy denies with 422
// too, and its causes carry a message alone.
func fieldError(err error) bool {
	var status apierrors.APIStatus
	if !errors.As(err, &status) || status.Status().Code != http.StatusUnprocessableEntity {
		return false
	}
	details := status.Status().Details
	return details != nil && slices.ContainsFunc(details.Causes, func(c metav1.StatusCause) bool {
		return c.Field != "" || c.Type != ""
	})
}

// Unanswered reports a dry run that says nothing about the object for a
// reason that the apply would meet as well: a request with no response, a
// server or webhook that fails, too many requests, or credentials that are
// not accepted. A kind that the cluster does not serve is not one.
func Unanswered(err error) bool {
	if IsKindNotServed(err) {
		return false
	}
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return true
	}
	code := int(status.Status().Code)
	return code >= http.StatusInternalServerError || code == http.StatusTooManyRequests || code == http.StatusUnauthorized
}

// probeSuffix ends the name a new task is tried under.
const probeSuffix = "-opm-check"

// ProbeCreate asks the API server, by a dry run, whether it would create the
// Job obj. The Job of its own name still exists, and an update of it is not
// judged by what acts on creation only, so it is tried under another name.
// Nothing is persisted.
func ProbeCreate(ctx context.Context, client *Client, obj *unstructured.Unstructured) error {
	probe := obj.DeepCopy()
	name := probe.GetName()
	if limit := jobNameLimit - len(probeSuffix); len(name) > limit {
		name = strings.TrimRight(name[:limit], "-.")
	}
	probe.SetName(name + probeSuffix)
	_, err := DryRunApply(ctx, client, probe, fieldManagerName)
	// The exemptions of Preflight hold here too: a right that covers the
	// Job's own name alone, and a webhook without dry-run support.
	if err == nil || Unanswered(err) || DryRunVerdictOf(ctx, client, probe, err) == DryRunRefused {
		return err
	}
	return nil
}

// jobNameLimit is the longest name of a Job, which its pods carry as a label.
const jobNameLimit = 63

// DryRunApply asks the API server what a forced server-side apply of obj by
// manager would store. Nothing is persisted.
func DryRunApply(ctx context.Context, client *Client, obj *unstructured.Unstructured, manager string) (*unstructured.Unstructured, error) {
	resources, err := client.ResourceClientFor(ctx, obj.GroupVersionKind(), obj.GetNamespace())
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return nil, fmt.Errorf("marshaling resource: %w", err)
	}
	return resources.Patch(ctx, obj.GetName(), types.ApplyPatchType, data, metav1.PatchOptions{
		FieldManager: manager,
		Force:        output.BoolPtr(true),
		DryRun:       []string{metav1.DryRunAll},
	})
}

// DryRunVerdict is what a failed dry run says about the object.
type DryRunVerdict int

const (
	// DryRunNoVerdict: the answer says nothing about what an apply would
	// meet.
	DryRunNoVerdict DryRunVerdict = iota
	// DryRunRefused: the API server refuses the object.
	DryRunRefused
	// DryRunDenied: the caller may not patch the object, so may not dry run
	// it.
	DryRunDenied
)

// DryRunVerdictOf reads the error of a dry run of obj.
func DryRunVerdictOf(ctx context.Context, client *Client, obj *unstructured.Unstructured, err error) DryRunVerdict {
	var status apierrors.APIStatus
	if !errors.As(err, &status) {
		return DryRunNoVerdict
	}
	code := int(status.Status().Code)
	switch {
	case apierrors.IsNotFound(err):
		// A missing namespace that this apply does not create refuses the
		// object; any other missing thing may come with the apply.
		if d := status.Status().Details; d != nil && d.Group == "" && d.Kind == "namespaces" {
			return DryRunRefused
		}
		return DryRunNoVerdict
	case apierrors.IsForbidden(err) && !mayPatch(ctx, client, obj):
		return DryRunDenied
	case apierrors.IsBadRequest(err) && noDryRunWebhook(err):
		return DryRunNoVerdict
	case code == http.StatusUnauthorized, code == http.StatusConflict, code == http.StatusTooManyRequests:
		return DryRunNoVerdict
	case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
		return DryRunRefused
	}
	return DryRunNoVerdict
}

// StopsTakeOver reports whether a dry run without a verdict on an object keeps
// the apply from taking anything over: the apply of that object may be refused,
// with the others changed. An object whose webhook does not support dry run
// never gets a verdict, so it does not count.
func StopsTakeOver(err error) bool { return !noDryRunWebhook(err) }

// noDryRunWebhook reports the refusal of a dry run because an admission
// webhook does not support it. The API server gives it no reason or cause of
// its own.
func noDryRunWebhook(err error) bool {
	return strings.Contains(err.Error(), "does not support dry run")
}

// mayPatch asks whether the caller may patch obj. It answers yes when it
// cannot ask, so that a refusal is never read as a missing right by default.
func mayPatch(ctx context.Context, client *Client, obj *unstructured.Unstructured) bool {
	if client.Clientset == nil {
		return true
	}
	gvr, err := client.ResourceFor(ctx, obj.GroupVersionKind())
	if err != nil {
		return true
	}
	review, err := client.Clientset.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, &authorizationv1.SelfSubjectAccessReview{
		Spec: authorizationv1.SelfSubjectAccessReviewSpec{ResourceAttributes: &authorizationv1.ResourceAttributes{
			Verb: "patch", Group: gvr.Group, Resource: gvr.Resource, Namespace: obj.GetNamespace(), Name: obj.GetName(),
		}},
	}, metav1.CreateOptions{})
	if err != nil {
		return true
	}
	return review.Status.Allowed
}
