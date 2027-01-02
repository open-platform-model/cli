package inventory

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestControllerLeavesFieldsAlone(t *testing.T) {
	since := UnmanagedFieldsSince
	for name, tc := range map[string]struct {
		platform *unstructured.Unstructured
		readErr  error
		want     bool
	}{
		"the first one that does":  {platform: makePlatform(since), want: true},
		"with a v":                 {platform: makePlatform("v" + since), want: true},
		"a later major":            {platform: makePlatform("99.0.0"), want: true},
		"an older one":             {platform: makePlatform("1.6.1")},
		"an older one with a v":    {platform: makePlatform("v1.6.1")},
		"no version":               {platform: makePlatform("")},
		"something else":           {platform: makePlatform("latest")},
		"no Platform":              {},
		"no right to read it":      {platform: makePlatform(since), readErr: apierrors.NewForbidden(PlatformGVR.GroupResource(), PlatformSingletonName, errors.New("RBAC"))},
		"no answer to the request": {platform: makePlatform(since), readErr: errors.New("connection refused")},
	} {
		t.Run(name, func(t *testing.T) {
			var objs []*unstructured.Unstructured
			if tc.platform != nil {
				objs = append(objs, tc.platform)
			}
			client := newDynamicClient(objs...)
			if tc.readErr != nil {
				client.Dynamic.(*dynamicfake.FakeDynamicClient).PrependReactor("get", "platforms", func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, tc.readErr
				})
			}

			assert.Equal(t, tc.want, ControllerLeavesFieldsAlone(t.Context(), client))
		})
	}
}
