package apply

import (
	"context"

	"github.com/charmbracelet/log"
	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
)

// namespaceMarksOf reads the annotations of the namespace of the instance. A
// namespace that this apply creates has none.
func namespaceMarksOf(ctx context.Context, req Request, missing bool) inventory.NamespaceMarks {
	if missing {
		return inventory.NamespaceMarks{}
	}
	return inventory.ReadNamespaceMarks(ctx, req.K8sClient, req.Result.Instance.Namespace)
}

// warnSuspended warns that an apply of the CLI changes an instance in a
// suspended namespace: the annotation holds the controller, not opm.
func warnSuspended(marks inventory.NamespaceMarks, instanceLog *log.Logger) {
	if marks.Suspends() {
		instanceLog.Warn(marks.SuspendNotice() + ". This command changes the instance all the same, because opm manages it and not the controller")
	}
}

// warnControllerSuspended warns that the controller will not apply the edit. A
// controller that reports no status.prune can be older than the annotation.
func warnControllerSuspended(ctx context.Context, req Request, rec *inventory.Record) {
	marks := namespaceMarksOf(ctx, req, false)
	if !marks.Suspends() {
		return
	}
	notice := marks.SuspendNotice() + ". The controller applies nothing to this instance until the annotation is gone"
	if rec.PruneReport == nil {
		notice += "; a controller older than the annotation applies it all the same"
	}
	req.Log.Warn(notice)
}

// warnProtected warns before the prune when it deletes objects that the
// annotation protects. It asks the verdict of the prune, so that an object that
// is gone or belongs to another instance leads to no warning; one that cannot
// be read does.
func warnProtected(ctx context.Context, client *kubernetes.Client, marks inventory.NamespaceMarks, prunable []k8sinventory.Entry,
	instanceLog *log.Logger, identity string, also ...string,
) {
	if !marks.Protects() || len(prunable) == 0 {
		return
	}
	pruned, _, err := inventory.PreviewPruneStaleResources(ctx, client, prunable, identity, also...)
	if len(pruned) > 0 || err != nil {
		instanceLog.Warn(marks.ProtectNotice() + ". This apply removes objects that the module no longer renders all the same, because opm manages the instance and not the controller. An apply with --no-prune keeps such objects")
	}
}
