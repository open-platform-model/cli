package inventory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	k8sinventory "github.com/open-platform-model/library/opm/k8s/inventory"
	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// The controller knows the mark from the MAJOR.MINOR of KeepMarkSince on.
func TestControllerKnowsKeep_ByVersion(t *testing.T) {
	for version, knows := range map[string]bool{
		"1.0.0": false, "1.6.0": false, "1.6.9": false, "v1.6.0": false, "1.6.1-beta.2": false, "0.9.0": false,
		"1.7.0": true, "v1.7.0": true, "1.7.0-beta.1": true, "1.7.3": true, "1.10.0": true, "2.0.0": true, "1.7.0+gabc123.dirty": true,
	} {
		t.Run(version, func(t *testing.T) {
			got := ControllerKnowsKeep(context.Background(), newDynamicClient(makePlatform(version)))

			assert.Equal(t, KeepSupport{Known: true, Knows: knows, Version: version}, got)
		})
	}
}

// Without a version nothing is claimed about the controller.
func TestControllerKnowsKeep_Unknown(t *testing.T) {
	wrongType := makePlatform("")
	require.NoError(t, unstructured.SetNestedField(wrongType.Object, int64(1), "status", "controllerVersion"))
	for name, objs := range map[string][]*unstructured.Unstructured{
		"no Platform":            nil,
		"no version":             {makePlatform("")},
		"a value that is none":   {makePlatform("latest")},
		"a value that is a hash": {makePlatform("abc123")},
		"a number":               {wrongType},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, KeepSupport{}, ControllerKnowsKeep(context.Background(), newDynamicClient(objs...)))
		})
	}
	for name, readErr := range map[string]error{
		"forbidden":   apierrors.NewForbidden(PlatformGVR.GroupResource(), PlatformSingletonName, assert.AnError),
		"unavailable": apierrors.NewServiceUnavailable("down"),
	} {
		t.Run(name, func(t *testing.T) {
			client := newDynamicClient(makePlatform("1.6.0"))
			client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "platforms", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, readErr
			})
			assert.Equal(t, KeepSupport{}, ControllerKnowsKeep(context.Background(), client))
		})
	}
}

// Of the objects that no record lists, the guard names those apart that their
// keep annotation keeps. What it refuses, what is recorded and what does not
// exist is in neither group.
func TestGuard_MarkedObjectsAreAGroupOfTheirOwn(t *testing.T) {
	object := func(name, uuid, keep string) *unstructured.Unstructured {
		return ownObject("ConfigMap", "default", name, uuid, keep)
	}
	unmanaged := object("unmanaged", guardSelf, "true")
	unmanaged.SetLabels(nil)
	unmanaged.SetAnnotations(map[string]string{opmlabels.AnnotationKeep: "true", opmlabels.AnnotationAdopt: guardSelf})
	client := newDynamicClient(
		object("marked", guardSelf, "true"), object("misspelled", guardSelf, "ture"),
		object("false", guardSelf, "false"), object("plain", guardSelf, ""),
		object("recorded", guardSelf, "true"), unmanaged,
	)
	names := []string{"plain", "marked", "absent", "false", "recorded", "misspelled", "unmanaged"}
	entries := make([]k8sinventory.Entry, 0, len(names))
	for _, n := range names {
		entries = append(entries, guardEntry(n))
	}

	result, err := Guard(context.Background(), client, GuardInput{
		Entries: entries, Previous: []k8sinventory.Entry{guardEntry("recorded")}, InstanceUUID: guardSelf,
	})

	require.NoError(t, err)
	assert.Equal(t, []k8sinventory.Entry{guardEntry("plain"), guardEntry("false")}, result.Managed)
	assert.Equal(t, []k8sinventory.Entry{guardEntry("marked"), guardEntry("misspelled")}, result.Marked)
}

// The mark lets no apply take an object of another instance.
func TestGuard_MarkedObjectOfAnotherInstanceIsRefused(t *testing.T) {
	client := newDynamicClient(ownObject("ConfigMap", "default", "theirs", guardOther, "true"))

	result, err := Guard(context.Background(), client, GuardInput{Entries: []k8sinventory.Entry{guardEntry("theirs")}, InstanceUUID: guardSelf})

	var refusal *GuardRefusalError
	require.ErrorAs(t, err, &refusal)
	assert.Empty(t, result.Marked)
	assert.Empty(t, result.Managed)
}

// The text names the object, its value and the allowed ones, and says what the
// one that deletes the instance does with the object.
func TestKeepSupport_DescribeWrongMark(t *testing.T) {
	const (
		says = `Cluster/club/guestbook-db: the annotation opmodel.dev/keep has the value "ture"; allowed are "true" and "false". `
		kept = "The object is kept until it is corrected"
	)
	mark := kubernetes.WrongMark{Kind: "Cluster", Namespace: "club", Name: "guestbook-db", Value: "ture"}

	assert.Equal(t, says+kept, KeepSupport{Known: true, Knows: true}.DescribeWrongMark(mark))
	assert.Equal(t, says+kept, KeepSupport{Known: true, Knows: true, Version: "1.7.0"}.DescribeWrongMark(mark))
	assert.Equal(t, says+"The controller in this cluster (1.6.0) does not know the annotation and deletes the object all the same",
		KeepSupport{Known: true, Version: "1.6.0"}.DescribeWrongMark(mark))
	assert.Equal(t, says+"A controller from 1.7.0 on keeps the object until it is corrected, an older one deletes it",
		KeepSupport{}.DescribeWrongMark(mark))
}

// An object of the cluster has no namespace, and whatever stands in the value
// stays on one line and cannot move the cursor of a terminal.
func TestKeepSupport_DescribeWrongMark_QuotesTheValue(t *testing.T) {
	for _, tc := range []struct{ value, quoted string }{
		{"", `""`}, {"false ", `"false "`}, {"True", `"True"`}, {`"true"`, `"\"true\""`}, {"tr\x1b[2Jue\n", `"tr\x1b[2Jue\n"`},
	} {
		got := KeepSupport{Known: true, Knows: true}.DescribeWrongMark(kubernetes.WrongMark{Kind: "ClusterRole", Name: "reader", Value: tc.value})

		assert.Equal(t, `ClusterRole/reader: the annotation opmodel.dev/keep has the value `+tc.quoted+
			`; allowed are "true" and "false". The object is kept until it is corrected`, got)
	}
}

// A value that only the module writes does not hold the object: the mark set
// by hand does, as far as the one that applies the object leaves it there.
func TestDescribeWrongMark_InTheModule(t *testing.T) {
	const older = "A controller from 1.7.0 on leaves the mark set by hand, an older one writes this value over it"
	for name, tc := range map[string]struct {
		support KeepSupport
		kind    string
		fate    string
	}{
		"the CLI":                       {KeepSupport{Known: true, Knows: true}, "Secret", "The mark set by hand stays"},
		"a controller that knows marks": {KeepSupport{Known: true, Knows: true, Version: "1.7.0"}, "Secret", "The mark set by hand stays"},
		"a task":                        {KeepSupport{Known: true, Knows: true}, "Job", "The mark set by hand stays, unless the Job is replaced"},
		"an unknown controller":         {KeepSupport{}, "Secret", older},
		"a task of an unknown one":      {KeepSupport{}, "Job", older + ". A Job that is replaced has this value"},
		"a version not asked for":       {KeepSupport{Known: true, Knows: true, Unread: true}, "Secret", older},
	} {
		t.Run(name, func(t *testing.T) {
			got := tc.support.DescribeWrongMark(kubernetes.WrongMark{Kind: tc.kind, Namespace: "club", Name: "it", Value: "False", InModule: true})

			assert.Equal(t, tc.kind+`/club/it: the annotation opmodel.dev/keep has the value "False" in the module; allowed are "true" and "false". `+tc.fate, got)
		})
	}
}
