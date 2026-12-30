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
