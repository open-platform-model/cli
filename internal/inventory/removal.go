package inventory

import (
	"context"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// Removal is what an apply does with a stale set, before the delete verdict
// judges the prunable entries. apply prunes by it and diff reports by it, so
// the two cannot disagree.
type Removal struct {
	// Prunable are the entries a prune asks the delete verdict about.
	Prunable []k8sinventory.Entry
	// Protected are the Namespaces and CRDs a prune always leaves behind.
	Protected []k8sinventory.Entry
	// KeptClaims are the PersistentVolumeClaims kept without --delete-data.
	// They stay in the record.
	KeptClaims []k8sinventory.Entry
	// Released are the stale claims the user took the instance label off.
	// They are left in place and leave the record.
	Released []k8sinventory.Entry
	// Marked are the stale claims that their opmodel.dev/keep annotation
	// holds, split off when deleteData is not set. They are left in place,
	// leave the record and never reach a prune.
	Marked []k8sinventory.Entry
}

// PlanRemoval splits stale by the rules of apply. deleteData prunes data
// claims too. Without noPrune a claim that is gone already is not listed as
// kept; with it nothing is read, since nothing is pruned.
func PlanRemoval(ctx context.Context, client *kubernetes.Client, stale []k8sinventory.Entry, noPrune, deleteData bool) Removal {
	var r Removal
	r.Prunable, r.Protected = SplitProtected(stale)
	if !deleteData {
		r.Prunable, r.KeptClaims = SplitDataClaims(r.Prunable)
		if !noPrune {
			r.KeptClaims, r.Released, r.Marked = ClaimsInCluster(ctx, client, r.KeptClaims)
		}
	}
	return r
}
