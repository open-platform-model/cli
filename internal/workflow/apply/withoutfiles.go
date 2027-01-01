package apply

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/charmbracelet/log"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/findings"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// ControllerBuild is files with the objects that the controller applies for it:
// those that build gives, which builds the module and the values alone. dropped
// names the fields and objects that only files has, and is empty when there are
// none. When build fails, the log warns with consequence, and the result is
// files. The error is an interrupt.
func ControllerBuild(ctx context.Context, files *workflowrender.Result, build func(context.Context) (*workflowrender.Result, error),
	consequence string, instanceLog *log.Logger,
) (result *workflowrender.Result, dropped string, err error) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop) // a second signal kills the command
	built, err := build(ctx)
	if ctx.Err() != nil {
		return nil, "", &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: errors.New("interrupted; nothing was changed")}
	}
	if err != nil {
		warning := "could not build the instance from its module and values alone, as the controller does: " + consequence
		// What is printed already may also quote a value.
		if exit := (*opmexit.ExitError)(nil); !errors.As(err, &exit) || !exit.Printed {
			warning = findings.Wrap(warning, err).Error()
		}
		instanceLog.Warn(warning)
		return files, "", nil
	}
	controllers := *files
	controllers.Resources, controllers.RenderDigest = built.Resources, built.RenderDigest
	return &controllers, droppedText(files, built), nil
}

// droppedText names what only files has, one line for each field or object.
func droppedText(files, built *workflowrender.Result) string {
	all := workflowrender.FileOnlyFields(files, built)
	if len(all) == 0 {
		return ""
	}
	objects := 0
	lines := make([]string, 1, len(all)+2)
	for _, field := range all {
		if field.Path == "" {
			objects++
		}
		lines = append(lines, "  "+field.In(files.Instance.Namespace))
	}
	var counts []string
	for _, c := range []struct {
		n    int
		what string
	}{{len(all) - objects, "field"}, {objects, "object"}} {
		switch c.n {
		case 0:
		case 1:
			counts = append(counts, "1 "+c.what)
		default:
			counts = append(counts, fmt.Sprintf("%d %ss", c.n, c.what))
		}
	}
	lines[0] = fmt.Sprintf("the controller will not apply %s that only the files of %s set:", strings.Join(counts, " and "), files.Instance.Name)
	lines = append(lines, "The ModuleInstance holds the module and its values only. Make this a setting of the module, or take it out of the files")
	return strings.Join(lines, "\n")
}
