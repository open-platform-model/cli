package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"

	"github.com/open-platform-model/library/opm/k8s/revisions"

	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/output"
)

// defaultRevisionLimit is how many versions of an instance its record
// remembers without spec.revisionHistoryLimit.
const defaultRevisionLimit = 10

// ErrNoRevisions reports that the ModuleInstance CRD of the cluster has no
// status.revisions: the API server drops the list without a word.
var ErrNoRevisions = errors.New("the ModuleInstance CRD has no status.revisions; " + crdInstallHint)

// RevisionLimit is how many versions of the instance its record remembers. 0:
// none.
func (r *Record) RevisionLimit() int {
	if r.RevisionHistoryLimit == nil {
		return defaultRevisionLimit
	}
	return int(max(*r.RevisionHistoryLimit, 0))
}

// RunningVersion is the version that the record holds, as far as an entry of
// the list says it. Its digest is that of the last apply that finished.
func (r *Record) RunningVersion() (revisions.Revision, error) {
	values, err := json.Marshal(r.SpecValues)
	if err != nil {
		return revisions.Revision{}, fmt.Errorf("the values of ModuleInstance %q cannot be read: %w", r.Name, err)
	}
	return revisions.Revision{ModulePath: r.ModulePath, ModuleVersion: r.ModuleVersion, Values: values, RenderDigest: r.LastAppliedRenderDigest}, nil
}

// Holds reports whether the record holds the module, the version and the values
// of a revision. What only the files set is not in it.
func (r *Record) Holds(version revisions.Revision) bool {
	now, err := r.RunningVersion()
	return err == nil && revisions.SameVersion(now, Unchecked(version))
}

// Unchecked is version without what is known of its files, so that only module,
// version and values are compared. One without its values stays as it is.
func Unchecked(version revisions.Revision) revisions.Revision {
	if version.Restore != revisions.TooLarge {
		version.Restore, version.PackageFields = "", nil
	}
	return version
}

// NewestRevision is the newest version that the record remembers; nil when it
// remembers none.
func (r *Record) NewestRevision() *revisions.Revision {
	if len(r.Revisions) == 0 {
		return nil
	}
	return &r.Revisions[len(r.Revisions)-1]
}

// Unremembered is the version that runs when it is not the newest revision: an
// earlier CLI, which keeps no list, applied it. It is nil when the record does
// not say for certain what runs: the controller looks after the instance, the
// last apply did not finish, or somebody edited the spec by hand since.
func (r *Record) Unremembered() *revisions.Revision {
	if ResolveOwnership(r) != ModeCLIExecutor || r.LastAppliedRenderDigest == "" ||
		r.LastAppliedSourceDigest != SourceDigest(r.ModulePath, r.ModuleVersion) || r.LastAppliedConfigDigest != ValuesDigest(r.SpecValues) {
		return nil
	}
	at, err := time.Parse(time.RFC3339, r.LastAppliedAt)
	if err != nil {
		return nil
	}
	running, err := r.RunningVersion()
	if err != nil {
		return nil
	}
	running.Number, running.AppliedAt = 1, at.UTC()
	if newest := r.NewestRevision(); newest != nil {
		if revisions.SameVersion(*newest, running) {
			return nil
		}
		running.Number = newest.Number + 1
	}
	return &running
}

// Versions is the list with the version that runs as its last entry. That one
// gets its number with the next apply when the list does not have it. An
// instance without a list has none.
func (r *Record) Versions() []revisions.Revision {
	if len(r.Revisions) > 0 {
		if running := r.Unremembered(); running != nil {
			return append(slices.Clone(r.Revisions), *running)
		}
	}
	return r.Revisions
}

// lostAnswers bounds how often ReviseRecord tries again after a request that
// got no answer.
const lostAnswers = 3

// ReviseRecord replaces status.revisions of an instance by what change makes of
// the record as the cluster holds it. It writes nothing when that is the list
// that is there already, or when there is no record.
//
// The API server refuses the write when the record changed since it was read.
// Then, and when an answer is lost, the record is read again and change called
// again with it, so change has to work from its argument alone. The list is not
// part of the document of ApplyStatus: an earlier CLI would remove it there.
// The patch is a JSON patch, because a merge patch drops a null in the values.
//
// No error holds a value of the list.
func ReviseRecord(ctx context.Context, client *kubernetes.Client, name, namespace string,
	change func(now *Record) []revisions.Revision,
) error {
	lost := 0
	again := func(err error) bool {
		if ctx.Err() != nil {
			return false
		}
		if apierrors.IsConflict(err) {
			return true
		}
		var answer apierrors.APIStatus
		if errors.As(err, &answer) || errors.Is(err, ErrNoRevisions) {
			return false
		}
		lost++
		return lost < lostAnswers
	}
	return retry.OnError(recordBackoff, again, func() error {
		now, err := GetRecord(ctx, client, name, namespace)
		if err != nil || now == nil {
			return err
		}
		list, err := revisionsToWire(change(now))
		if err != nil {
			return err
		}
		if had, err := revisionsToWire(now.Revisions); err == nil && reflect.DeepEqual(had, list) {
			return nil
		}
		return writeRevisions(ctx, client, now, list)
	})
}

// writeRevisions replaces the list of the record, unless that changed since now
// was read.
func writeRevisions(ctx context.Context, client *kubernetes.Client, now *Record, list []any) error {
	patch, err := json.Marshal([]map[string]any{
		{"op": "replace", "path": "/metadata/resourceVersion", "value": now.ResourceVersion},
		{"op": "add", "path": "/status/revisions", "value": list},
	})
	if err != nil {
		return fmt.Errorf("marshaling the revisions of ModuleInstance %q: %w", now.Name, err)
	}
	written, err := client.ResourceClient(ModuleInstanceGVR, now.Namespace).Patch(ctx, now.Name, types.JSONPatchType, patch,
		metav1.PatchOptions{FieldManager: fieldManager}, "status")
	if err != nil {
		return fmt.Errorf("writing the revisions of ModuleInstance %q: %w", now.Name, err)
	}
	if len(list) > 0 && len(revisionsFromUnstructured(written)) == 0 {
		return ErrNoRevisions
	}
	output.Debug("wrote the revisions of the ModuleInstance", "name", now.Name, "count", len(list))
	return nil
}

// revisionsToWire is list as the CRD holds it.
func revisionsToWire(list []revisions.Revision) ([]any, error) {
	wire := make([]any, 0, len(list))
	for i := range list {
		r := &list[i]
		entry := map[string]any{
			"revision":     r.Number,
			"module":       moduleRef(r.ModulePath, r.ModuleVersion),
			"appliedAt":    r.AppliedAt.UTC().Format(time.RFC3339),
			"renderDigest": r.RenderDigest,
		}
		if len(r.Values) > 0 {
			var values map[string]any
			if err := json.Unmarshal(r.Values, &values); err != nil {
				return nil, fmt.Errorf("the values of revision %d are no JSON object", r.Number)
			}
			// The bytes stay as they are, so that no number is rounded.
			if values != nil {
				entry["values"] = r.Values
			}
		}
		if !r.HealthyAt.IsZero() {
			entry["healthyAt"] = r.HealthyAt.UTC().Format(time.RFC3339)
		}
		if r.RestoredFrom != 0 {
			entry["restoredFrom"] = r.RestoredFrom
		}
		if len(r.Catalogs) > 0 {
			catalogs := make([]any, 0, len(r.Catalogs))
			for _, c := range r.Catalogs {
				catalogs = append(catalogs, map[string]any{"path": c.Path, "version": c.Version})
			}
			entry["catalogs"] = catalogs
		}
		setIfNotEmpty(entry, "restore", string(r.Restore))
		if len(r.PackageFields) > 0 {
			entry["packageFields"] = r.PackageFields
		}
		wire = append(wire, entry)
	}
	return wire, nil
}

// revisionsFromUnstructured reads status.revisions, best-effort: an entry that
// is none is left out.
func revisionsFromUnstructured(obj *unstructured.Unstructured) []revisions.Revision {
	items, _, _ := unstructured.NestedFieldNoCopy(obj.Object, "status", "revisions") //nolint:errcheck // a wrong type reads as none
	list, ok := items.([]any)
	if !ok {
		return nil
	}
	var out []revisions.Revision
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		r := revisions.Revision{
			Number:        wireInt64(entry, "revision"),
			ModulePath:    nestedString(entry, "module", "path"),
			ModuleVersion: nestedString(entry, "module", "version"),
			AppliedAt:     wireTime(entry, "appliedAt"),
			HealthyAt:     wireTime(entry, "healthyAt"),
			RenderDigest:  wireString(entry, "renderDigest"),
			RestoredFrom:  wireInt64(entry, "restoredFrom"),
			Restore:       revisions.Restore(wireString(entry, "restore")),
		}
		if values, ok := entry["values"].(map[string]any); ok {
			if data, err := json.Marshal(values); err == nil {
				r.Values = data
			}
		}
		catalogs, _ := entry["catalogs"].([]any) //nolint:errcheck // a wrong type reads as none
		for _, item := range catalogs {
			if c, ok := item.(map[string]any); ok {
				r.Catalogs = append(r.Catalogs, revisions.Catalog{Path: wireString(c, "path"), Version: wireString(c, "version")})
			}
		}
		fields, _ := entry["packageFields"].([]any) //nolint:errcheck // a wrong type reads as none
		for _, field := range fields {
			if name, ok := field.(string); ok {
				r.PackageFields = append(r.PackageFields, name)
			}
		}
		out = append(out, r)
	}
	return out
}

func wireInt64(m map[string]any, key string) int64 {
	switch v := m[key].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return 0
}

func wireTime(m map[string]any, key string) time.Time {
	at, err := time.Parse(time.RFC3339, wireString(m, key))
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}
