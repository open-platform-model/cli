package apply

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/inventory"
	"github.com/open-platform-model/cli/internal/kubernetes"
	"github.com/open-platform-model/cli/internal/kubernetes/kubetest"
	"github.com/open-platform-model/cli/internal/output"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

const (
	willNotApply = "the controller will not apply"
	webMemory    = `.spec.template.spec.containers[name="web"].resources.limits.memory`
)

// web is the Deployment of the instance as its module gives it. change is what
// the files of the instance set beside the values.
func web(change func(obj *unstructured.Unstructured)) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "apps/v1", "kind": "Deployment", "metadata": map[string]any{"name": "web", "namespace": "default"},
		"spec": map[string]any{"replicas": int64(2), "template": map[string]any{"spec": map[string]any{
			"containers": []any{map[string]any{"name": "web", "image": "web:1"}}}}},
	}}
	if change != nil {
		change(obj)
	}
	return obj
}

func limitMemory(obj *unstructured.Unstructured) {
	containersOf(obj)[0].(map[string]any)["resources"] = map[string]any{"limits": map[string]any{"memory": "77Mi"}}
}

func loginSecret(data map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Secret", "metadata": map[string]any{"name": "login", "namespace": "default"}, "data": data,
	}}
}

func objects(objs ...*unstructured.Unstructured) []*unstructured.Unstructured { return objs }

// filesApply is an apply of the instance "demo", of which files are the objects
// that its files give, and record those of its module and values alone.
type filesApply struct {
	t       *testing.T
	cluster *applyCluster
	req     Request
	record  []*unstructured.Unstructured
	// fails is the error of the second build.
	fails error
	// during runs while the instance is built a second time.
	during func(ctx context.Context)
	builds int
	log    *bytes.Buffer
}

func newFilesApply(t *testing.T, cluster *applyCluster, files, record []*unstructured.Unstructured) *filesApply {
	t.Helper()
	withReleasedCLIVersion(t)
	a := &filesApply{t: t, cluster: cluster, req: cluster.nextVersion(), record: record}
	a.req.Result.Resources = files
	a.req.WithoutFiles = func(ctx context.Context) (*workflowrender.Result, error) {
		a.builds++
		if a.during != nil {
			a.during(ctx)
		}
		if a.fails != nil {
			return nil, a.fails
		}
		result := *a.req.Result
		result.Resources = a.record
		return &result, nil
	}
	return a
}

// movedCluster has a running controller and the instance "demo", which
// the controller has applied. prune is its spec.prune.
func movedCluster(prune bool, objs ...*unstructured.Unstructured) *applyCluster {
	mi := ofController(inventory.OwnerController)
	mi.Object["spec"].(map[string]any)["prune"] = prune
	return diskCluster(append(objs, mi, makePlatform("v1.3.0"))...)
}

// run is the apply with all that it says.
func (a *filesApply) run() (said string, err error) {
	a.t.Helper()
	a.log = captureLog(a.t)
	a.req.Log = output.InstanceLogger("demo")
	stdout := captureStdout(a.t, func() { err = Execute(context.Background(), a.req) })
	said = a.log.String() + stdout
	if err != nil {
		said += err.Error()
	}
	return regexp.MustCompile(`\d\d:\d\d:\d\d`).ReplaceAllString(said, ""), err
}

// assertOnlyTheSpecWritten asserts that the apply gave the new version and its
// values to the controller, and did nothing else.
func (a *filesApply) assertOnlyTheSpecWritten() {
	a.t.Helper()
	rec := a.cluster.storedRecord(a.t)
	assert.Equal(a.t, "v1.1.0", rec.ModuleVersion)
	assert.Equal(a.t, map[string]any{"replicas": int64(2)}, rec.SpecValues)
	assert.Equal(a.t, []string{"patch moduleinstances demo"}, a.cluster.writes())
}

// The apply names what the files set beside the values, before it writes the
// spec, and then goes on. A dry run names the same and writes nothing.
func TestExecute_NamesWhatTheControllerWillNotApply(t *testing.T) {
	const secret = "s3cr3t-of-kim"
	encoded := base64.StdEncoding.EncodeToString([]byte(secret))
	for name, tc := range map[string]struct {
		files, record []*unstructured.Unstructured
		names, never  []string
	}{
		"a memory limit": {
			files: objects(web(limitMemory)), record: objects(web(nil)),
			names: []string{"1 field ", "Deployment/web", webMemory}, never: []string{"77Mi"},
		},
		"a ConfigMap": {
			files: objects(web(nil), renderedConfigMap("extra")), record: objects(web(nil)),
			names: []string{"ConfigMap/extra"}, never: []string{"Deployment/web", ".data", ".metadata"},
		},
		"a key of a Secret": {
			files:  objects(loginSecret(map[string]any{"user": "a2lt", "token": encoded})),
			record: objects(loginSecret(map[string]any{"user": "a2lt"})),
			names:  []string{"Secret/login", ".data.token"}, never: []string{secret, encoded, "a2lt"},
		},
		"another value of a key of a Secret": {
			files:  objects(loginSecret(map[string]any{"token": encoded})),
			record: objects(loginSecret(map[string]any{"token": "b2xkLXRva2Vu"})),
			names:  []string{"Secret/login", ".data.token"}, never: []string{secret, encoded, "b2xkLXRva2Vu", "old-token"},
		},
		"a whole Secret": {
			files: objects(web(nil), loginSecret(map[string]any{"token": encoded})), record: objects(web(nil)),
			names: []string{"Secret/login"}, never: []string{secret, encoded},
		},
	} {
		for mode, dryRun := range map[string]bool{"apply": false, "dry run": true} {
			t.Run(name+", "+mode, func(t *testing.T) {
				a := newFilesApply(t, movedCluster(false), tc.files, tc.record)
				a.req.Options.DryRun = dryRun
				atTheWrite := ""
				a.cluster.on(writesSpec, func() { atTheWrite = a.log.String() })

				said, err := a.run()

				require.NoError(t, err, said)
				if dryRun {
					assert.Empty(t, a.cluster.writes())
				} else {
					a.assertOnlyTheSpecWritten()
					assert.Contains(t, atTheWrite, willNotApply, "it warns before it writes")
				}
				assert.Equal(t, 1, a.builds)
				assert.NotEmpty(t, logLine(said, "WARN", willNotApply), said)
				for _, part := range tc.names {
					assert.Equal(t, 1, strings.Count(said, part), "%s: %s", part, said)
				}
				for _, part := range tc.never {
					assert.NotContains(t, said, part)
				}
			})
		}
	}
}

// Somebody marked the object by hand, so nothing is refused. The mark still
// stands before what other objects and the same one lose.
func TestExecute_NamesTheMarkThatKeepsAnObjectFirst(t *testing.T) {
	marked := web(func(obj *unstructured.Unstructured) {
		limitMemory(obj)
		obj.SetAnnotations(map[string]string{"example.com/team": "shop", "opmodel.dev/keep": "true"})
	})
	live := kubetest.Annotated(t, web(nil), opmlabels.AnnotationKeep, "true")
	a := newFilesApply(t, movedCluster(false, live), objects(renderedConfigMap("extra"), marked), objects(web(nil)))

	said, err := a.run()

	require.NoError(t, err, said)
	a.assertOnlyTheSpecWritten()
	_, list, found := strings.Cut(said, willNotApply)
	require.True(t, found, said)
	mark := strings.Index(list, ".metadata.annotations.opmodel.dev/keep")
	require.NotEqual(t, -1, mark, said)
	for _, other := range []string{".metadata.annotations.example.com/team", webMemory, "ConfigMap/extra"} {
		assert.Greater(t, strings.Index(list, other), mark, "%s: %s", other, said)
	}
}

// What the module, its version or a value brings is no field of the files,
// also when the running object does not have it, and so is what the files
// switch off. The output is then as it is without a second build.
func TestExecute_SaysNothingWhenTheFilesSetTheValuesOnly(t *testing.T) {
	for name, tc := range map[string]struct{ files, record []*unstructured.Unstructured }{
		"the same as the cluster has":     {objects(web(nil)), objects(web(nil))},
		"a limit that the version brings": {objects(web(limitMemory)), objects(web(limitMemory))},
		"a limit that the files take off": {objects(web(nil)), objects(web(limitMemory))},
	} {
		for mode, dryRun := range map[string]bool{"apply": false, "dry run": true} {
			t.Run(name+", "+mode, func(t *testing.T) {
				apply := func() *filesApply {
					a := newFilesApply(t, movedCluster(false, web(nil)), tc.files, tc.record)
					a.req.Options.DryRun = dryRun
					return a
				}
				before := apply()
				before.req.WithoutFiles = nil
				want, err := before.run()
				require.NoError(t, err, want)

				a := apply()
				said, err := a.run()

				require.NoError(t, err, said)
				assert.Equal(t, 1, a.builds, "it was looked at")
				assert.Equal(t, want, said)
			})
		}
	}
}

// The exit code stays that of the controller, with the warning and without an
// answer about the files.
func TestExecute_TheFilesDoNotChangeTheExitCode(t *testing.T) {
	for name, fails := range map[string]error{"with the warning": nil, "the second build fails": errors.New("no such setting")} {
		for state, ready := range map[string]bool{"the controller applies it": true, "the controller fails": false} {
			t.Run(name+", "+state, func(t *testing.T) {
				a := newFilesApply(t, movedCluster(false), objects(web(limitMemory)), objects(web(nil)))
				a.fails = fails
				if !ready {
					a.cluster.storeRecord(t, func(mi *unstructured.Unstructured) {
						mi.Object["status"].(map[string]any)["conditions"] = []any{map[string]any{
							"type": "Ready", "status": "False", "reason": "RenderFailed", "message": "no such setting"}}
					})
				}

				said, err := a.run()

				a.assertOnlyTheSpecWritten()
				assert.Equal(t, 1, a.builds)
				assert.NotEmpty(t, logLine(said, "WARN", willNotApply), said)
				if fails != nil {
					assert.Regexp(t, `(?i)cannot (say|tell)`, said)
					assert.NotContains(t, said, webMemory, "nobody knows")
				}
				if ready {
					require.NoError(t, err, said)
					return
				}
				requireExitCode(t, err, opmexit.ExitGeneralError)
				assert.Contains(t, said, "RenderFailed")
			})
		}
	}
}

// A dry run that cannot tell says so too, and shows the rest.
func TestExecute_DryRunWhenTheSecondBuildFails(t *testing.T) {
	a := newFilesApply(t, movedCluster(false), objects(web(limitMemory)), nil)
	a.req.Options.DryRun, a.fails = true, errors.New("no such setting")

	said, err := a.run()

	require.NoError(t, err, said)
	assert.Empty(t, a.cluster.writes())
	assert.NotEmpty(t, logLine(said, "WARN", willNotApply), said)
	assert.Contains(t, said, "would set spec.module")
}

// The disks, the empty render and the list of what goes are judged by what the
// controller will apply, and by the build of the files when nothing else is
// known.
func TestExecute_ChecksWhatTheControllerWillApply(t *testing.T) {
	refusedForTheDisk := func(t *testing.T, err error) {
		requireExitCode(t, err, opmexit.ExitValidationError)
		var refusal *kubernetes.DiskRefusalError
		assert.ErrorAs(t, err, &refusal)
	}
	refusedAsEmpty := func(t *testing.T, err error) {
		assert.Contains(t, err.Error(), "render produced 0 resources")
	}
	failed := errors.New("no such setting")
	running := objects(diskSet(false), diskClaim(namedClaim))
	for name, tc := range map[string]struct {
		live, files, record []*unstructured.Unstructured
		fails               error
		refused             func(t *testing.T, err error)
	}{
		"only the files change the disk":                {live: running, files: diskRender(true), record: diskRender(false)},
		"only the files keep the disk":                  {live: running, files: diskRender(false), record: diskRender(true), refused: refusedForTheDisk},
		"the files change the disk, nothing else known": {live: running, files: diskRender(true), fails: failed, refused: refusedForTheDisk},
		"only the files give an object":                 {files: objects(renderedConfigMap("one")), refused: refusedAsEmpty},
		"only the files take all objects away":          {record: objects(renderedConfigMap("one"))},
	} {
		for mode, dryRun := range map[string]bool{"apply": false, "dry run": true} {
			t.Run(name+", "+mode, func(t *testing.T) {
				a := newFilesApply(t, movedCluster(true, tc.live...), tc.files, tc.record)
				a.req.Options.DryRun, a.fails = dryRun, tc.fails

				said, err := a.run()

				if tc.refused != nil {
					require.Error(t, err, said)
					tc.refused(t, err)
					assert.Empty(t, a.cluster.writes())
					return
				}
				require.NoError(t, err, said)
			})
		}
	}
}

// An object that only the files give, and that the instance tracks, is one that
// the controller removes.
func TestExecute_DryRunListsTheObjectOfTheFilesAsRemoved(t *testing.T) {
	a := newFilesApply(t, movedCluster(true, liveOf("one")), objects(web(nil), renderedConfigMap("one")), objects(web(nil)))
	a.req.Options.DryRun = true

	said, err := a.run()

	require.NoError(t, err, said)
	assert.Contains(t, said, "the controller would remove 1 resource(s)")
	assert.NotEmpty(t, logLine(said, "ConfigMap/default/one", output.StatusWouldPrune), said)
	assert.Empty(t, a.cluster.writes())
}

// An instance of the CLI gets what its files set, so nothing is built twice
// and nothing is said.
func TestExecute_AnInstanceOfTheCLIIsBuiltOnce(t *testing.T) {
	for name, objs := range map[string][]*unstructured.Unstructured{
		"applied before": {recorded("one")}, "first install": nil,
	} {
		for mode, dryRun := range map[string]bool{"apply": false, "dry run": true} {
			t.Run(name+", "+mode, func(t *testing.T) {
				a := newFilesApply(t, newApplyCluster(objs...), objects(renderedConfigMap("one"), renderedConfigMap("extra")), objects(renderedConfigMap("one")))
				a.req.Options.DryRun = dryRun

				said, err := a.run()

				require.NoError(t, err, said)
				assert.Zero(t, a.builds)
				assert.NotContains(t, said, willNotApply)
				assert.Contains(t, a.cluster.writes(), "patch configmaps extra")
			})
		}
	}
}

// An apply that is refused for the module of a local folder builds nothing a
// second time.
func TestExecute_ALocalModuleIsNotBuiltTwice(t *testing.T) {
	a := newFilesApply(t, movedCluster(false), objects(web(limitMemory)), objects(web(nil)))
	a.req.Result.SourceLocal = true

	said, err := a.run()

	requireExitCode(t, err, opmexit.ExitValidationError)
	assert.Zero(t, a.builds)
	assert.NotContains(t, said, willNotApply)
	assert.Empty(t, a.cluster.writes())
}
