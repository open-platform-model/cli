package kubernetes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/charmbracelet/log"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/library/opm/k8s/fieldowner"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/object"
)

// ApplyOptions configures an apply operation.
type ApplyOptions struct {
	// DryRun performs a server-side dry run without persisting changes.
	DryRun bool

	// EstablishDeadline bounds Apply's wait for the first stage's
	// CustomResourceDefinitions to report Established=True. Zero means
	// defaultEstablishTimeout from the start of the wait. ApplyOne ignores it.
	EstablishDeadline time.Time

	// BudgetStart is when the budget behind EstablishDeadline started (the
	// start of the apply), so a timeout reports the time spent against that
	// budget rather than only the wait's share. Zero means the start of the
	// wait. ApplyOne ignores it.
	BudgetStart time.Time

	// NewNamespaces names namespaces a dry run treats as created by this
	// apply although no Namespace object of it says so: the instance
	// namespace that --create-namespace would create. Apply adds every
	// Namespace of its first stage whose pre-apply read returned NotFound.
	// Ignored outside a dry run, and by ApplyOne.
	NewNamespaces []string

	// Before, when set, runs in the turn of each object, right before it is
	// applied. It is where something is removed that the apply of the object
	// needs gone, so that nothing can stop the apply in between. An error
	// keeps the object from being applied.
	Before func(ctx context.Context, obj *unstructured.Unstructured) error

	// onStored, when set, gets the wrong keep annotations of each object that
	// the API server accepted.
	onStored func([]WrongMark)
}

// stored hands on the wrong keep annotations after the apply of rendered over
// live, as the API server answered it, if somebody asked for them. module is
// rendered before the apply left something out. live is nil when it was not
// read.
func (o ApplyOptions) stored(answer, module, rendered, live *unstructured.Unstructured) {
	if o.onStored == nil || answer == nil {
		return
	}
	if live == nil {
		o.onStored(WrongMarks([]*unstructured.Unstructured{answer}))
		return
	}
	if o.DryRun {
		answer = answeredMark(answer, rendered, live)
	}
	o.onStored(append(WrongMarks([]*unstructured.Unstructured{answer}), leftOutMark(module, live)...))
}

// defaultEstablishTimeout bounds the CustomResourceDefinition wait when the
// caller sets no deadline; it matches the apply commands' --timeout default.
const defaultEstablishTimeout = 5 * time.Minute

// ApplyResult contains the outcome of an apply operation.
type ApplyResult struct {
	// Applied is the number of resources successfully applied.
	Applied int

	// Created is the number of resources that were newly created.
	Created int

	// Configured is the number of resources that were modified.
	Configured int

	// Unchanged is the number of resources that had no changes.
	Unchanged int

	// Skipped counts the objects a dry run did not send because the same
	// apply would create their CustomResourceDefinition or their namespace.
	Skipped int

	// Replaced counts the finished tasks a dry run would delete and create
	// again; they are part of Applied.
	Replaced int

	// bringsWebhook is set when the applied objects bring a service the API
	// server calls; NoVerdict reads it.
	bringsWebhook bool

	// Denied are the objects a preflight could not judge because the caller may
	// not write them; TakeOverRefused reads it.
	Denied []resourceError

	// Unjudged are the objects whose dry run gave no verdict and may be
	// refused in their turn, such as a new one that a policy denies;
	// TakeOverRefused reads it.
	Unjudged []resourceError

	// Errors contains per-resource errors (non-fatal).
	Errors []resourceError

	// Objects are the objects applied without error, in apply order: what a
	// caller records when the apply did not finish.
	Objects []*unstructured.Unstructured

	// New are the Objects that were not there before.
	New []*unstructured.Unstructured

	// WrongMarks are the applied objects whose keep annotation has a value
	// that is not allowed, as the API server answered: also a value that was
	// set by hand.
	WrongMarks []WrongMark
}

// OnlyUnanswered reports that every error is a dry run without an answer:
// none is a refusal.
func (r *ApplyResult) OnlyUnanswered() bool {
	return !slices.ContainsFunc(r.Errors, func(e resourceError) bool { return !e.Unanswered })
}

// resourceError captures an error for a specific resource.
type resourceError struct {
	// Resource identifies the resource.
	Kind      string
	Name      string
	Namespace string

	// Unanswered reports that the dry run gave no answer about the object, as
	// opposed to a refusal of it.
	Unanswered bool

	// Said reports that the reason was printed already, so that it is not
	// printed again with another remedy.
	Said bool

	// HeldBy is what programs other than kubectl own and what makes the API
	// server refuse the object.
	HeldBy []fieldowner.TakenField

	// Object is the rendered object that was refused.
	Object *unstructured.Unstructured

	// Err is the error.
	Err error
}

func (e *resourceError) Error() string {
	if e.Namespace != "" {
		return fmt.Sprintf("%s/%s in %s: %v", e.Kind, e.Name, e.Namespace, e.Err)
	}
	return fmt.Sprintf("%s/%s: %v", e.Kind, e.Name, e.Err)
}

// stageOutcome is one object a stage applied without error. absentBefore
// records that the pre-apply read returned NotFound: the apply creates it.
type stageOutcome struct {
	obj          *unstructured.Unstructured
	absentBefore bool
}

// Apply performs server-side apply for a set of rendered resources, in two
// stages. It sorts a copy of resources ascending by resource weight (stable,
// so the input order breaks ties; the caller's slice is not reordered). The
// first stage applies the CustomResourceDefinitions and Namespaces; outside a
// dry run, Apply then waits until every CustomResourceDefinition of that stage
// that applied reports Established=True, bounded by opts.EstablishDeadline,
// and returns an error without applying the second stage if the wait fails.
// The second stage applies everything else. A dry run waits for nothing, and
// does not send a custom resource whose CustomResourceDefinition the same
// apply creates, nor a namespaced object whose namespace the same apply
// creates (a Namespace of the first stage that did not exist, or one named in
// opts.NewNamespaces): the server cannot validate it yet, so it is logged as
// skipped and counted in Skipped. A resource that fails to apply is logged and
// recorded in Errors, and the remaining resources are still applied; the
// caller reports the errors. When ctx is canceled, the request in flight
// finishes, nothing further is sent, and ctx's error is returned with the
// result so far. instanceName is used for logging only.
func Apply(ctx context.Context, client *Client, resources []*unstructured.Unstructured, instanceName string, opts ApplyOptions) (*ApplyResult, error) {
	result := &ApplyResult{bringsWebhook: bringsWebhook(resources)}
	opts.onStored = func(wrong []WrongMark) { result.WrongMarks = append(result.WrongMarks, wrong...) }
	instanceLog := output.InstanceLogger(instanceName)

	sorted := append([]*unstructured.Unstructured(nil), resources...)
	SortObjects(sorted, object.Ascending)
	definitions, rest := splitClusterDefinitions(sorted)

	applied, err := applyStage(ctx, client, definitions, opts, dryRunSkips{}, result, instanceLog)
	if err != nil {
		return result, err
	}

	var skips dryRunSkips
	if opts.DryRun {
		skips = dryRunSkips{kinds: kindsOfNewCRDs(applied), namespaces: newNamespaces(applied, opts.NewNamespaces)}
	} else if err := waitEstablished(ctx, client, applied, rest, opts.EstablishDeadline, opts.BudgetStart, instanceLog); err != nil {
		return result, err
	}

	if _, err := applyStage(ctx, client, rest, opts, skips, result, instanceLog); err != nil {
		return result, err
	}
	return result, nil
}

// isCRD reports whether gvk is a CustomResourceDefinition.
func isCRD(gvk schema.GroupVersionKind) bool {
	return gvk.Group == groupAPIExtensions && gvk.Kind == kindCustomResourceDefinition
}

// splitClusterDefinitions partitions objs, keeping their order, into the
// cluster definitions and everything else. The cluster definitions are the
// protected kinds (IsProtectedKind): a CustomResourceDefinition, which its
// custom resources cannot be applied without, and a Namespace, which the
// objects in it cannot.
func splitClusterDefinitions(objs []*unstructured.Unstructured) (definitions, rest []*unstructured.Unstructured) {
	for _, obj := range objs {
		gvk := obj.GroupVersionKind()
		if IsProtectedKind(gvk.Group, gvk.Kind) {
			definitions = append(definitions, obj)
		} else {
			rest = append(rest, obj)
		}
	}
	return definitions, rest
}

// dryRunSkips is what a dry run's second stage does not send. kinds maps
// each group and kind to the name of the CustomResourceDefinition this apply
// creates for it; namespaces holds the namespaces this apply creates.
type dryRunSkips struct {
	kinds      map[schema.GroupKind]string
	namespaces map[string]struct{}
}

// reason returns the warning for an object the dry run does not send, or ""
// when it is sent. A custom resource with both reasons is reported once, for
// its CustomResourceDefinition.
func (s dryRunSkips) reason(res *unstructured.Unstructured) string {
	if crdName, ok := s.kinds[res.GroupVersionKind().GroupKind()]; ok {
		return fmt.Sprintf("skipping %s: its CustomResourceDefinition %s is created by this apply, so a dry run cannot validate it",
			describeObjects([]*unstructured.Unstructured{res}), crdName)
	}
	if ns := res.GetNamespace(); ns != "" {
		if _, ok := s.namespaces[ns]; ok {
			return fmt.Sprintf("skipping %s/%s in %s: namespace %s is created by this apply, so a dry run cannot validate it",
				res.GetKind(), res.GetName(), ns, ns)
		}
	}
	return ""
}

// applyStage applies objs in order, logging one line per object and
// recording counts and per-resource errors in result. An object skips names
// is not sent: it is logged as skipped and counted. It returns the objects
// applied without error. A failed API discovery request is not a
// per-resource error: it stops the stage and is returned, since the cluster
// cannot say where the remaining objects go.
func applyStage(ctx context.Context, client *Client, objs []*unstructured.Unstructured, opts ApplyOptions, skips dryRunSkips, result *ApplyResult, instanceLog *log.Logger) ([]stageOutcome, error) {
	var applied []stageOutcome
	for _, res := range objs {
		kind := res.GetKind()
		name := res.GetName()
		ns := res.GetNamespace()

		if err := ctx.Err(); err != nil {
			return applied, err
		}

		if reason := skips.reason(res); reason != "" {
			instanceLog.Warn(reason)
			result.Skipped++
			result.addWrongMark(res)
			continue
		}

		if opts.Before != nil {
			if err := opts.Before(ctx, res); err != nil {
				result.Errors = append(result.Errors, resourceError{Kind: kind, Name: name, Namespace: ns, Object: res, Err: err})
				continue
			}
		}

		// A request that is canceled in flight may still be applied by the
		// server, and the caller would not record it: let it finish.
		reqCtx, cancel := Detached(ctx, cancelGrace)
		status, absentBefore, notes, heldBy, err := applyInTurn(reqCtx, client, res, opts, instanceLog)
		cancel()
		for _, note := range notes {
			instanceLog.Info(fmt.Sprintf("%s/%s: %s", kind, name, note))
		}
		if IsDiscoveryFailure(err) {
			return applied, fmt.Errorf("applying %s/%s: %w", kind, name, err)
		}
		if err != nil {
			if absentBefore {
				result.addStoredTask(ctx, client, res)
			}
			result.Errors = append(result.Errors, resourceError{
				Kind:      kind,
				Name:      name,
				Namespace: ns,
				HeldBy:    heldBy,
				Object:    res,
				Err:       err,
			})
			continue
		}

		result.Applied++
		switch status {
		case output.StatusCreated:
			result.Created++
			result.New = append(result.New, res)
		case output.StatusConfigured:
			result.Configured++
		case output.StatusUnchanged:
			result.Unchanged++
		}
		if opts.DryRun {
			status = dryRunStatus(status)
		}
		result.Objects = append(result.Objects, res)
		instanceLog.Info(output.FormatResourceLine(kind, ns, name, status))
		applied = append(applied, stageOutcome{obj: res, absentBefore: absentBefore})
	}
	return applied, nil
}

// addWrongMark records the wrong keep annotation of obj, if it has one.
func (r *ApplyResult) addWrongMark(obj *unstructured.Unstructured) {
	r.WrongMarks = append(r.WrongMarks, WrongMarks([]*unstructured.Unstructured{obj})...)
}

// applyInTurn is applyOne that takes back what kubectl changed when the API
// server refuses res because of it. heldBy is what another program holds
// instead.
func applyInTurn(ctx context.Context, client *Client, res *unstructured.Unstructured, opts ApplyOptions, instanceLog *log.Logger) (status string, absentBefore bool, notes []string, heldBy []fieldowner.TakenField, err error) {
	status, absentBefore, notes, err = applyOne(ctx, client, res, opts)
	if err == nil || opts.DryRun || IsDiscoveryFailure(err) || IsKindNotServed(err) {
		return status, absentBefore, notes, nil, err
	}
	taken, heldBy, err := takeOverInTurn(ctx, client, res, err)
	lines := taken.OwnershipLines
	if err == nil {
		// The first try already changed what its notes say.
		before := notes
		status, absentBefore, notes, err = applyOne(ctx, client, res, opts)
		notes = slices.Concat(before, slices.DeleteFunc(notes, func(n string) bool { return slices.Contains(before, n) }))
		switch {
		case err == nil:
			lines = taken.TookLines
		case Unanswered(err):
			lines = taken.LostApplyLines
		}
	}
	for _, line := range lines() {
		instanceLog.Info(line)
	}
	return status, absentBefore, notes, heldBy, err
}

// addStoredTask counts obj, whose create failed, as created when it is a Job
// that the cluster holds with the identity it was sent with: the server stored
// it and the answer was lost. Without it in the record, the next apply could
// run the task again.
func (r *ApplyResult) addStoredTask(ctx context.Context, client *Client, obj *unstructured.Unstructured) {
	if !IsJob(obj) {
		return
	}
	readCtx, cancel := Detached(ctx, cancelGrace)
	defer cancel()
	live, err := fetchLiveState(readCtx, client, obj)
	if err == nil && live.GetLabels()[opmlabels.ModuleInstanceUUID] == obj.GetLabels()[opmlabels.ModuleInstanceUUID] {
		r.Created++
		r.Objects = append(r.Objects, obj)
		r.New = append(r.New, obj)
	}
}

// cancelGrace is how long the requests of one object may still run after the
// caller canceled.
const cancelGrace = 30 * time.Second

// dryRunStatus words the status of a dry run: nothing was created or changed.
func dryRunStatus(status string) string {
	switch status {
	case output.StatusCreated:
		return output.StatusWouldCreate
	case output.StatusConfigured:
		return output.StatusWouldConfigure
	default:
		return status
	}
}

// waitEstablished waits until every CustomResourceDefinition among applied
// reports Established=True, and then until API discovery serves each kind of
// rest that one of them defines, or deadline passes (zero:
// defaultEstablishTimeout from now). since is when the budget behind deadline
// started (zero: now); a timeout reports the time elapsed from it.
func waitEstablished(ctx context.Context, client *Client, applied []stageOutcome, rest []*unstructured.Unstructured, deadline, since time.Time, instanceLog *log.Logger) error {
	var crds []*unstructured.Unstructured
	for _, o := range applied {
		if isCRD(o.obj.GroupVersionKind()) {
			crds = append(crds, o.obj)
		}
	}
	if len(crds) == 0 {
		return nil
	}

	start := time.Now()
	if deadline.IsZero() {
		deadline = start.Add(defaultEstablishTimeout)
	}
	if since.IsZero() {
		since = start
	}
	instanceLog.Info(fmt.Sprintf("waiting for %d CustomResourceDefinition(s) to be established", len(crds)))

	waitCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if err := Wait(waitCtx, client, crds, CRDEstablishedPredicate, since); err != nil {
		return fmt.Errorf("waiting for CustomResourceDefinitions to be established: %w", err)
	}
	return waitServed(waitCtx, client, kindsDefinedBy(crds, rest), since)
}

// kindsDefinedBy returns, in first-use order and once each, the kinds of
// objs that one of crds defines and serves: spec.group and spec.names.kind
// match, and spec.versions lists the object's version with served true. An
// object at a version its definition does not serve is left out, so the
// apply fails on it at once instead of waiting for a kind that never comes.
func kindsDefinedBy(crds, objs []*unstructured.Unstructured) []schema.GroupVersionKind {
	defined := make(map[schema.GroupVersionKind]struct{})
	for _, crd := range crds {
		group, _, _ := unstructured.NestedString(crd.Object, "spec", "group")        //nolint:errcheck // a malformed CRD is ignored
		kind, _, _ := unstructured.NestedString(crd.Object, "spec", "names", "kind") //nolint:errcheck // a malformed CRD is ignored
		versions, _, _ := unstructured.NestedSlice(crd.Object, "spec", "versions")   //nolint:errcheck // a malformed CRD is ignored
		if group == "" || kind == "" {
			continue
		}
		for _, v := range versions {
			version, ok := v.(map[string]any)
			if !ok {
				continue
			}
			name, _ := version["name"].(string)   //nolint:errcheck // a malformed version is ignored
			served, _ := version["served"].(bool) //nolint:errcheck // a malformed version is ignored
			if name != "" && served {
				defined[schema.GroupVersionKind{Group: group, Version: name, Kind: kind}] = struct{}{}
			}
		}
	}

	var kinds []schema.GroupVersionKind
	seen := make(map[schema.GroupVersionKind]struct{})
	for _, obj := range objs {
		gvk := obj.GroupVersionKind()
		if _, ok := defined[gvk]; !ok {
			continue
		}
		if _, dup := seen[gvk]; dup {
			continue
		}
		seen[gvk] = struct{}{}
		kinds = append(kinds, gvk)
	}
	return kinds
}

// waitServed polls API discovery until it serves every kind of kinds, or ctx
// ends. The API server lists a kind in discovery shortly after its
// CustomResourceDefinition is Established, not in the same step. Only "not
// served" keeps the wait going: a discovery request that fails is returned.
// since is when the budget behind ctx's deadline started.
func waitServed(ctx context.Context, client *Client, kinds []schema.GroupVersionKind, since time.Time) error {
	ticker := time.NewTicker(WaitPollInterval)
	defer ticker.Stop()

	for _, gvk := range kinds {
		for {
			_, err := client.ResourceFor(ctx, gvk)
			if err == nil {
				break
			}
			if !IsKindNotServed(err) {
				return err
			}
			select {
			case <-ctx.Done():
				if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return ctx.Err()
				}
				return fmt.Errorf("timed out after %s waiting for API discovery to list a kind its CustomResourceDefinition serves: %w",
					time.Since(since).Round(time.Second), err)
			case <-ticker.C:
			}
		}
	}
	return nil
}

// kindsOfNewCRDs maps the group and kind served by each CustomResourceDefinition
// among applied that did not exist before the apply to that definition's name.
// A definition without spec.group or spec.names.kind is ignored.
func kindsOfNewCRDs(applied []stageOutcome) map[schema.GroupKind]string {
	kinds := make(map[schema.GroupKind]string)
	for _, o := range applied {
		if !o.absentBefore || !isCRD(o.obj.GroupVersionKind()) {
			continue
		}
		group, _, _ := unstructured.NestedString(o.obj.Object, "spec", "group")        //nolint:errcheck // a malformed CRD is ignored
		kind, _, _ := unstructured.NestedString(o.obj.Object, "spec", "names", "kind") //nolint:errcheck // a malformed CRD is ignored
		if group == "" || kind == "" {
			continue
		}
		kinds[schema.GroupKind{Group: group, Kind: kind}] = o.obj.GetName()
	}
	return kinds
}

// newNamespaces returns the namespaces a dry run treats as created by this
// apply: named, plus every core Namespace among applied that did not exist
// before the apply.
func newNamespaces(applied []stageOutcome, named []string) map[string]struct{} {
	namespaces := make(map[string]struct{}, len(named))
	for _, ns := range named {
		if ns != "" {
			namespaces[ns] = struct{}{}
		}
	}
	for _, o := range applied {
		gvk := o.obj.GroupVersionKind()
		if o.absentBefore && gvk.Group == "" && gvk.Kind == "Namespace" {
			namespaces[o.obj.GetName()] = struct{}{}
		}
	}
	return namespaces
}

// ApplyOne performs server-side apply for a single resource.
// Returns the status of the operation (created, configured, or unchanged).
func ApplyOne(ctx context.Context, client *Client, obj *unstructured.Unstructured, opts ApplyOptions) (string, error) {
	status, _, _, err := applyOne(ctx, client, obj, opts)
	return status, err
}

// applyOne is ApplyOne that also reports whether the pre-apply read returned
// NotFound, which, unlike the "created" status, no other read error implies.
func applyOne(ctx context.Context, client *Client, obj *unstructured.Unstructured, opts ApplyOptions) (status string, absentBefore bool, notes []string, err error) {
	gvr, err := client.ResourceFor(ctx, obj.GroupVersionKind())
	if err != nil {
		return "", false, nil, err
	}
	ns := obj.GetNamespace()

	// Check if resource already exists to determine status after apply.
	var existingVersion string
	var changed bool
	var current *unstructured.Unstructured
	module := obj
	existing, getErr := client.ResourceClient(gvr, ns).Get(ctx, obj.GetName(), metav1.GetOptions{})
	if getErr == nil {
		existingVersion = existing.GetResourceVersion()
		obj = guardPVCResize(ctx, client, withoutOverwrittenMark(obj, existing), existing)
		current, changed, notes, err = beforeApply(ctx, client.ResourceClient(gvr, ns), obj, existing, opts.DryRun)
		if err != nil {
			return "", false, notes, err
		}
		if current != existing {
			// Somebody may have set or taken off a mark since the first read.
			obj = guardPVCResize(ctx, client, withoutOverwrittenMark(module, current), current)
		}
	} else {
		obj = withoutUnreadMark(obj, getErr)
	}
	// If GET fails (NotFound or other), existingVersion stays empty -> "created"
	absentBefore = apierrors.IsNotFound(getErr)

	data, err := json.Marshal(obj)
	if err != nil {
		return "", absentBefore, notes, fmt.Errorf("marshaling resource: %w", err)
	}

	patchOpts := metav1.PatchOptions{
		FieldManager: fieldManagerName,
		Force:        output.BoolPtr(true),
	}

	if opts.DryRun {
		patchOpts.DryRun = []string{metav1.DryRunAll}
	}

	result, patchErr := client.ResourceClient(gvr, ns).Patch(
		ctx, obj.GetName(), types.ApplyPatchType, data, patchOpts,
	)

	if patchErr != nil {
		return "", absentBefore, notes, patchErr
	}
	opts.stored(result, module, obj, current)

	// Determine status from before/after comparison.
	if existingVersion == "" {
		return output.StatusCreated, absentBefore, notes, nil
	}
	if opts.DryRun {
		// A dry-run persists nothing, so the response carries the live
		// resourceVersion whether or not the apply would change the object.
		// Compare the response body with the live object instead.
		if result != nil && dryRunUnchanged(existing, result) {
			return output.StatusUnchanged, absentBefore, notes, nil
		}
		return output.StatusConfigured, absentBefore, notes, nil
	}
	if !changed && result != nil && result.GetResourceVersion() == existingVersion {
		return output.StatusUnchanged, absentBefore, notes, nil
	}
	return output.StatusConfigured, absentBefore, notes, nil
}

// dryRunUnchanged reports whether a server-side dry-run apply response equals
// the live object once the fields the server rewrites on every read or write
// are set aside.
func dryRunUnchanged(live, dryRun *unstructured.Unstructured) bool {
	return equality.Semantic.DeepEqual(normalizedContent(live), normalizedContent(dryRun))
}

// normalizedContent returns a copy of obj's content without the volatile fields that
// differ between a live object and its dry-run projection regardless of
// whether the apply changes anything: managedFields (timestamps and the
// applied field sets), resourceVersion, generation and status.
func normalizedContent(obj *unstructured.Unstructured) map[string]any {
	content := obj.DeepCopy().Object
	unstructured.RemoveNestedField(content, "metadata", "managedFields")
	unstructured.RemoveNestedField(content, "metadata", "resourceVersion")
	unstructured.RemoveNestedField(content, "metadata", "generation")
	unstructured.RemoveNestedField(content, "status")
	return content
}
