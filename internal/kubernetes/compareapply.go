package kubernetes

import (
	"context"
	"slices"
	"sync"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Comparison is one rendered object beside the live one.
type Comparison struct {
	Rendered *unstructured.Unstructured
	// Live is nil when the object does not exist.
	Live *unstructured.Unstructured
	// Changes are the fields that an apply would change.
	Changes []FieldChange
	// Refused is why the API server does not accept the object.
	Refused error
	// Unjudged is why the API server did not say what it would store. Changes
	// then holds only fields that the render has. Denied says that the caller
	// may not ask it.
	Unjudged error
	Denied   bool
	// Err is a request that failed: nothing is known then.
	Err error
}

// Stores reports that the API server stores the field at path as it is now,
// although the render writes it in another form.
func (c *Comparison) Stores(path string) bool {
	if c.Live == nil || c.Err != nil || c.Unjudged != nil || c.Refused != nil {
		return false
	}
	return slices.Contains(FieldsBeside(c.Live, c.Rendered), AppliedField{Path: path}) &&
		!slices.ContainsFunc(c.Changes, func(change FieldChange) bool { return change.Within(path) })
}

// CompareApply compares each object of rendered with the live one as a
// server-side apply of the CLI would leave it, by a dry run. It writes nothing.
func CompareApply(ctx context.Context, client *Client, rendered []*unstructured.Unstructured) []Comparison {
	all := make([]Comparison, len(rendered))
	slots := make(chan struct{}, preflightConcurrency)
	var wg sync.WaitGroup
	for i, obj := range rendered {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			all[i] = compareApply(ctx, client, obj)
		}()
	}
	wg.Wait()
	return all
}

func compareApply(ctx context.Context, client *Client, rendered *unstructured.Unstructured) Comparison {
	c := Comparison{Rendered: rendered}
	live, err := fetchLiveState(ctx, client, rendered)
	switch {
	case err == nil:
		c.Live = live
	case !apierrors.IsNotFound(err):
		c.Err = err
		return c
	}
	send := rendered
	if live != nil {
		// A size that the volume cannot take is not applied.
		send, _ = keepClaimSize(ctx, client, rendered, live)
	}
	applied, err := DryRunApply(ctx, client, send, fieldManagerName)
	switch {
	case err == nil && live == nil:
		return c
	case err == nil:
		applied = applied.DeepCopy()
		applyTransitions(applied, live, rendered)
		c.Changes = compareFields(live, applied)
		return c
	case IsKindNotServed(err):
		// The definition may come with the app.
		return c
	case IsDiscoveryFailure(err), Unanswered(err):
		c.Err = err
		return c
	}
	switch verdict := DryRunVerdictOf(ctx, client, rendered, err); {
	case verdict == DryRunRefused && !mayBeCured(ctx, client, rendered, live, err):
		c.Refused = err
	case verdict != DryRunRefused:
		c.Unjudged, c.Denied = err, verdict == DryRunDenied
	}
	if live != nil && c.Unjudged != nil {
		c.Changes = compareWanted(live, send)
	}
	return c
}
