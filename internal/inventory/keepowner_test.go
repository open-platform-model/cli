package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

var ownedGR = schema.GroupResource{Group: GroupOpmodel, Resource: ResourceModuleInstances}

// specServer keeps the ModuleInstance "shop" and answers the apply of its spec
// as the API server does: each write moves the resourceVersion, and a write
// that names another one is a Conflict.
type specServer struct {
	t      *testing.T
	dyn    *dynamicfake.FakeDynamicClient
	client *kubernetes.Client
	// writes counts the applies that arrived, the refused ones too.
	writes int
	// arrives, when set, runs as an apply arrives and before it is judged. An
	// error is the answer to it.
	arrives func(write int, patch k8stesting.PatchAction) error
}

func newSpecServer(t *testing.T, objs ...*unstructured.Unstructured) *specServer {
	t.Helper()
	runtimeObjs := make([]runtime.Object, 0, len(objs))
	for _, o := range objs {
		runtimeObjs = append(runtimeObjs, o)
	}
	s := &specServer{t: t, dyn: dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{ModuleInstanceGVR: "ModuleInstanceList"}, runtimeObjs...)}
	s.client = &kubernetes.Client{Dynamic: s.dyn}
	s.dyn.PrependReactor("patch", ResourceModuleInstances, func(a k8stesting.Action) (bool, runtime.Object, error) {
		patch := a.(k8stesting.PatchAction)
		s.writes++
		if s.arrives != nil {
			if err := s.arrives(s.writes, patch); err != nil {
				return true, nil, err
			}
		}
		out, err := s.store(patch)
		if err != nil {
			return true, nil, err
		}
		return true, out, nil
	})
	return s
}

func (s *specServer) store(patch k8stesting.PatchAction) (*unstructured.Unstructured, error) {
	applied := &unstructured.Unstructured{}
	if err := json.Unmarshal(patch.GetPatch(), applied); err != nil {
		return nil, err
	}
	live := s.stored()
	if live == nil {
		applied.SetResourceVersion("1")
		return applied, s.dyn.Tracker().Create(ModuleInstanceGVR, applied, "shops")
	}
	if want := applied.GetResourceVersion(); want != "" && want != live.GetResourceVersion() {
		return nil, apierrors.NewConflict(ownedGR, "shop", errors.New("the object has been modified"))
	}
	live.Object["spec"] = applied.Object["spec"]
	s.update(live)
	return live, nil
}

// stored is a copy of the instance in the cluster, nil when there is none.
func (s *specServer) stored() *unstructured.Unstructured {
	obj, err := s.dyn.Tracker().Get(ModuleInstanceGVR, "shops", "shop")
	if apierrors.IsNotFound(err) {
		return nil
	}
	require.NoError(s.t, err)
	return obj.(*unstructured.Unstructured).DeepCopy()
}

func (s *specServer) update(obj *unstructured.Unstructured) {
	version, err := strconv.Atoi(obj.GetResourceVersion())
	require.NoError(s.t, err)
	obj.SetResourceVersion(strconv.Itoa(version + 1))
	require.NoError(s.t, s.dyn.Tracker().Update(ModuleInstanceGVR, obj.DeepCopy(), "shops"))
}

// edit is a change by somebody else. It returns what the cluster holds then.
func (s *specServer) edit(change func(obj *unstructured.Unstructured)) *unstructured.Unstructured {
	obj := s.stored()
	require.NotNil(s.t, obj)
	change(obj)
	s.update(obj)
	return s.stored()
}

func (s *specServer) moveTo(owner string) *unstructured.Unstructured {
	return s.edit(func(obj *unstructured.Unstructured) {
		require.NoError(s.t, unstructured.SetNestedField(obj.Object, owner, "spec", "owner"))
	})
}

// shopOf is the instance "shop" with the owner; empty leaves spec.owner out.
func shopOf(owner string) *unstructured.Unstructured {
	spec := map[string]any{"module": map[string]any{"path": "testing.opmodel.dev/modules/shop@v1", "version": "v1.0.0"}}
	if owner != "" {
		spec["owner"] = owner
	}
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": APIVersionModuleInstance, "kind": KindModuleInstance,
		"metadata": map[string]any{"name": "shop", "namespace": "shops", "resourceVersion": "7"},
		"spec":     spec,
	}}
}

// editOf is the next version of "shop", from a command that read the owner.
func editOf(owner string) SpecInput {
	return SpecInput{
		Name: "shop", Namespace: "shops", Owner: owner,
		ModulePath: "testing.opmodel.dev/modules/shop@v1", ModuleVersion: "v1.1.0",
	}
}

func (s *specServer) storedVersion() string {
	return nestedString(s.stored().Object, "spec", "module", "version")
}

// The spec is written only while the instance has the owner that the command
// read. An instance without spec.owner is one of the controller.
func TestApplySpec_OnlyWhileTheOwnerIsTheSame(t *testing.T) {
	for name, tc := range map[string]struct {
		live, read string
		written    bool
	}{
		"the CLI still has it":                   {OwnerCLI, OwnerCLI, true},
		"the controller still has it":            {OwnerController, OwnerController, true},
		"still without an owner":                 {"", "", true},
		"the controller, now written down":       {OwnerController, "", true},
		"the controller, now no longer written":  {"", OwnerController, true},
		"moved to the controller":                {OwnerController, OwnerCLI, false},
		"the owner was taken out":                {"", OwnerCLI, false},
		"moved to the CLI":                       {OwnerCLI, OwnerController, false},
		"without an owner, then it got the CLI":  {OwnerCLI, "", false},
		"an owner that this version cannot know": {"another", OwnerCLI, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := newSpecServer(t, shopOf(tc.live))
			before := server.stored()

			rec, err := ApplySpecRecord(context.Background(), server.client, editOf(tc.read))

			if tc.written {
				require.NoError(t, err)
				require.NotNil(t, rec)
				assert.Equal(t, "v1.1.0", server.storedVersion())
				return
			}
			require.ErrorIs(t, err, ErrOwnerChanged)
			assert.Equal(t, before, server.stored(), "the instance is as before")
			assert.Zero(t, server.writes, "nothing is sent")

			_, err = ApplySpec(context.Background(), server.client, editOf(tc.read))
			require.ErrorIs(t, err, ErrOwnerChanged)
			assert.Equal(t, before, server.stored())
		})
	}
}

// The owner can change after the read and before the write arrives. The write
// then stores nothing.
func TestApplySpec_AMoveBetweenTheReadAndTheWriteStays(t *testing.T) {
	for _, way := range []struct{ from, to string }{{OwnerCLI, OwnerController}, {OwnerController, OwnerCLI}, {"", OwnerCLI}} {
		t.Run(DisplayOwner(way.from)+" to "+way.to, func(t *testing.T) {
			server := newSpecServer(t, shopOf(way.from))
			var moved *unstructured.Unstructured
			server.arrives = func(write int, _ k8stesting.PatchAction) error {
				if write == 1 {
					moved = server.moveTo(way.to)
				}
				return nil
			}

			_, err := ApplySpec(context.Background(), server.client, editOf(way.from))

			require.ErrorIs(t, err, ErrOwnerChanged)
			require.NotNil(t, moved)
			assert.Equal(t, moved, server.stored())
		})
	}
}

// An empty map in the values is applied a second time, and that is a write of
// its own: a move before it stays too.
func TestApplySpec_AMoveBeforeTheSecondApplyOfAnEmptyMapStays(t *testing.T) {
	in := editOf(OwnerCLI)
	in.Values = map[string]any{"web": map[string]any{}}
	for name, move := range map[string]bool{"moved": true, "not moved": false} {
		t.Run(name, func(t *testing.T) {
			server := newSpecServer(t, shopOf(OwnerCLI))
			server.dyn.PrependReactor("patch", ResourceModuleInstances, func(a k8stesting.Action) (bool, runtime.Object, error) {
				if server.writes > 0 {
					return false, nil, nil
				}
				server.writes++
				_, err := server.store(a.(k8stesting.PatchAction))
				require.NoError(t, err)
				// The API server stores the empty map as null the first time.
				return true, server.edit(func(obj *unstructured.Unstructured) {
					obj.Object["spec"].(map[string]any)["values"] = map[string]any{"web": nil}
				}), nil
			})
			var moved *unstructured.Unstructured
			server.arrives = func(int, k8stesting.PatchAction) error {
				if move && moved == nil {
					moved = server.moveTo(OwnerController)
				}
				return nil
			}

			_, err := ApplySpec(context.Background(), server.client, in)

			if move {
				require.ErrorIs(t, err, ErrOwnerChanged)
				require.NotNil(t, moved)
				assert.Equal(t, moved, server.stored())
				return
			}
			require.NoError(t, err)
			values, _, err := unstructured.NestedMap(server.stored().Object, "spec", "values")
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"web": map[string]any{}}, values)
		})
	}
}

// The controller writes its status all the time, and each write moves the
// resourceVersion. While the owner is the same, the spec is written.
func TestApplySpec_AnotherChangeDoesNotStopTheWrite(t *testing.T) {
	for name, arrives := range map[string]func(*specServer, int, k8stesting.PatchAction) error{
		"the status changes, three times": func(s *specServer, write int, _ k8stesting.PatchAction) error {
			if write <= 3 {
				s.edit(func(obj *unstructured.Unstructured) {
					obj.Object["status"] = map[string]any{"observedGeneration": int64(write)}
				})
			}
			return nil
		},
		"the request is sent twice": func(s *specServer, write int, patch k8stesting.PatchAction) error {
			if write > 1 {
				return nil
			}
			// The first one was stored, and the answer is that to the second.
			_, err := s.store(patch)
			require.NoError(s.t, err)
			return apierrors.NewConflict(ownedGR, "shop", errors.New("the object has been modified"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := newSpecServer(t, shopOf(OwnerController))
			server.arrives = func(write int, patch k8stesting.PatchAction) error { return arrives(server, write, patch) }

			_, err := ApplySpec(context.Background(), server.client, editOf(OwnerController))

			require.NoError(t, err)
			assert.Equal(t, "v1.1.0", server.storedVersion())
		})
	}
}

// A read that fails says nothing about the owner: it is not "there is none",
// and it is no move either.
func TestApplySpec_AnOwnerThatCannotBeReadWritesNothing(t *testing.T) {
	denied := apierrors.NewForbidden(ownedGR, "shop", errors.New("no get"))
	server := newSpecServer(t, shopOf(OwnerCLI))
	before := server.stored()
	server.dyn.PrependReactor("get", ResourceModuleInstances, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, denied
	})

	_, err := ApplySpec(context.Background(), server.client, editOf(OwnerCLI))

	require.ErrorIs(t, err, denied)
	require.NotErrorIs(t, err, ErrOwnerChanged)
	assert.Zero(t, server.writes)
	assert.Equal(t, before, server.stored())
}

// The first apply of an instance still creates its record.
func TestApplySpec_AnInstanceThatIsNotThereIsCreated(t *testing.T) {
	server := newSpecServer(t)

	_, err := ApplySpec(context.Background(), server.client, editOf(OwnerCLI))

	require.NoError(t, err)
	require.NotNil(t, server.stored())
	assert.Equal(t, OwnerCLI, nestedString(server.stored().Object, "spec", "owner"))
}
