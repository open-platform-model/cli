package handoff

import (
	"context"
	"errors"
	"fmt"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/open-platform-model/cli/internal/cmdutil"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/workflow/render"
)

// BuildRecord is render.FromRecord. A variable so that tests need no registry.
var BuildRecord = render.FromRecord

// CheckState is what a check found.
type CheckState int

const (
	// CheckPassed: nothing is in the way.
	CheckPassed CheckState = iota
	// CheckAccepted: something is, and --force accepts it.
	CheckAccepted
	// CheckWarned: nobody can tell, and the move goes on.
	CheckWarned
	// CheckRefused: the move stops.
	CheckRefused
)

// Check is the result of one check before a move.
type Check struct {
	State CheckState
	// Text is one line, and Lines what belongs to it.
	Text  string
	Lines []string
}

// checks runs the checks of one move and remembers what stops it.
type checks struct {
	req Request
	// refused says that a check refused the move, differs that the only thing
	// it did not accept is a change by hand.
	refused, differs bool
	// code is the exit code of the first check that got no answer, 0 for none.
	code int
	// controller is what runs in the cluster.
	controller inventory.ControllerRun
	// deletes are the objects that the controller would delete.
	deletes []*unstructured.Unstructured
	// marks is whether the controller knows the keep annotation.
	marks inventory.KeepSupport
	// namespace is what the annotations of the namespace say.
	namespace inventory.NamespaceMarks
}

func (c *checks) say(state CheckState, text string, lines ...string) {
	c.req.Checked(Check{State: state, Text: text, Lines: lines})
}

func (c *checks) pass(text string)                  { c.say(CheckPassed, text) }
func (c *checks) warn(text string, lines ...string) { c.say(CheckWarned, text, lines...) }

func (c *checks) refuse(text string, lines ...string) {
	c.refused = true
	c.say(CheckRefused, text, lines...)
}

// noAnswer is a check whose request failed: it has not passed.
func (c *checks) noAnswer(code int, text string, lines ...string) {
	if c.code == 0 {
		c.code = code
	}
	c.say(CheckRefused, text, lines...)
}

// verdict is the end of all checks: nil when the move can go ahead.
func (c *checks) verdict(ctx context.Context) error {
	const nothing = "nothing was changed"
	const accept = "\nTo accept the differences, repeat the command with --force"
	switch {
	case ctx.Err() != nil:
		return errInterrupted
	case c.refused:
		return refused(errors.New(nothing))
	case c.code != 0:
		return &opmexit.ExitError{Code: c.code, Err: errors.New(nothing + ", because not every check got an answer")}
	case c.differs:
		return refused(errors.New(nothing + accept))
	}
	return nil
}

// checkToController runs the checks of a move to the controller. registers are
// the providers that the controller will register, and marks what the
// annotations of the namespace say.
func checkToController(ctx context.Context, req Request) (registers []string, marks inventory.NamespaceMarks, err error) {
	c := &checks{req: req}
	c.controllerRuns(ctx)
	c.marks = inventory.ControllerKnowsKeep(ctx, req.Client)
	rec := req.Record
	if rec.Suspended {
		c.refuse("the instance is suspended", "spec.suspend is true, and the controller applies nothing until it is false:",
			fmt.Sprintf(`  kubectl patch moduleinstance %s -n %s --type=merge -p '{"spec":{"suspend":false}}'`, rec.Name, rec.Namespace))
	}
	c.readNamespace(ctx)
	if rec.ApplyUnfinished() {
		c.refuse("the last apply did not finish", "Run 'opm instance apply' until it ends well, then move the instance")
	}
	if rec.SourceLocal {
		c.refuse("the module came from local files", "The controller reads modules from the registry only. "+
			"Publish the module, run 'opm instance apply' with the published version, then move the instance")
		return nil, c.namespace, c.verdict(ctx)
	}
	if ctx.Err() == nil {
		if result := c.build(ctx); result != nil {
			registers = c.compare(ctx, result)
			c.rights(ctx, result)
		}
	}
	return registers, c.namespace, c.verdict(ctx)
}

// readNamespace refuses a suspended namespace, whatever the version of the
// controller is: the next one would suspend the app.
func (c *checks) readNamespace(ctx context.Context) {
	rec := c.req.Record
	marks, err := inventory.GetNamespaceMarks(ctx, c.req.Client, rec.Namespace)
	c.namespace = marks
	switch {
	case ctx.Err() != nil:
	case apierrors.IsForbidden(err):
		c.warn("could not see whether the namespace is suspended, because you may not read it")
	case err != nil:
		c.noAnswer(cmdutil.ExitCodeFromK8sError(err), "could not find out whether the namespace is suspended", err.Error())
	case marks.Suspends():
		c.refuse("the namespace is suspended", marks.SuspendNotice(),
			"The controller applies nothing there until the annotation is gone. To take it off, which starts every app of the controller there again:",
			fmt.Sprintf("  kubectl annotate namespace %s %s-", rec.Namespace, opmlabels.AnnotationSuspend))
	}
}

// deletesObjects reports whether the controller deletes what the module no
// longer has, and the objects of a deleted instance, once the move is written.
func (c *checks) deletesObjects() bool {
	spec := c.req.Record.SpecPrune
	switch {
	case spec != nil && !*spec:
		return false
	case c.namespace.Protects():
		// An older controller follows spec.prune alone.
		return spec != nil && !c.marks.KnowsNamespaceMarks()
	}
	return true
}

func (c *checks) controllerRuns(ctx context.Context) {
	run, err := inventory.ReadControllerRun(ctx, c.req.Client)
	c.controller = run
	switch {
	case ctx.Err() != nil:
	case err != nil:
		c.noAnswer(cmdutil.ExitCodeFromK8sError(err), "could not find out whether a controller runs", err.Error())
	case run.Ready:
		c.pass("the controller runs")
	case run.Runs:
		c.refuse("the controller does not work", fmt.Sprintf("Deployment %s/%s has no ready pod: kubectl -n %s get pods", run.Namespace, run.Name, run.Namespace))
	case run.Unseen:
		c.warn("could not see whether a controller runs, because you may not read its Deployment")
	default:
		presence, remedy := inventory.FindController(ctx, c.req.Client)
		if presence != inventory.ControllerScaledToZero {
			remedy = "Install one: opm controller install"
		}
		c.refuse("no controller runs", remedy)
	}
}

// build builds the app as the controller will, and returns nil when that does
// not work.
func (c *checks) build(ctx context.Context) *render.Result {
	rec := c.req.Record
	c.req.Say(fmt.Sprintf("building %s %s from the ModuleInstance", rec.ModulePath, rec.ModuleVersion))
	result, err := c.req.Build(ctx)
	if err == nil {
		c.pass("the module is in the registry")
		if result.Platform.Source == platform.SourceModuleDeps {
			c.warn("the Platform of the cluster was not read, so the catalogs of the controller may be others than those compared here")
		}
		return result
	}
	if ctx.Err() != nil {
		return nil
	}
	var lines []string
	code := opmexit.ExitGeneralError
	var exit *opmexit.ExitError
	if errors.As(err, &exit) {
		code = exit.Code
	}
	// What is printed already may also quote a value.
	if exit == nil || !exit.Printed {
		lines = []string{err.Error()}
	}
	switch code {
	case opmexit.ExitNotFound:
		c.refuse("the module is not in the registry", lines...)
	case opmexit.ExitValidationError:
		c.refuse("the app cannot be built from the ModuleInstance", lines...)
	default:
		c.noAnswer(code, "the app could not be built from the ModuleInstance", lines...)
	}
	return nil
}

// checkToCLI runs the checks of a move to the CLI.
func checkToCLI(ctx context.Context, req Request) error {
	c := &checks{req: req}
	rec := req.Record
	if writer := inventory.GitWriter(rec); writer != "" {
		c.refuse(fmt.Sprintf("%s writes the ModuleInstance", writer),
			fmt.Sprintf("It would give %s back to the controller. Change spec.owner to cli in Git, or take the ModuleInstance out of it", rec.Name))
	} else {
		c.pass("nothing writes the ModuleInstance from Git")
	}
	var providers []string
	for _, e := range rec.Inventory.Entries {
		if inventory.IsRegistration(e.Group, e.Kind) {
			providers = append(providers, e.Kind+"/"+e.Name)
		}
	}
	if len(providers) > 0 {
		c.refuse("the instance registers a provider, and only the controller can do that", providers...)
	} else {
		c.pass("the instance registers no provider")
	}
	return c.verdict(ctx)
}
