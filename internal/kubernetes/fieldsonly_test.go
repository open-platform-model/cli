package kubernetes

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func builtDeployment(spec fields, containers ...any) *unstructured.Unstructured {
	all := fields{"template": fields{"spec": fields{"containers": containers}}}
	for key, value := range spec {
		all[key] = value
	}
	return built("apps/v1", "Deployment", fields{"spec": all})
}

func built(apiVersion, kind string, content fields) *unstructured.Unstructured {
	obj := withFields(kind, content)
	obj.SetAPIVersion(apiVersion)
	return obj
}

func container(name string, more fields) fields {
	all := fields{"name": name, "image": name + ":1"}
	for key, value := range more {
		all[key] = value
	}
	return all
}

func limits(of fields) fields { return fields{"resources": fields{"limits": of}} }

// The paths are those that kubectl prints in a conflict. A list entry that is
// missing as a whole is named once.
func TestFieldsOnlyIn(t *testing.T) {
	const web = `.spec.template.spec.containers[name="web"]`
	plain := builtDeployment(nil, container("web", nil))
	ports := func(list ...any) *unstructured.Unstructured {
		return built("v1", "Service", fields{"spec": fields{"ports": list}})
	}
	tcp := fields{"name": "a", "port": int64(53), "protocol": "TCP"}
	udp := fields{"name": "b", "port": int64(53), "protocol": "UDP"}
	custom := func(spec fields) *unstructured.Unstructured {
		return built("example.com/v1", "Backup", fields{"spec": spec})
	}
	note := func(annotations fields) *unstructured.Unstructured {
		return built("v1", "ConfigMap", fields{"metadata": fields{"name": "x", "annotations": annotations}})
	}

	for name, tc := range map[string]struct {
		object, other *unstructured.Unstructured
		want          []string
	}{
		"limits, and none in the other": {
			builtDeployment(nil, container("web", limits(fields{"memory": "64Mi", "cpu": "1"}))), plain,
			[]string{web + ".resources.limits.cpu", web + ".resources.limits.memory"}},
		"one limit beside another": {
			builtDeployment(nil, container("web", limits(fields{"memory": "64Mi", "cpu": "1"}))),
			builtDeployment(nil, container("web", limits(fields{"cpu": "1"}))), []string{web + ".resources.limits.memory"}},
		"another value": {
			builtDeployment(nil, fields{"name": "web", "image": "web:2"}), plain, []string{web + ".image"}},
		"a whole container": {
			builtDeployment(nil, container("web", nil), container("proxy", limits(fields{"cpu": "1"}))), plain,
			[]string{`.spec.template.spec.containers[name="proxy"]`}},
		"two at different places": {
			builtDeployment(fields{"replicas": int64(3)}, container("web", fields{"workingDir": "/srv"})),
			builtDeployment(fields{"replicas": int64(2)}, container("web", nil)), []string{".spec.replicas", web + ".workingDir"}},
		"a port that only its protocol tells apart": {ports(tcp, udp), ports(tcp), []string{`.spec.ports[port=53,protocol="UDP"]`}},
		"an annotation beside another": {
			note(fields{"opmodel.dev/keep": "true", "a": "b"}), note(fields{"a": "b"}), []string{".metadata.annotations.opmodel.dev/keep"}},
		"an annotation, and none in the other": {
			note(fields{"opmodel.dev/keep": "true"}), built("v1", "ConfigMap", nil), []string{".metadata.annotations.opmodel.dev/keep"}},
		"text that reads like a quantity": {
			built("v1", "ConfigMap", fields{"data": fields{"v": "1"}}), built("v1", "ConfigMap", fields{"data": fields{"v": "1.0"}}), []string{".data.v"}},
		"a kind without a schema": {
			custom(fields{"size": "1Gi", "keep": fields{"days": int64(7)}}), custom(fields{"size": "2Gi"}), []string{".spec.keep.days", ".spec.size"}},
		"a list of a kind without a schema is one value": {
			custom(fields{"items": []any{fields{"name": "a"}, fields{"name": "b"}}}), custom(fields{"items": []any{fields{"name": "a"}}}), []string{".spec.items"}},
		"an object that does not fit its schema": {
			builtDeployment(fields{"noSuchField": "x"}, container("web", limits(fields{"cpu": "1"}))), plain,
			[]string{".spec.noSuchField", ".spec.template.spec.containers"}},
		"a key of a Secret": {
			built("v1", "Secret", fields{"data": fields{"user": "a2lt", "token": "czNjcjN0"}}), built("v1", "Secret", fields{"data": fields{"user": "a2lt"}}),
			[]string{".data.token"}},
		"another value of a key of a Secret": {
			built("v1", "Secret", fields{"stringData": fields{"token": "s3cr3t"}}), built("v1", "Secret", fields{"stringData": fields{"token": "0th3r"}}),
			[]string{"token"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := FieldsOnlyIn(tc.object, tc.other)
			if tc.want[0] == "token" {
				// A Secret keeps stringData under data: either name is right.
				assert.Len(t, got, 1)
				assert.Regexp(t, `^\.(data|stringData)\.token$`, strings.Join(got, "\n"))
				return
			}
			assert.ElementsMatch(t, tc.want, got)
		})
	}
}

// What means the same in both builds, and what only the other one has, is no
// field of the first.
func TestFieldsOnlyIn_NamesNothing(t *testing.T) {
	managedBy := func(who string) *unstructured.Unstructured {
		return built("v1", "ConfigMap", fields{"metadata": fields{"name": "x", "labels": fields{"app.kubernetes.io/managed-by": who}}})
	}
	web, proxy := container("web", nil), container("proxy", nil)
	for name, tc := range map[string]struct{ object, other *unstructured.Unstructured }{
		"the same": {builtDeployment(nil, web), builtDeployment(nil, web)},
		"another form of a quantity": {
			builtDeployment(nil, container("web", limits(fields{"cpu": "1", "memory": "1Gi"}))),
			builtDeployment(nil, container("web", limits(fields{"cpu": "1000m", "memory": "1024Mi"})))},
		"another order of containers": {builtDeployment(nil, web, proxy), builtDeployment(nil, proxy, web)},
		"what the files switch off":   {builtDeployment(nil, web), builtDeployment(fields{"paused": true}, container("web", limits(fields{"cpu": "1"})), proxy)},
		"the name of the OPM program": {managedBy("opm-cli"), managedBy("opm-controller")},
	} {
		t.Run(name, func(t *testing.T) {
			object, other := tc.object.DeepCopy(), tc.other.DeepCopy()
			assert.Empty(t, FieldsOnlyIn(tc.object, tc.other))
			assert.Equal(t, object, tc.object, "the build is not changed")
			assert.Equal(t, other, tc.other, "the build is not changed")
		})
	}
}
