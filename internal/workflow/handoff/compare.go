package handoff

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/charmbracelet/log"
	"github.com/open-platform-model/library/opm/k8s/disks"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	"github.com/open-platform-model/library/opm/k8s/ownership"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/workflow/apply"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// dataPolicyDelete is the spec.dataPolicy with which the controller deletes
// claims.
const dataPolicyDelete = "Delete"

// comparison is the running app beside what the module gives for its record.
type comparison struct {
	*checks
	// fromFiles are the fields that only the files of the instance set, by
	// object.
	fromFiles map[objectKey][]render.Field
	// marked says that one of them keeps its object from being deleted.
	marked bool
	// Lines of the output, each about one object or one field.
	files, differences, stays, rejected, unread, denied, unjudged []string
}

// compare checks the running app against result. registers are the providers
// that the controller will register.
func (c *checks) compare(ctx context.Context, result *render.Result) (registers []string) {
	registers, resources := c.registrations(ctx, result.Resources)
	rec := c.req.Record
	c.disks(ctx, result, resources)

	// A finished task that the cluster cleaned up does not run again.
	resources, _ = apply.WithoutFinishedTasks(ctx, c.req.Client, resources, rec, result.RenderDigest, log.New(io.Discard))
	d := &comparison{checks: c}
	built := d.readable(resources)
	compared := kubernetes.CompareApply(ctx, c.req.Client, built, c.marks.Known && !c.marks.Knows)
	compared = slices.DeleteFunc(compared, func(o kubernetes.Comparison) bool {
		// The controller leaves a task alone that did not change.
		return o.Live != nil && apply.TaskUnchanged(rec, o.Rendered, result.RenderDigest)
	})
	besides := d.notBuilt(ctx, result)
	if ctx.Err() != nil {
		return registers
	}
	d.findFileFields(result, compared, besides)
	for i := range compared {
		d.object(ctx, &compared[i])
	}
	for _, live := range besides {
		switch {
		case d.fromFiles[keyOfObject(live)] != nil || !controllerDeletes(rec, live):
		case c.marks.Knows && ownership.MarkedKeep(live.GetAnnotations()):
			d.stays = append(d.stays, d.named(live))
		default:
			c.deletes = append(c.deletes, live)
			d.differences = append(d.differences, d.named(live)+"  the controller would delete it")
		}
	}
	d.report()
	for _, name := range registers {
		c.pass("the controller will register the provider " + name)
	}
	return registers
}

// registrations splits the registrations off, which the CLI never applies, and
// returns the names of those that the cluster does not have.
func (c *checks) registrations(ctx context.Context, all []*unstructured.Unstructured) (missing []string, rest []*unstructured.Unstructured) {
	for _, obj := range all {
		if !inventory.IsRegistration(obj.GroupVersionKind().Group, obj.GetKind()) {
			rest = append(rest, obj)
			continue
		}
		if there, err := c.exists(ctx, obj.GetName()); err != nil || !there {
			missing = append(missing, obj.GetName())
		}
	}
	return missing, rest
}

func (c *checks) exists(ctx context.Context, registration string) (bool, error) {
	_, err := c.req.Client.Dynamic.Resource(inventory.TransformerRegistrationGVR).Get(ctx, registration, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// disks refuses an app that would start on another disk than the one that
// holds its data.
func (c *checks) disks(ctx context.Context, result *render.Result, resources []*unstructured.Unstructured) {
	err := kubernetes.CheckDisks(ctx, c.req.Client, resources, kubernetes.DiskCheck{
		Instance: c.req.Record.Name, SameRender: c.req.Record.LastApplied(result.RenderDigest),
	})
	var moves *kubernetes.DiskRefusalError
	switch {
	case err == nil || ctx.Err() != nil:
	case errors.As(err, &moves):
		c.refuse("the app would lose sight of its data", err.Error())
	default:
		c.noAnswer(cmdutil.ExitCodeFromK8sError(err), "could not read the disks of the app", err.Error())
	}
}

// readable are those of resources that could be read when the command began. A
// read that failed then is not tried again.
func (d *comparison) readable(resources []*unstructured.Unstructured) []*unstructured.Unstructured {
	return slices.DeleteFunc(slices.Clone(resources), func(obj *unstructured.Unstructured) bool {
		failed, ok := d.req.Before.unreadable[keyOfObject(obj)]
		if !ok || kubernetes.IsKindNotServed(failed.Err) {
			return false
		}
		d.failed(d.named(obj), failed.Err)
		return true
	})
}

// notBuilt are the live objects that the instance tracks and that result does
// not have.
func (d *comparison) notBuilt(ctx context.Context, result *render.Result) []*unstructured.Unstructured {
	built := map[objectKey]bool{}
	for _, obj := range result.Resources {
		built[keyOfObject(obj)] = true
	}
	some := &inventory.Record{}
	for _, e := range d.req.Record.Inventory.Entries {
		if built[keyOf(e)] {
			continue
		}
		if failed, ok := d.req.Before.unreadable[keyOf(e)]; ok {
			if !kubernetes.IsKindNotServed(failed.Err) {
				d.failed(d.name(e.Kind, e.Namespace, e.Name), failed.Err)
			}
			continue
		}
		some.Inventory.Entries = append(some.Inventory.Entries, e)
	}
	live, _, unreadable, _ := inventory.DiscoverResourcesFromInventory(ctx, d.req.Client, some) //nolint:errcheck // always nil, a failed read is reported per entry
	for _, u := range unreadable {
		d.failed(d.name(u.Entry.Kind, u.Entry.Namespace, u.Entry.Name), u.Err)
	}
	return live
}

// findFileFields finds what only the files of the instance set. A build that is
// the last apply shows that they set nothing.
func (d *comparison) findFileFields(result *render.Result, compared []kubernetes.Comparison, besides []*unstructured.Unstructured) {
	d.fromFiles = map[objectKey][]render.Field{}
	if d.req.Record.LastApplied(result.RenderDigest) {
		return
	}
	var running []*unstructured.Unstructured
	byHand := map[objectKey]bool{}
	stored := map[objectKey]*kubernetes.Comparison{}
	for i := range compared {
		if live := compared[i].Live; live != nil {
			running = append(running, live)
			stored[keyOfObject(live)] = &compared[i]
		}
	}
	for _, live := range besides {
		if !staysAnyway(live) {
			running = append(running, live)
		}
	}
	for _, live := range running {
		byHand[keyOfObject(live)] = kubernetes.MarkedByHand(live)
	}
	for _, field := range render.FileOnlyFieldsOf(running, result) {
		key := objectKey{field.Group, field.Kind, field.Namespace, field.Name}
		if field.Keeps() && byHand[key] {
			continue // the mark stays without the files
		}
		if c := stored[key]; c != nil && c.Stores(field.Path) {
			continue
		}
		d.fromFiles[key] = append(d.fromFiles[key], field)
		line := field.In(d.req.Record.Namespace)
		if field.Keeps() {
			d.marked = true
			d.files = slices.Insert(d.files, 0, line)
			continue
		}
		d.files = append(d.files, line)
	}
}

// object sorts what the comparison of one built object found.
func (d *comparison) object(ctx context.Context, o *kubernetes.Comparison) {
	name := d.named(o.Rendered)
	switch {
	case o.Err != nil:
		d.failed(name, o.Err)
		return
	case o.Refused != nil:
		d.refusal(ctx, name, o)
		return
	case o.Live == nil:
		d.differences = append(d.differences, name+"  the controller would create it")
		return
	case o.Denied:
		d.denied = append(d.denied, name)
	case o.Unjudged != nil:
		d.unjudged = append(d.unjudged, name)
	}
	files := d.fromFiles[keyOfObject(o.Live)]
	for _, change := range o.Changes {
		if !slices.ContainsFunc(files, func(f render.Field) bool { return change.Within(f.Path) }) {
			d.differences = append(d.differences, name+"  "+change.String())
		}
	}
}

// refusal sorts an object that the API server does not accept: the controller
// has an answer to some refusals.
func (d *comparison) refusal(ctx context.Context, name string, o *kubernetes.Comparison) {
	rec := d.req.Record
	identities := slices.DeleteFunc([]string{rec.InstanceUUID, rec.PreviousInstanceUUID}, func(id string) bool { return id == "" })
	task, _, err := apply.JobVerdict(ctx, d.req.Client, o.Rendered, o.Refused, identities...)
	if err != nil {
		d.failed(name, err)
		return
	}
	if task == kubernetes.ReplaceFinished {
		if d.fromFiles[keyOfObject(o.Rendered)] == nil {
			d.differences = append(d.differences, name+"  the controller would run this finished task again")
		}
		return
	}
	refusal := &kubernetes.ApplyResult{}
	refusal.AddRefusal(o.Rendered, o.Refused)
	if plan, ok := kubernetes.PlanTakeOver(ctx, d.req.Client, refusal, opmlabels.ManagedByController); ok {
		for _, taken := range plan {
			for _, line := range taken.DiffLines(true) {
				d.differences = append(d.differences, name+"  "+line)
			}
		}
		return
	}
	d.rejected = append(d.rejected, apply.RefusalLine(o.Rendered, o.Refused))
}

func (d *comparison) failed(name string, err error) {
	code := cmdutil.ExitCodeFromK8sError(err)
	if code == opmexit.ExitGeneralError && kubernetes.Unanswered(err) {
		code = unansweredCode(err)
	}
	if d.code == 0 {
		d.code = code
	}
	d.unread = append(d.unread, name+": "+err.Error())
}

// report prints one line for each thing that was compared.
func (d *comparison) report() {
	if len(d.rejected) > 0 {
		d.refuse("the cluster does not accept every object of the app", d.rejected...)
	}
	if len(d.unread) > 0 {
		d.noAnswer(d.code, "could not compare every object of the app", d.unread...)
	}
	if len(d.denied) > 0 {
		d.warn("you may not patch every object, so only the fields that the module sets were compared", d.denied...)
	}
	if len(d.unjudged) > 0 {
		d.warn("the cluster does not say what it would store, so only the fields that the module sets were compared", d.unjudged...)
	}
	if len(d.stays) > 0 {
		d.warn("the module no longer has these objects. They stay, because they are marked with "+opmlabels.AnnotationKeep+", and nobody tracks them after the move", d.stays...)
	}
	if len(d.files) > 0 {
		advice := "Make each one a setting of the module, or take it out of the files and run 'opm instance apply'."
		if d.marked {
			advice += " Then set the mark with kubectl: it stays when the instance moves."
		}
		d.refuse("the files of the instance set what the ModuleInstance does not hold, and the controller would drop it", append(d.files,
			advice,
			"If your files do not have them, the platform changed since the last apply: run 'opm instance apply' first")...)
	}
	switch {
	case len(d.differences) > 0 && d.req.Force:
		d.say(CheckAccepted, "the app differs from what the module describes, accepted with --force", d.differences...)
	case len(d.differences) > 0:
		d.differs = true
		d.say(CheckRefused, "the app differs from what the module describes", d.differences...)
	case len(d.files)+len(d.unread)+len(d.rejected) == 0:
		d.pass("the app runs as the module describes it")
	}
}

func (d *comparison) named(obj *unstructured.Unstructured) string {
	return d.name(obj.GetKind(), obj.GetNamespace(), obj.GetName())
}

// name is how the output names an object, with the namespace where it is not
// that of the instance.
func (d *comparison) name(kind, namespace, name string) string {
	if namespace == "" || namespace == d.req.Record.Namespace {
		return kind + "/" + name
	}
	return kind + "/" + namespace + "/" + name
}

// staysAnyway reports an object that no change of its module removes: a
// definition, a namespace, and a claim. A registration is the controller's.
func staysAnyway(obj *unstructured.Unstructured) bool {
	group, kind := obj.GroupVersionKind().Group, obj.GetKind()
	return kubernetes.IsProtectedKind(group, kind) || kubernetes.IsDataClaim(group, kind) || inventory.IsRegistration(group, kind)
}

// controllerDeletes reports that the controller would delete live, an object
// that rec tracks and its module does not have.
func controllerDeletes(rec *inventory.Record, live *unstructured.Unstructured) bool {
	group, kind := live.GroupVersionKind().Group, live.GetKind()
	owner := live.GetLabels()[opmlabels.ModuleInstanceUUID]
	switch {
	case rec.SpecPrune != nil && !*rec.SpecPrune, kubernetes.IsProtectedKind(group, kind):
		return false
	case owner != "" && owner != rec.InstanceUUID && owner != rec.PreviousInstanceUUID:
		return false
	case kubernetes.IsDataClaim(group, kind):
		return rec.DataPolicy == dataPolicyDelete && !disks.Released(live.GetLabels())
	}
	return true
}

// withRegistrations adds to the error of a failed move the providers that the
// controller registered during it.
func withRegistrations(ctx context.Context, req Request, registers []string, err error) error {
	var exit *opmexit.ExitError
	if len(registers) == 0 || !errors.As(err, &exit) {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), registrationWait)
	defer cancel()
	c := &checks{req: req}
	for _, name := range registers {
		if there, readErr := c.exists(ctx, name); readErr == nil && there {
			exit.Err = fmt.Errorf("%w\nThe controller registered the provider %s, and the registration stays", exit.Err, name)
		}
	}
	return err
}

// registrationWait bounds the reads of the registrations after a failed move.
const registrationWait = 10 * time.Second
