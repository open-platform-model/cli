package inventory

import (
	"context"
	"fmt"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"golang.org/x/mod/semver"
	authorizationv1 "k8s.io/api/authorization/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// crdGVR is the CustomResourceDefinition GroupVersionResource used by the
// CRD-presence and field-floor gates.
var crdGVR = schema.GroupVersionResource{
	Group:    "apiextensions.k8s.io",
	Version:  "v1",
	Resource: "customresourcedefinitions",
}

const (
	crdInstallHint  = "run 'opm controller install --crds-only'"
	rbacInstallHint = "grant the moduleinstances/status subresource or run 'opm controller install --crds-only --rbac'"
)

// GateCRDPresent verifies the ModuleInstance CRD exists. A NotFound is the
// actionable missing-CRD error; any other read error is surfaced as-is.
func GateCRDPresent(ctx context.Context, client *kubernetes.Client) error {
	_, err := readModuleInstanceCRD(ctx, client)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return fmt.Errorf("ModuleInstance CRD not found — %s", crdInstallHint)
		}
		return fmt.Errorf("checking ModuleInstance CRD: %w", err)
	}
	return nil
}

// GateCRDFieldFloor verifies the installed ModuleInstance CRD's served storage
// version schema contains spec.owner and status.inventory. This guards against
// an outdated CRD whose API server would silently prune the CLI's spec.owner
// marker or reject its status.inventory write.
func GateCRDFieldFloor(ctx context.Context, client *kubernetes.Client) error {
	_, err := ReadCRDFieldFloor(ctx, client)
	return err
}

// CRDFields says which of the fields beyond the floor the installed
// ModuleInstance CRD has. An apply leaves out the ones it lacks.
type CRDFields struct {
	RequiredContracts    bool // status.requiredContracts
	PreviousInstanceUUID bool // status.previousInstanceUUID
	// Tasks is status.tasks. Unlike the others it is false for a CRD that
	// cannot be checked: a write of a field the schema lacks fails.
	Tasks bool
	// Revisions is status.revisions. It is true for a CRD that cannot be
	// checked: the answer to a write says whether the list was kept.
	Revisions bool
}

// ReadCRDFieldFloor is GateCRDFieldFloor that also reports, from the same
// read, whether the CRD has status.requiredContracts. That field is not part
// of the floor: an apply to a CRD without it leaves it out.
func ReadCRDFieldFloor(ctx context.Context, client *kubernetes.Client) (recordsContracts bool, err error) {
	fields, err := ReadCRDFields(ctx, client)
	return fields.RequiredContracts, err
}

// ReadCRDFields checks the field floor of the installed ModuleInstance CRD and
// reports the further fields its schema has. A CRD that cannot be checked
// reads as having them.
func ReadCRDFields(ctx context.Context, client *kubernetes.Client) (CRDFields, error) {
	crd, err := readModuleInstanceCRD(ctx, client)
	if err != nil {
		return CRDFields{}, fmt.Errorf("reading ModuleInstance CRD: %w", err)
	}
	if crd == nil {
		return CRDFields{RequiredContracts: true, PreviousInstanceUUID: true, Revisions: true}, nil
	}
	if err := CheckCRDFieldFloor(crd); err != nil {
		return CRDFields{}, err
	}
	var fields CRDFields
	if fields.RequiredContracts, err = ModuleInstanceCRDHasField(crd, "status", "requiredContracts"); err != nil {
		return CRDFields{}, err
	}
	if fields.PreviousInstanceUUID, err = ModuleInstanceCRDHasField(crd, "status", "previousInstanceUUID"); err != nil {
		return CRDFields{}, err
	}
	if fields.Tasks, err = ModuleInstanceCRDHasField(crd, "status", "tasks"); err != nil {
		return CRDFields{}, err
	}
	fields.Revisions, err = ModuleInstanceCRDHasField(crd, "status", "revisions")
	return fields, err
}

// CRDFieldFloor names the fields the CLI requires of the ModuleInstance
// CRD's storage version before it applies an instance.
const CRDFieldFloor = "spec.owner and status.inventory"

// CheckCRDFieldFloor checks a ModuleInstance CRD object, live or rendered,
// against the field floor: its storage version's schema must carry
// spec.owner and status.inventory.
func CheckCRDFieldFloor(crd *unstructured.Unstructured) error {
	root, err := servedStorageSchema(crd)
	if err != nil {
		return err
	}

	if !hasSchemaProperty(root, "spec", "owner") || !hasSchemaProperty(root, "status", "inventory") {
		return fmt.Errorf("ModuleInstance CRD is missing required fields — %s", crdInstallHint)
	}
	return nil
}

// GateControllerVersionCeiling reads the cluster-scoped Platform singleton and
// refuses when the controller's advertised MAJOR.MINOR is newer than the CLI's.
// Patch, prerelease and build metadata are ignored: the CLI and the controller
// share a minor line and release patches and prerelease counters
// independently, so only a minor or major step on the controller side signals a
// skew the CLI may not be able to drive. Absent Platform or absent
// status.controllerVersion means a solo cluster (or a pre-A6 controller) and the
// gate is skipped. A dev-build CLI or an RBAC-denied Platform read degrades to
// skip-with-warning so a namespace-scoped user can still apply.
func GateControllerVersionCeiling(ctx context.Context, client *kubernetes.Client, cliVersion string) error {
	normalizedCLI := ensureVPrefix(cliVersion)
	if cliVersion == "" || cliVersion == "dev" || !semver.IsValid(normalizedCLI) {
		output.Warn("skipping controller-version ceiling check: CLI version is not a released semver", "version", cliVersion)
		return nil
	}

	plat, err := client.Dynamic.Resource(PlatformGVR).Get(ctx, PlatformSingletonName, metav1.GetOptions{})
	if err != nil {
		switch {
		case apierrors.IsNotFound(err):
			output.Debug("no Platform singleton; skipping controller-version ceiling (solo cluster)")
			return nil
		case apierrors.IsForbidden(err):
			output.Warn("skipping controller-version ceiling check: reading the Platform was denied by RBAC")
			return nil
		default:
			return fmt.Errorf("reading Platform for controller-version ceiling: %w", err)
		}
	}

	//nolint:errcheck // best-effort read; wrong-typed status.controllerVersion treated as absent
	ctrlVersion, ok, _ := unstructured.NestedString(plat.Object, "status", "controllerVersion")
	if !ok || ctrlVersion == "" {
		output.Debug("Platform has no status.controllerVersion; skipping controller-version ceiling")
		return nil
	}

	normalizedCtrl := ensureVPrefix(ctrlVersion)
	if !semver.IsValid(normalizedCtrl) {
		output.Warn("skipping controller-version ceiling check: controllerVersion is not valid semver", "controllerVersion", ctrlVersion)
		return nil
	}

	if semver.Compare(semver.MajorMinor(normalizedCtrl), semver.MajorMinor(normalizedCLI)) > 0 {
		return fmt.Errorf(
			"your CLI (%s) is older than the cluster controller (%s) — upgrade the CLI before applying against this cluster",
			cliVersion, ctrlVersion,
		)
	}
	return nil
}

// KeepMarkSince is the first controller version that keeps an object with the
// keep annotation.
const KeepMarkSince = "1.7.0"

// KeepSupport is what the Platform says about the controller and the keep
// annotation. Known is false when its version could not be read.
type KeepSupport struct {
	Known   bool
	Knows   bool
	Version string
	// Unread reports that a controller applies the objects and that its version
	// was not asked for, because it deletes none of them.
	Unread bool
}

// ControllerKnowsKeep compares the version of the running controller with
// KeepMarkSince, by MAJOR.MINOR. A Platform that is absent, cannot be read or
// reports no version says nothing about the controller.
func ControllerKnowsKeep(ctx context.Context, client *kubernetes.Client) KeepSupport {
	plat, err := client.Dynamic.Resource(PlatformGVR).Get(ctx, PlatformSingletonName, metav1.GetOptions{})
	if err != nil {
		output.Debug("cannot read which controller runs", "error", err)
		return KeepSupport{}
	}
	//nolint:errcheck // best-effort read; wrong-typed status.controllerVersion treated as absent
	version, _, _ := unstructured.NestedString(plat.Object, "status", "controllerVersion")
	if !semver.IsValid(ensureVPrefix(version)) {
		return KeepSupport{}
	}
	knows := semver.Compare(semver.MajorMinor(ensureVPrefix(version)), semver.MajorMinor(ensureVPrefix(KeepMarkSince))) >= 0
	return KeepSupport{Known: true, Knows: knows, Version: version}
}

// NamespaceMarksSince is the first controller version that follows the
// annotations of a namespace.
const NamespaceMarksSince = "1.8.0"

// KnowsNamespaceMarks reports whether the controller follows the annotations of
// a namespace. A version that is not known says no.
func (s KeepSupport) KnowsNamespaceMarks() bool {
	return s.Known && semver.Compare(semver.MajorMinor(ensureVPrefix(s.Version)), semver.MajorMinor(ensureVPrefix(NamespaceMarksSince))) >= 0
}

// UnknownMark says that the controller deletes marked objects.
func (s KeepSupport) UnknownMark() string {
	return fmt.Sprintf("The controller in this cluster (%s) does not know the mark %s and deletes marked objects too.", s.Version, opmlabels.AnnotationKeep)
}

// DescribeWrongMark names the object of m, its value and the allowed ones, and
// says what happens to the object.
func (s KeepSupport) DescribeWrongMark(m kubernetes.WrongMark) string {
	object := m.Kind + "/" + m.Name
	if m.Namespace != "" {
		object = m.Kind + "/" + m.Namespace + "/" + m.Name
	}
	if m.InModule {
		fate := "The mark set by hand stays"
		if !s.Known || s.Unread {
			fate = fmt.Sprintf("A controller from %s on leaves the mark set by hand, an older one writes this value over it", KeepMarkSince)
			if m.Kind == kindJob {
				fate += ". A Job that is replaced has this value"
			}
		} else if m.Kind == kindJob {
			fate += ", unless the Job is replaced"
		}
		return fmt.Sprintf(`%s: the annotation %s has the value %q in the module; allowed are "true" and "false". %s`, object, opmlabels.AnnotationKeep, m.Value, fate)
	}
	fate := "The object is kept until it is corrected"
	switch {
	case !s.Known:
		fate = fmt.Sprintf("A controller from %s on keeps the object until it is corrected, an older one deletes it", KeepMarkSince)
	case !s.Knows:
		fate = fmt.Sprintf("The controller in this cluster (%s) does not know the annotation and deletes the object all the same", s.Version)
	}
	return fmt.Sprintf(`%s: the annotation %s has the value %q; allowed are "true" and "false". %s`, object, opmlabels.AnnotationKeep, m.Value, fate)
}

// KeepSupportOf is who deletes the objects of rec, and whether that knows the
// keep annotation: the CLI does, and where nothing is deleted a mark holds as
// well. It reads the Platform for an instance that the controller prunes.
func KeepSupportOf(ctx context.Context, client *kubernetes.Client, rec *Record) KeepSupport {
	byController := rec != nil && ResolveOwnership(rec) == ModeControllerOwned
	if !byController || !rec.MayPrune() {
		return KeepSupport{Known: true, Knows: true, Unread: byController}
	}
	return ControllerKnowsKeep(ctx, client)
}

// GateStatusRBAC issues a SelfSubjectAccessReview for patching
// moduleinstances/status in the target namespace. It runs in CLI-executor mode
// only and aborts before any resource is applied when access is denied, so
// resources are never deployed without a recordable inventory.
func GateStatusRBAC(ctx context.Context, client *kubernetes.Client, namespace string) error {
	ssar := &authorizationv1.SelfSubjectAccessReview{
		Spec: authorizationv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				Namespace:   namespace,
				Verb:        "patch",
				Group:       GroupOpmodel,
				Resource:    ResourceModuleInstances,
				Subresource: "status",
			},
		},
	}

	resp, err := client.Clientset.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, ssar, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("checking access to patch moduleinstances/status: %w", err)
	}

	if !resp.Status.Allowed {
		reason := resp.Status.Reason
		if reason == "" {
			reason = "access denied"
		}
		return fmt.Errorf(
			"cannot record inventory: patching moduleinstances/status is denied in namespace %q (%s) — %s",
			namespace, reason, rbacInstallHint,
		)
	}
	return nil
}

// servedStorageSchema returns the openAPIV3Schema of the CRD's storage version
// (falling back to the first served version).
func servedStorageSchema(crd *unstructured.Unstructured) (map[string]any, error) {
	//nolint:errcheck // best-effort read; a wrong-typed versions field is handled as "no versions"
	versions, ok, _ := unstructured.NestedSlice(crd.Object, "spec", "versions")
	if !ok || len(versions) == 0 {
		return nil, fmt.Errorf("ModuleInstance CRD has no versions")
	}

	var chosen map[string]any
	for _, v := range versions {
		vm, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if storage, _, _ := unstructured.NestedBool(vm, "storage"); storage { //nolint:errcheck // best-effort; missing → false
			chosen = vm
			break
		}
		if served, _, _ := unstructured.NestedBool(vm, "served"); served && chosen == nil { //nolint:errcheck // best-effort; missing → false
			chosen = vm
		}
	}
	if chosen == nil {
		return nil, fmt.Errorf("ModuleInstance CRD has no served or storage version")
	}

	//nolint:errcheck // best-effort read; a missing schema is reported below
	root, ok, _ := unstructured.NestedMap(chosen, "schema", "openAPIV3Schema")
	if !ok {
		return nil, fmt.Errorf("ModuleInstance CRD storage version has no schema")
	}
	return root, nil
}

// ModuleInstanceCRDHasField reports whether the storage version of a
// ModuleInstance CRD object (the first served one when none is marked) has
// <parent>.<child> in its schema, for example spec.dataPolicy. It is the one
// reading of the CRD schema: CheckCRDFieldFloor asks it the same way, so two
// callers cannot disagree about which version counts. A CRD with no version
// or no schema is an error, not "no such field".
func ModuleInstanceCRDHasField(crd *unstructured.Unstructured, parent, child string) (bool, error) {
	root, err := servedStorageSchema(crd)
	if err != nil {
		return false, err
	}
	return hasSchemaProperty(root, parent, child), nil
}

// hasSchemaProperty reports whether openAPIV3Schema.properties.<parent>.properties.<child>
// exists as an object.
func hasSchemaProperty(root map[string]any, parent, child string) bool {
	_, ok, _ := unstructured.NestedMap(root, "properties", parent, "properties", child) //nolint:errcheck // best-effort; wrong-typed → not present
	return ok
}

func ensureVPrefix(v string) string {
	if v == "" || v[0] == 'v' {
		return v
	}
	return "v" + v
}
