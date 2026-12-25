package inventory

import (
	"k8s.io/apimachinery/pkg/runtime/schema"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
)

// The ModuleInstance and Platform CRD coordinates. These are hardcoded rather
// than imported from opm-controller's types package — the CLI has no Go module
// dependency on opm-controller (enhancement 0006). This package is the single
// definition; other CLI packages (e.g. internal/controller) consume it from here
// instead of keeping private copies.
const (
	// GroupOpmodel is the API group for the ModuleInstance and Platform CRDs.
	GroupOpmodel = "opmodel.dev"
	// VersionV1Alpha1 is the served/storage version of both CRDs.
	VersionV1Alpha1 = "v1alpha1"

	// KindModuleInstance is the ModuleInstance CRD kind.
	KindModuleInstance = "ModuleInstance"
	// ResourceModuleInstances is the ModuleInstance CRD plural resource name.
	ResourceModuleInstances = "moduleinstances"
	// CRDNameModuleInstances is the ModuleInstance CustomResourceDefinition name.
	CRDNameModuleInstances = "moduleinstances.opmodel.dev"

	// KindPlatform is the Platform CRD kind.
	KindPlatform = "Platform"
	// ResourcePlatforms is the Platform CRD plural resource name.
	ResourcePlatforms = "platforms"
	// PlatformSingletonName is the only permitted name of the cluster-scoped
	// Platform singleton.
	PlatformSingletonName = "cluster"

	// APIVersionModuleInstance is the apiVersion string written on the CR document.
	APIVersionModuleInstance = GroupOpmodel + "/" + VersionV1Alpha1

	// CleanupFinalizer is the controller's finalizer on the ModuleInstance CR. It
	// blocks the CR's removal until the controller has pruned the instance's
	// workloads — which is what makes a controller-owned delete a CR delete
	// (enhancement 0006), and what wedges the CR if no controller is running.
	CleanupFinalizer = GroupOpmodel + "/cleanup"
)

// The TransformerRegistration CRD coordinates, hardcoded as the ones above. The
// kind is a provider module's claim that its catalog implements platform
// contracts; it is cluster-scoped.
const (
	// KindTransformerRegistration is the claim's kind.
	KindTransformerRegistration = "TransformerRegistration"
	// ResourceTransformerRegistrations is the claim's plural resource name.
	ResourceTransformerRegistrations = "transformerregistrations"
	// ClaimFinalizer is the controller's finalizer on an accepted claim. It
	// holds a deleted claim while instances still require its contracts, and
	// the claim keeps its place in the platform for as long.
	ClaimFinalizer = GroupOpmodel + "/dependents"
)

// Ownership marker values (spec.owner), matching the CRD's enum.
const (
	// OwnerCLI marks an instance the CLI manages as the direct-resource executor.
	OwnerCLI = "cli"
	// OwnerController marks an instance the controller reconciles.
	OwnerController = "controller"
)

const (
	// AnnotationSource is the render-provenance annotation. Value SourceLocal
	// signals the last apply's module bytes did not come from pure registry
	// resolution. It is a fail-closed signal consumed by the thin-editor apply
	// path, which refuses a module that resolves from local bytes; any future
	// ownership transfer reads it as a refusal, never as an authority.
	AnnotationSource = "module-instance.opmodel.dev/source"
	// SourceLocal is the AnnotationSource value stamped for local renders.
	SourceLocal = "local"
	// AnnotationSkippedContracts records the provider-fulfilled contracts
	// the last apply skipped under --skip-unprovided, as sorted,
	// deduplicated "<component>=<fqn>" pairs joined with commas. Absent when
	// the last apply skipped nothing. Information for whoever inspects the
	// instance, never an authority any gate reads.
	AnnotationSkippedContracts = "module-instance.opmodel.dev/skipped-contracts"
)

// AnnotationExpiringJobs records the Jobs of the last apply that the cluster
// deletes some time after they finish, as sorted "<namespace>/<name>" pairs
// joined with commas, so that status does not call a finished one missing.
// Absent when the last apply had none.
const AnnotationExpiringJobs = "module-instance.opmodel.dev/expiring-jobs"

// LabelInstanceUUID is the label the render stamps on every resource carrying
// the deterministic instance UUID; status.instanceUUID is extracted from it.
const LabelInstanceUUID = opmlabels.ModuleInstanceUUID

// ModuleInstanceGVR is the ModuleInstance CRD's GroupVersionResource.
var ModuleInstanceGVR = schema.GroupVersionResource{
	Group:    GroupOpmodel,
	Version:  VersionV1Alpha1,
	Resource: ResourceModuleInstances,
}

// TransformerRegistrationGVR is the TransformerRegistration CRD's
// GroupVersionResource.
var TransformerRegistrationGVR = schema.GroupVersionResource{
	Group:    GroupOpmodel,
	Version:  VersionV1Alpha1,
	Resource: ResourceTransformerRegistrations,
}

// PlatformGVR is the Platform CRD's GroupVersionResource.
var PlatformGVR = schema.GroupVersionResource{
	Group:    GroupOpmodel,
	Version:  VersionV1Alpha1,
	Resource: ResourcePlatforms,
}

// ModulePackageGVR is the ModulePackage CRD's GroupVersionResource.
var ModulePackageGVR = schema.GroupVersionResource{
	Group:    GroupOpmodel,
	Version:  VersionV1Alpha1,
	Resource: "modulepackages",
}
