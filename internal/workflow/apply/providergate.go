package apply

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/charmbracelet/log"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	libplatform "github.com/open-platform-model/library/opm/platform"
	"github.com/open-platform-model/library/opm/registration"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/cuemod"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
)

// errSkipProviderCheck ends the check without a verdict and without a
// failure: no controller accepts claims in this cluster, or RBAC forbids a
// read the check needs and the warning for it is already out.
var errSkipProviderCheck = errors.New("provider check skipped")

// checkProviders is the provider upgrade gate, run before the apply writes
// anything. It asks what instances could lose: a recorded claim the render no
// longer holds, a contract a rendered claim drops, and a rendered claim that
// the controller would refuse, judged with the controller's own rules. A claim
// the apply does not change takes nothing away. It refuses the apply when
// instances would lose a contract they require, and only warns when nobody
// would.
//
// It is a help and not a guard: the cluster can change before the write, and
// the controller checks every claim again. So a read that RBAC forbids warns
// and lets the apply go on. A verdict that cannot be reached (the registry,
// the login, the platform) stops the apply only when instances are at risk.
// Refused credentials are no verdict, because the user's login says nothing
// about the controller's. An apply that neither renders nor drops a claim
// reads nothing.
func checkProviders(ctx context.Context, req Request, resources []*unstructured.Unstructured, stale []k8sinventory.Entry, instanceLog *log.Logger) error {
	var claims []*unstructured.Unstructured
	for _, r := range resources {
		if gvk := r.GroupVersionKind(); gvk.Group == inventory.GroupOpmodel && gvk.Kind == inventory.KindTransformerRegistration {
			claims = append(claims, r)
		}
	}
	var dropped []string
	for _, e := range stale {
		if e.Group == inventory.GroupOpmodel && e.Kind == inventory.KindTransformerRegistration {
			dropped = append(dropped, e.Name)
		}
	}
	if (len(claims) == 0 && len(dropped) == 0) || req.Providers == nil {
		return nil
	}

	check := &providerCheck{req: req, log: instanceLog}
	err := check.load(ctx)
	for i := 0; err == nil && i < len(dropped); i++ {
		err = check.checkRemoved(ctx, dropped[i])
	}
	for i := 0; err == nil && i < len(claims); i++ {
		err = check.judge(ctx, claims[i])
	}
	if errors.Is(err, errSkipProviderCheck) {
		return nil
	}
	return err
}

// providerCheck holds what one apply reads for its claims.
type providerCheck struct {
	req Request
	log *log.Logger

	// spec is the platform the controller recorded, subscriptions its enabled
	// subscriptions and held the catalogs it took from claims.
	spec          platform.Spec
	subscriptions []string
	held          []string

	stored []storedClaim

	// recordedErr is why the recorded platform could not be read.
	recordedErr  error
	platform     *libplatform.Platform
	requirements map[string]string

	instances          []registration.Instance
	instancesListed    bool
	instancesForbidden bool
}

// storedClaim is a claim in the cluster, in the terms of the rules.
type storedClaim struct {
	registration.Claim
	// serves reports that the platform takes the claim's catalog now.
	serves bool
	// providerRef names the instance that rendered the claim.
	providerRef map[string]string
}

// load reads the recorded platform and the stored claims.
func (c *providerCheck) load(ctx context.Context) error {
	obj, err := c.req.K8sClient.ResourceClient(inventory.PlatformGVR, "").Get(ctx, inventory.PlatformSingletonName, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		output.Debug("no Platform; skipping the provider check")
		return errSkipProviderCheck
	case apierrors.IsForbidden(err):
		c.skippedForbidden("reading the Platform", "get", inventory.ResourcePlatforms)
		return errSkipProviderCheck
	case err != nil:
		return c.noVerdict(cmdutil.ExitCodeFromK8sError(err), "", fmt.Errorf("reading the Platform: %w", err))
	}
	if err := c.readPlatform(obj); err != nil {
		return err
	}

	list, err := c.req.K8sClient.ResourceClient(inventory.TransformerRegistrationGVR, "").List(ctx, metav1.ListOptions{})
	switch {
	case apierrors.IsNotFound(err):
		output.Debug("no TransformerRegistration CRD; skipping the provider check")
		return errSkipProviderCheck
	case apierrors.IsForbidden(err):
		c.skippedForbidden("listing TransformerRegistrations", "list", inventory.ResourceTransformerRegistrations)
		return errSkipProviderCheck
	case err != nil:
		return c.noVerdict(cmdutil.ExitCodeFromK8sError(err), "", fmt.Errorf("listing TransformerRegistrations: %w", err))
	}
	for i := range list.Items {
		c.stored = append(c.stored, readClaim(&list.Items[i]))
	}
	return nil
}

// readPlatform takes the recorded registry off the Platform. A status without
// one means no controller generated a platform, so none accepts claims.
func (c *providerCheck) readPlatform(obj *unstructured.Unstructured) error {
	//nolint:errcheck // a wrong-typed spec or status reads as absent, and DecodeCR refuses a spec without a type
	spec, _, _ := unstructured.NestedMap(obj.Object, "spec")
	//nolint:errcheck // as above
	status, _, _ := unstructured.NestedMap(obj.Object, "status")
	if status == nil {
		return errSkipProviderCheck
	}
	s, recorded, err := platform.DecodeCR(&platform.ClusterPlatform{
		Name: obj.GetName(), Generation: obj.GetGeneration(), Spec: spec, Status: status,
	})
	if err != nil {
		// Only the verdict needs the platform, so the claims are still read.
		c.recordedErr = err
		return nil //nolint:nilerr // kept for the verdict, which alone reads the platform
	}
	if recorded == nil || len(recorded.Entries) == 0 {
		output.Debug("the Platform records no registry; skipping the provider check")
		return errSkipProviderCheck
	}
	c.spec = platform.Spec{Name: s.Name, Type: s.Type, Entries: recorded.Entries}
	for _, e := range s.Entries {
		if e.Enable {
			c.subscriptions = append(c.subscriptions, e.Path)
		}
	}
	for path, source := range recorded.Sources {
		if source == platform.EntrySourceRegistration {
			c.held = append(c.held, path)
		}
	}
	slices.Sort(c.held)
	return nil
}

// judge decides one rendered claim: first whether it drops a contract that
// instances require, which needs no registry, then what the controller's check
// would say.
func (c *providerCheck) judge(ctx context.Context, rendered *unstructured.Unstructured) error {
	claim := readClaim(rendered).Claim
	name := claim.Name

	stored, found := c.find(name)
	if found && unchanged(stored, readClaim(rendered)) {
		return nil
	}
	if found {
		claim.Created = stored.Created
		if err := c.checkDropped(ctx, stored, claim); err != nil {
			return err
		}
	}

	verdict, unreached := c.verdict(ctx, claim)
	if unreached == nil && verdict.Accepted {
		return nil
	}

	// Only a claim the platform takes now has something to lose.
	var lost []string
	if stored.serves {
		lost = stored.Provides
	}
	loss, known, err := c.stranded(ctx, name, lost)
	if err != nil {
		return err
	}
	if unreached != nil {
		return c.withoutVerdict(name, unreached, loss, known)
	}

	said := fmt.Sprintf("TransformerRegistration %q (%s): %s", name, verdict.Reason, strings.TrimSuffix(verdict.Message, "."))
	switch {
	case !known:
		c.log.Warn(fmt.Sprintf("the controller would refuse %s. Could not check whether instances require what the platform would lose: %s; apply goes on",
			said, instancesDenied))
	case len(loss.Instances) > 0:
		return c.refuse(fmt.Sprintf("the controller would refuse %s", said),
			fmt.Sprintf("%d instance(s) would lose their provider of %s: %s",
				len(loss.Instances), strings.Join(loss.Contracts, ", "), strings.Join(loss.Instances, ", ")),
			"Use a provider version that passes the check, or remove those instances first")
	default:
		c.log.Warn(fmt.Sprintf("the controller will refuse %s. No instance loses a provider, so apply goes on", said))
	}
	return nil
}

// withoutVerdict is a claim that could not be judged. That stops the apply
// only when instances would be at risk if the controller refused it.
func (c *providerCheck) withoutVerdict(name string, unreached *noAnswer, loss registration.Loss, known bool) error {
	switch {
	case !known:
		c.log.Warn(fmt.Sprintf("could not check TransformerRegistration %q: %v. Could not check whether instances require what the platform would lose: %s; "+
			"apply goes on, and the controller checks the registration after the apply",
			name, unreached.cause, instancesDenied))
	case len(loss.Instances) > 0:
		return c.noVerdict(unreached.code, name, unreached.cause)
	default:
		c.log.Warn(fmt.Sprintf("could not check TransformerRegistration %q: %v. No instance loses a provider, so apply goes on; "+
			"the controller checks the registration after the apply", name, unreached.cause))
	}
	return nil
}

// checkRemoved refuses a render that no longer holds a recorded claim whose
// provides instances require: the claim would keep the old catalog in the
// platform beside the new software.
func (c *providerCheck) checkRemoved(ctx context.Context, name string) error {
	stored, found := c.find(name)
	if !found || !stored.serves {
		return nil
	}
	loss, known, err := c.stranded(ctx, name, stored.Provides)
	switch {
	case err != nil:
		return err
	case !known:
		c.log.Warn(fmt.Sprintf("the render no longer holds TransformerRegistration %q. Could not check whether instances require what it provides: %s; apply goes on",
			name, instancesDenied))
	case len(loss.Instances) > 0:
		return c.refuse(
			fmt.Sprintf("the render no longer holds TransformerRegistration %q, which provides %s", name, strings.Join(loss.Contracts, ", ")),
			fmt.Sprintf("%d instance(s) still require it: %s", len(loss.Instances), strings.Join(loss.Instances, ", ")),
			"Keep the registration in the provider's module, or remove those instances first")
	}
	return nil
}

// find is the stored claim of the name.
func (c *providerCheck) find(name string) (storedClaim, bool) {
	for i := range c.stored {
		if c.stored[i].Name == name {
			return c.stored[i], true
		}
	}
	return storedClaim{}, false
}

// unchanged reports that the rendered claim names what the stored one names, so
// that applying it takes nothing away, whatever the check says of it.
func unchanged(stored, rendered storedClaim) bool {
	return stored.Catalog == rendered.Catalog &&
		strings.TrimPrefix(stored.Version, "v") == strings.TrimPrefix(rendered.Version, "v") &&
		slices.Equal(slices.Sorted(slices.Values(stored.Provides)), slices.Sorted(slices.Values(rendered.Provides))) &&
		maps.Equal(stored.providerRef, rendered.providerRef)
}

// checkDropped refuses a claim that leaves out a contract of the stored one
// that instances require, as the controller does.
func (c *providerCheck) checkDropped(ctx context.Context, stored storedClaim, rendered registration.Claim) error {
	dropped := registration.Dropped(stored.Provides, rendered.Provides)
	loss, known, err := c.stranded(ctx, rendered.Name, dropped)
	switch {
	case err != nil:
		return err
	case !known:
		c.log.Warn(fmt.Sprintf("TransformerRegistration %q would stop providing %s. Could not check whether instances require it: %s; apply goes on",
			rendered.Name, strings.Join(dropped, ", "), instancesDenied))
	case len(loss.Instances) > 0:
		return c.refuse(
			fmt.Sprintf("TransformerRegistration %q would stop providing %s", rendered.Name, strings.Join(loss.Contracts, ", ")),
			fmt.Sprintf("%d instance(s) still require it: %s", len(loss.Instances), strings.Join(loss.Instances, ", ")),
			"Keep the contract in the provider's catalog, or remove those instances first")
	}
	return nil
}

// verdict is the controller's judgement of the claim, asked before it is
// stored. The claim's catalog and the platform are fetched here.
func (c *providerCheck) verdict(ctx context.Context, claim registration.Claim) (registration.Verdict, *noAnswer) {
	cat, err := c.req.Providers.Catalog(ctx, claim.Catalog, claim.Version)
	if err != nil {
		if cuemod.IsUnauthorized(err) {
			return registration.Verdict{}, refusedLogin(c.req.Providers.RegistryHost(claim.Catalog),
				fmt.Errorf("fetching catalog %s at %s", claim.Catalog, claim.Version), err)
		}
		if registration.Transient(err) {
			return registration.Verdict{}, &noAnswer{opmexit.ExitConnectivityError,
				fmt.Errorf("fetching catalog %s at %s: %w", claim.Catalog, claim.Version, err)}
		}
		return registration.AcquisitionRefusal(claim, err), nil
	}

	if c.recordedErr != nil {
		return registration.Verdict{}, &noAnswer{opmexit.ExitGeneralError, c.recordedErr}
	}
	if c.platform == nil {
		var err error
		c.platform, c.requirements, err = c.req.Providers.Platform(ctx, c.spec)
		if err != nil {
			// The refusal is met somewhere in the dependencies, so no host
			// is named.
			if cuemod.IsUnauthorized(err) {
				return registration.Verdict{}, refusedLogin("", errors.New("building the cluster's platform"), err)
			}
			code := opmexit.ExitGeneralError
			if registration.Transient(err) {
				code = opmexit.ExitConnectivityError
			}
			return registration.Verdict{}, &noAnswer{code, fmt.Errorf("building the cluster's platform: %w", err)}
		}
	}

	others := make([]registration.Claim, 0, len(c.stored))
	for i := range c.stored {
		others = append(others, c.stored[i].Claim)
	}
	verdict, err := registration.Judge(registration.Input{
		Claim:         claim,
		Catalog:       cat,
		Platform:      c.platform,
		Requirements:  c.requirements,
		Subscriptions: c.subscriptions,
		Others:        others,
		HeldCatalogs:  c.held,
	})
	if err != nil {
		return registration.Verdict{}, &noAnswer{opmexit.ExitGeneralError, err}
	}
	return verdict, nil
}

// stranded says which instances require one of the lost contracts. The
// instances are listed once, across namespaces, and only when something is
// lost. known is false when RBAC forbids the list.
func (c *providerCheck) stranded(ctx context.Context, claim string, lost []string) (loss registration.Loss, known bool, err error) {
	if len(lost) == 0 {
		return registration.Loss{}, true, nil
	}
	if !c.instancesListed {
		list, err := c.req.K8sClient.ResourceClient(inventory.ModuleInstanceGVR, "").List(ctx, metav1.ListOptions{})
		switch {
		case apierrors.IsForbidden(err):
			c.instancesForbidden = true
		case err != nil:
			return registration.Loss{}, false, c.noVerdict(cmdutil.ExitCodeFromK8sError(err), claim,
				fmt.Errorf("listing ModuleInstances: %w", err))
		default:
			for i := range list.Items {
				item := &list.Items[i]
				//nolint:errcheck // a wrong-typed field reads as no demand, as an absent one does
				requires, _, _ := unstructured.NestedStringSlice(item.Object, "status", "requiredContracts")
				name := item.GetNamespace() + "/" + item.GetName()
				if name == c.req.Result.Instance.Namespace+"/"+c.req.Result.Instance.Name {
					requires = stillRequired(requires, c.req.Result.RequiredContracts)
				}
				c.instances = append(c.instances, registration.Instance{
					Name:     name,
					Requires: requires,
				})
			}
		}
		c.instancesListed = true
	}
	if c.instancesForbidden {
		return registration.Loss{}, false, nil
	}
	return registration.Stranded(lost, c.instances), true, nil
}

// stillRequired is the recorded demand of the applied instance that its new
// render holds too. The provider's own instance loses nothing it stops
// requiring with this apply, and its new demand is not recorded yet.
func stillRequired(recorded, rendered []string) []string {
	return slices.DeleteFunc(slices.Clone(recorded), func(fqn string) bool { return !slices.Contains(rendered, fqn) })
}

// refuse is the error of a refused apply, a validation error like the other
// refusals of a render. No flag lifts it.
func (c *providerCheck) refuse(what, who, advice string) error {
	var err error
	if c.req.Options.DryRun {
		err = fmt.Errorf("dry run: a real apply would be refused: %s\n%s\n%s\n%s", what, who, advice, dryRunChangedNothing)
	} else {
		err = fmt.Errorf("apply refused: %s\n%s\nnothing was applied. %s", what, who, advice)
	}
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
}

// noVerdict stops the apply when the check cannot be made now: a person runs
// the command, so it fails instead of retrying.
func (c *providerCheck) noVerdict(code int, claim string, cause error) error {
	subject := "the TransformerRegistration"
	if claim != "" {
		subject = fmt.Sprintf("TransformerRegistration %q", claim)
	}
	ending := "nothing was applied"
	if c.req.Options.DryRun {
		ending = dryRunChangedNothing
	}
	return &opmexit.ExitError{Code: code, Err: fmt.Errorf(
		"cannot check %s before the apply: %w\n%s. Run the command again when the cause is fixed", subject, cause, ending)}
}

// noAnswer is why a claim could not be judged, with the exit code of the
// cause.
type noAnswer struct {
	code  int
	cause error
}

// refusedLogin is no verdict because the registry refused the user's
// credentials: it names the login command and exits as every refused login
// does.
func refusedLogin(host string, op, cause error) *noAnswer {
	at := ""
	if host != "" {
		at = " from " + host
	}
	return &noAnswer{opmexit.ExitPermissionDenied, fmt.Errorf(
		"registry refused the credentials (authentication or permission): %w%s: %w\n%s",
		op, at, cause, config.RegistryLoginHint(host))}
}

func (c *providerCheck) skippedForbidden(what, verb, resource string) {
	c.log.Warn(fmt.Sprintf("skipping the provider upgrade check: %s was denied by RBAC (it needs %q on %s.%s); the controller checks the registration after the apply",
		what, verb, resource, inventory.GroupOpmodel))
}

// instancesDenied names the list right the check did not have.
const instancesDenied = `listing them was denied by RBAC (it needs "list" on ` +
	inventory.ResourceModuleInstances + "." + inventory.GroupOpmodel + " in all namespaces)"

// readClaim reads a claim, stored or rendered, as the controller reads it. A
// wrong-typed or absent field reads as empty.
func readClaim(obj *unstructured.Unstructured) storedClaim {
	//nolint:errcheck // see above
	catalogPath, _, _ := unstructured.NestedString(obj.Object, "spec", "catalog")
	//nolint:errcheck // see above
	version, _, _ := unstructured.NestedString(obj.Object, "spec", "version")
	//nolint:errcheck // see above
	provides, _, _ := unstructured.NestedStringSlice(obj.Object, "spec", "provides")
	//nolint:errcheck // see above
	providerRef, _, _ := unstructured.NestedStringMap(obj.Object, "spec", "providerRef")
	//nolint:errcheck // see above
	accepted, _, _ := unstructured.NestedBool(obj.Object, "status", "accepted")
	//nolint:errcheck // see above
	active, _, _ := unstructured.NestedBool(obj.Object, "status", "active")

	out := storedClaim{providerRef: providerRef, Claim: registration.Claim{
		Name:     obj.GetName(),
		Catalog:  catalogPath,
		Version:  version,
		Provides: provides,
		Created:  obj.GetCreationTimestamp().Time,
	}}
	// A claim being deleted stays while the finalizer holds it.
	out.Released = obj.GetDeletionTimestamp() != nil && !slices.Contains(obj.GetFinalizers(), inventory.ClaimFinalizer)
	out.Active = active && !out.Released
	out.serves = accepted && out.Active
	if out.serves {
		// The build of the last acceptance, or the spec's for a claim accepted
		// before the controller recorded one.
		build := registration.Build{Catalog: catalogPath, Version: version}
		//nolint:errcheck // see above
		if recorded, ok, _ := unstructured.NestedStringMap(obj.Object, "status", "acceptedCatalog"); ok {
			build = registration.Build{Catalog: recorded["catalog"], Version: recorded["version"]}
		}
		out.Contributes = &build
	}
	return out
}
