package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	"github.com/open-platform-model/library/opm/registration"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// claimDependentsRemain is the condition reason of a deletion the controller
// holds because instances use the provider.
const claimDependentsRemain = "DependentsRemain"

// ProviderUse is what deleting a provider instance would take from others.
type ProviderUse struct {
	// Claims are the TransformerRegistrations that name the instance as
	// their provider; none for an instance that is no provider.
	Claims []*unstructured.Unstructured
	// Users are the other instances, as <namespace>/<name>, that require a
	// contract one of the claims provides while the platform may serve it.
	Users []string
	// Unchecked says why the answer may be incomplete; empty when every
	// claim and every instance was read.
	Unchecked string
	// Unknown says that the registration of the instance's name could not be
	// read and nothing records one, so it is not known whether the instance
	// is a provider at all.
	Unknown string
}

// recordsRegistration reports whether rec lists a registration of that name.
func recordsRegistration(rec *inventory.Record, name string) bool {
	return slices.ContainsFunc(rec.Inventory.Entries, func(e k8sinventory.Entry) bool {
		return inventory.IsRegistration(e.Group, e.Kind) && e.Name == name
	})
}

// CheckProviderUse reads the claims of the instance and who requires what they
// provide. The claims are the ones rec records and the one of the instance's
// conventional name, which an instance the CLI applies does not record. A read
// that RBAC denies leaves the answer incomplete, except for a claim that an
// instance the CLI applies records, which it could not delete either. That and
// any other failed read is returned, so that nothing is deleted on a guess.
func CheckProviderUse(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) (ProviderUse, error) {
	var use ProviderUse
	provided, err := readClaims(ctx, client, rec, &use)
	if err != nil || len(provided) == 0 {
		return use, err
	}

	instances, unchecked, err := otherInstances(ctx, client, rec)
	if err != nil {
		return ProviderUse{}, err
	}
	if unchecked != "" {
		use.Unchecked = unchecked
	}
	use.Users = registration.Stranded(provided, instances).Instances
	return use, nil
}

// readClaims adds the instance's claims to use and returns what the serving
// ones provide.
func readClaims(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, use *ProviderUse) ([]string, error) {
	conventional := rec.Namespace + "." + rec.Name
	names := []string{conventional}
	controllerOwned := inventory.ResolveOwnership(rec) == inventory.ModeControllerOwned
	// The controller records everything it applies: its written inventory
	// without a registration says that the instance holds none.
	noProvider := controllerOwned && rec.Inventory.Revision > 0
	for _, e := range rec.Inventory.Entries {
		if inventory.IsRegistration(e.Group, e.Kind) {
			noProvider = false
			if e.Name != conventional {
				names = append(names, e.Name)
			}
		}
	}

	var provided []string
	for _, name := range names {
		claim, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
			continue
		case apierrors.IsForbidden(err) && (controllerOwned || !recordsRegistration(rec, name)):
			// Most users may not read this cluster-scoped kind.
			denied := fmt.Sprintf("reading TransformerRegistration %q was denied by RBAC", name)
			switch {
			case recordsRegistration(rec, name):
				use.Unchecked = denied
			case !noProvider:
				use.Unknown = denied
			}
			continue
		case err != nil:
			return nil, fmt.Errorf("checking whether other instances use this one as a provider: reading TransformerRegistration %q: %w", name, err)
		}
		if !providedBy(claim, rec) {
			continue
		}
		use.Claims = append(use.Claims, claim)
		if serving(claim) {
			provides, _, _ := unstructured.NestedStringSlice(claim.Object, "spec", "provides") //nolint:errcheck // a wrong-typed field provides nothing
			provided = append(provided, provides...)
		}
	}
	return provided, nil
}

// providedBy reports whether claim names rec as its provider.
func providedBy(claim *unstructured.Unstructured, rec *inventory.Record) bool {
	name, _, _ := unstructured.NestedString(claim.Object, "spec", "providerRef", "name")    //nolint:errcheck // a wrong-typed field names nobody
	ns, _, _ := unstructured.NestedString(claim.Object, "spec", "providerRef", "namespace") //nolint:errcheck // a wrong-typed field names nobody
	return name == rec.Name && ns == rec.Namespace
}

// serving reports whether instances may render against the claim: the
// controller accepts it, and it is active or held. A claim that was accepted
// once and is refused now can keep the finalizer and serves nobody.
func serving(claim *unstructured.Unstructured) bool {
	accepted, _, _ := unstructured.NestedBool(claim.Object, "status", "accepted") //nolint:errcheck // a wrong-typed field reads as not accepted
	if !accepted {
		return false
	}
	active, _, _ := unstructured.NestedBool(claim.Object, "status", "active") //nolint:errcheck // a wrong-typed field reads as not active
	return active || slices.Contains(claim.GetFinalizers(), inventory.ClaimFinalizer)
}

// otherInstances lists every instance but rec with what it requires, leaving
// out the ones that are being deleted: they use nothing any more. One that is
// a provider itself and whose own delete is held still runs, so it counts. A
// caller
// who may not list them in all namespaces gets the ones of rec's namespace,
// and the reason the list is incomplete.
func otherInstances(ctx context.Context, client *kubernetes.Client, rec *inventory.Record) ([]registration.Instance, string, error) {
	unchecked := ""
	list, err := client.ResourceClient(inventory.ModuleInstanceGVR, "").List(ctx, metav1.ListOptions{})
	if apierrors.IsForbidden(err) {
		unchecked = fmt.Sprintf("you may not list instances in all namespaces, so only namespace %q was checked", rec.Namespace)
		list, err = client.ResourceClient(inventory.ModuleInstanceGVR, rec.Namespace).List(ctx, metav1.ListOptions{})
		if apierrors.IsForbidden(err) {
			return nil, "you may not list instances, so none was checked", nil
		}
	}
	if err != nil {
		return nil, "", fmt.Errorf("checking whether other instances use this one as a provider: listing instances: %w", err)
	}

	var instances []registration.Instance
	for i := range list.Items {
		mi := &list.Items[i]
		if mi.GetName() == rec.Name && mi.GetNamespace() == rec.Namespace || leaving(mi) {
			continue
		}
		requires, _, _ := unstructured.NestedStringSlice(mi.Object, "status", "requiredContracts") //nolint:errcheck // a wrong-typed field requires nothing
		instances = append(instances, registration.Instance{Name: mi.GetNamespace() + "/" + mi.GetName(), Requires: used(mi, requires)})
	}
	return instances, unchecked, nil
}

// used is what mi requires and uses. A contract the CLI applied the instance
// without, because nothing provided it, is required and not used. On an
// instance the controller applies, which skips nothing, every requirement
// counts.
func used(mi *unstructured.Unstructured, requires []string) []string {
	owner, _, _ := unstructured.NestedString(mi.Object, "spec", "owner") //nolint:errcheck // a wrong-typed owner is not the CLI
	skipped := mi.GetAnnotations()[inventory.AnnotationSkippedContracts]
	if owner != inventory.OwnerCLI || skipped == "" {
		return requires
	}
	pairs := strings.Split(skipped, ",")
	return slices.DeleteFunc(requires, func(contract string) bool {
		return slices.ContainsFunc(pairs, func(pair string) bool {
			_, fqn, ok := strings.Cut(pair, "=")
			return ok && fqn == contract
		})
	})
}

// leaving reports whether the delete of mi has begun: it is being deleted, and
// the controller does not hold it for its own users.
func leaving(mi *unstructured.Unstructured) bool {
	return mi.GetDeletionTimestamp() != nil && readyReason(mi) != claimDependentsRemain
}

// readyReason is the reason of the Ready condition, "" when there is none.
func readyReason(obj *unstructured.Unstructured) string {
	conditions, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions") //nolint:errcheck // a wrong-typed field holds no condition
	for _, c := range conditions {
		if cond, ok := c.(map[string]any); ok && cond["type"] == "Ready" {
			reason, _ := cond["reason"].(string) //nolint:errcheck // a wrong-typed reason reads as none
			return reason
		}
	}
	return ""
}

// UsersAppearedError says that instances started to use a provider after its
// delete was judged, and before its registration was deleted.
type UsersAppearedError struct {
	Users []string
}

func (e *UsersAppearedError) Error() string {
	return fmt.Sprintf("%d instance(s) started to use this provider: %s", len(e.Users), strings.Join(e.Users, ", "))
}

// usersNow reads the instances again and returns the users of the serving
// claims.
func usersNow(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, claims []*unstructured.Unstructured) ([]string, error) {
	var provided []string
	for _, claim := range claims {
		if serving(claim) {
			provides, _, _ := unstructured.NestedStringSlice(claim.Object, "spec", "provides") //nolint:errcheck // a wrong-typed field provides nothing
			provided = append(provided, provides...)
		}
	}
	if len(provided) == 0 {
		return nil, nil
	}
	instances, _, err := otherInstances(ctx, client, rec)
	if err != nil {
		return nil, err
	}
	return registration.Stranded(provided, instances).Instances, nil
}

// LeftClaim is a claim a delete did not remove, and why.
type LeftClaim struct {
	Name string
	// Err is the refusal of a delete or a patch RBAC denied.
	Err error
	// NotOwned is the delete verdict's reason for a claim that is not the
	// instance's.
	NotOwned string
	// Marked says that the keep annotation holds the claim.
	Marked bool
	// Users are instances that use the provider, found when the finalizer was
	// about to be removed.
	Users []string
	// Unchecked says that not every instance could be read then.
	Unchecked bool
}

// JudgeClaim is why the delete of rec leaves claim alone, or nil when it
// deletes claim. It sends no request.
func JudgeClaim(rec *inventory.Record, claim *unstructured.Unstructured) *LeftClaim {
	verdict := kubernetes.JudgeLive(claim, rec.InstanceUUID, rec.PreviousInstanceUUID)
	switch {
	case verdict.Proceed():
		return nil
	case verdict.Skip == ownership.SkipMarkedKeep:
		return &LeftClaim{Name: claim.GetName(), Marked: true}
	default:
		return &LeftClaim{Name: claim.GetName(), NotOwned: verdict.Message}
	}
}

// ReleaseClaims deletes the claims of a provider instance the CLI applies, so
// that nothing stays of the registration and the instance can be installed
// again. Without force it reads the users again before the first delete and
// returns a *UsersAppearedError, having deleted nothing, when there is one.
// Each claim is read again and judged by the delete verdict first: somebody may
// have marked it while the question waited. The controller's
// finalizer, which holds a claim while instances use it, is removed with force,
// or when a read of the instances made at that moment is complete and finds
// no user. It returns the names it removed and the claims that stay.
//
// A delete or a patch that RBAC denies on a claim the record does not list
// only leaves the claim. Every other failure is returned: the caller then
// deletes nothing else and keeps the record.
func ReleaseClaims(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, claims []*unstructured.Unstructured, force bool) (removed []string, left []LeftClaim, err error) {
	if !force {
		users, err := usersNow(ctx, client, rec, claims)
		if err != nil {
			return nil, nil, err
		}
		if len(users) > 0 {
			return nil, nil, &UsersAppearedError{Users: users}
		}
	}
	for _, claim := range claims {
		name := claim.GetName()
		claim, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			removed = append(removed, name)
			continue
		}
		if err != nil {
			return removed, left, fmt.Errorf("reading TransformerRegistration %q again: %w", name, err)
		}
		if stays := JudgeClaim(rec, claim); stays != nil {
			left = append(left, *stays)
			continue
		}
		stays, err := releaseClaim(ctx, client, rec, claim, force)
		switch {
		case apierrors.IsForbidden(err) && !recordsRegistration(rec, name):
			left = append(left, LeftClaim{Name: name, Err: err})
		case err != nil:
			return removed, left, fmt.Errorf("removing TransformerRegistration %q: %w", name, err)
		case stays != nil:
			left = append(left, *stays)
		default:
			removed = append(removed, name)
		}
	}
	return removed, left, nil
}

// releaseClaim deletes one claim and, when it may, its finalizer. It returns
// why the claim is still there, or nil when it is gone.
func releaseClaim(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, claim *unstructured.Unstructured, force bool) (*LeftClaim, error) {
	name := claim.GetName()
	if err := inventory.DeleteClaim(ctx, client, name); err != nil {
		return nil, err
	}
	stays := &LeftClaim{Name: name}
	release := force
	if !force {
		// Read again: an instance may have started to use the provider since
		// the delete was judged.
		instances, unchecked, err := otherInstances(ctx, client, rec)
		if err != nil {
			return nil, err
		}
		provides, _, _ := unstructured.NestedStringSlice(claim.Object, "spec", "provides") //nolint:errcheck // a wrong-typed field provides nothing
		if serving(claim) {
			stays.Users = registration.Stranded(provides, instances).Instances
		}
		stays.Unchecked = unchecked != ""
		release = !stays.Unchecked && len(stays.Users) == 0
	}
	if release {
		if err := inventory.ReleaseClaim(ctx, client, claim); err != nil {
			return nil, err
		}
	}
	_, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return stays, nil
}

// HeldMessage is why the controller holds the deletion of a provider instance:
// the message of the DependentsRemain condition of the instance or of one of
// its claims; empty when neither says so.
func HeldMessage(ctx context.Context, client *kubernetes.Client, rec *inventory.Record, claims []*unstructured.Unstructured) string {
	if current, err := inventory.GetRecord(ctx, client, rec.Name, rec.Namespace); err == nil && current != nil {
		if ready := current.ReadyCondition(); ready != nil && ready.Reason == claimDependentsRemain {
			return ready.Message
		}
	}
	for _, claim := range claims {
		live, err := client.ResourceClient(inventory.TransformerRegistrationGVR, "").Get(ctx, claim.GetName(), metav1.GetOptions{})
		if err != nil {
			continue
		}
		conditions, _, _ := unstructured.NestedSlice(live.Object, "status", "conditions") //nolint:errcheck // no conditions says nothing
		for _, c := range conditions {
			if m, ok := c.(map[string]any); ok && m["reason"] == claimDependentsRemain {
				message, _ := m["message"].(string) //nolint:errcheck // a wrong-typed message reads as empty
				return message
			}
		}
	}
	return ""
}
