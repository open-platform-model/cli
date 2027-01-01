package kubernetes

import (
	"testing"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type fields = map[string]any

func withFields(kind string, content fields, managed ...metav1.ManagedFieldsEntry) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: fields{"apiVersion": "v1", "kind": kind, "metadata": fields{"name": "x"}}}
	for key, value := range content {
		obj.Object[key] = value
	}
	obj.SetManagedFields(managed)
	return obj
}

func setBy(manager string, operation metav1.ManagedFieldsOperationType, raw string) metav1.ManagedFieldsEntry {
	return metav1.ManagedFieldsEntry{Manager: manager, Operation: operation, APIVersion: "v1", FieldsType: "FieldsV1", FieldsV1: metav1.NewFieldsV1(raw)}
}

func lines(changes []FieldChange) []string {
	all := make([]string, 0, len(changes))
	for _, c := range changes {
		all = append(all, c.String())
	}
	return all
}

const portFields = `{"f:spec":{"f:ports":{
	"k:{\"port\":53,\"protocol\":\"TCP\"}":{".":{},"f:port":{},"f:name":{}},
	"k:{\"port\":53,\"protocol\":\"UDP\"}":{".":{},"f:port":{},"f:name":{},"f:protocol":{}}}}}`

func TestCompareFields(t *testing.T) {
	apply := metav1.ManagedFieldsOperationApply
	ports := func(tcp, udp string) fields {
		return fields{"spec": fields{"ports": []any{
			fields{"port": int64(53), "name": tcp, "protocol": "TCP"}, fields{"port": int64(53), "name": udp, "protocol": "UDP"}}}}
	}
	finalizers := func(names ...any) fields { return fields{"spec": fields{"finalizers": names}} }
	const finalizerFields = `{"f:spec":{"f:finalizers":{"v:\"a\"":{},"v:\"b\"":{}}}}`
	for name, tc := range map[string]struct {
		kind         string
		live, stored fields
		managed      string
		want         []string
	}{
		"entries of a list are told apart by all their keys": {"Service", ports("a", "b"), ports("a", "c"), portFields,
			[]string{`.spec.ports[port=53,protocol="UDP"].name  b -> c`}},
		"an entry that is gone": {"Service", fields{"spec": fields{"ports": []any{fields{"port": int64(53), "name": "a", "protocol": "TCP"}}}},
			ports("a", "b"), portFields, []string{`.spec.ports[port=53,protocol="UDP"]  (none) -> (set)`}},
		"the order of entries is nothing": {"Service", ports("a", "b"), fields{"spec": fields{"ports": []any{
			fields{"port": int64(53), "name": "b", "protocol": "UDP"}, fields{"port": int64(53), "name": "a", "protocol": "TCP"}}}}, portFields, nil},
		"a set of values": {"Namespace", finalizers("a", "b"), finalizers("b"), finalizerFields, []string{`.spec.finalizers[="a"]  a -> (none)`}},
		"a list that is one value": {"Pod", fields{"spec": fields{"args": []any{"a", "b"}}}, fields{"spec": fields{"args": []any{"b", "a"}}},
			`{"f:spec":{"f:args":{}}}`, []string{".spec.args  changed"}},
		"an empty object and none": {"Pod", fields{"spec": fields{"x": fields{}}}, fields{"spec": fields{}}, `{}`, nil},
		"a long text":              {"ConfigMap", fields{"data": fields{"a": "one\ntwo"}}, fields{"data": fields{"a": "one"}}, `{}`, []string{".data.a  (long text) -> one"}},
		"an empty text":            {"ConfigMap", fields{"data": fields{"a": "", "b": "x"}}, fields{"data": fields{"b": "x"}}, `{}`, []string{`.data.a  "" -> (none)`}},
		"the status and the version": {"Pod", fields{"status": fields{"a": "1"}, "metadata": fields{"resourceVersion": "1"}},
			fields{"metadata": fields{"resourceVersion": "2"}}, `{}`, nil},
		"the name of an OPM program": {"Pod", fields{"metadata": fields{"labels": fields{"app.kubernetes.io/managed-by": "opm-controller"}}},
			fields{"metadata": fields{"labels": fields{"app.kubernetes.io/managed-by": "opm-cli"}}}, `{}`, nil},
		"another name there": {"Pod", fields{"metadata": fields{"labels": fields{"app.kubernetes.io/managed-by": "kim"}}},
			fields{"metadata": fields{"labels": fields{"app.kubernetes.io/managed-by": "opm-cli"}}}, `{}`,
			[]string{".metadata.labels.app.kubernetes.io/managed-by  kim -> opm-cli"}},
		"values of a Secret": {"Secret", fields{"type": "Opaque", "data": fields{"a": "czE=", "b": "czI="}}, fields{"type": "x", "data": fields{"a": "czM="}}, `{}`,
			[]string{".data.a  changed", ".data.b  (hidden) -> (none)", ".type  Opaque -> x"}},
		"the copy that kubectl keeps of a Secret": {"Secret", fields{"metadata": fields{"annotations": fields{lastAppliedAnnotation: "s1"}}},
			fields{"metadata": fields{}}, `{}`, []string{".metadata.annotations." + lastAppliedAnnotation + "  (hidden) -> (none)"}},
	} {
		t.Run(name, func(t *testing.T) {
			live := withFields(tc.kind, tc.live, setBy(fieldManagerName, apply, tc.managed))
			assert.Equal(t, tc.want, append([]string(nil), lines(compareFields(live, withFields(tc.kind, tc.stored)))...))
		})
	}
}

// A field that another one only begins with the name of is not within it.
func TestFieldChange_Within(t *testing.T) {
	label := compareFields(withFields("Pod", fields{"metadata": fields{"labels": fields{"app.kubernetes.io/name": "a"}}}),
		withFields("Pod", fields{"metadata": fields{"labels": fields{"app.kubernetes.io/name": "b"}}}))
	if assert.Len(t, label, 1) {
		assert.True(t, label[0].Within(".metadata.labels.app.kubernetes.io/name"))
		assert.True(t, label[0].Within(".metadata.labels"))
		assert.False(t, label[0].Within(".metadata.labels.app"))
	}
}

// Without the answer of the API server, only what the build sets is compared,
// and another form of a value is no change.
func TestCompareWanted(t *testing.T) {
	apply, update := metav1.ManagedFieldsOperationApply, metav1.ManagedFieldsOperationUpdate
	live := withFields("Pod", fields{"spec": fields{"replicas": int64(3), "timeout": "1m0s", "added": "x", "limits": fields{"cpu": "1"}}},
		setBy(fieldManagerName, apply, `{"f:spec":{"f:timeout":{},"f:limits":{"f:cpu":{}}}}`),
		setBy("kubectl", update, `{"f:spec":{"f:replicas":{},"f:added":{}}}`))
	build := withFields("Pod", fields{"spec": fields{"replicas": int64(2), "timeout": "60s", "gone": "y", "serviceAccount": "", "hostPID": false, "limits": fields{"cpu": "1000m"}}})
	assert.Equal(t, []string{".spec.gone  (none) -> y", ".spec.replicas  3 -> 2"}, lines(compareWanted(live, build)))

	secret := withFields("Secret", fields{"data": fields{"a": "czE="}}, setBy(fieldManagerName, apply, `{"f:stringData":{"f:a":{}}}`))
	assert.Empty(t, compareWanted(secret, withFields("Secret", fields{"stringData": fields{"a": "s1"}})))
	assert.Equal(t, []string{".data.a  changed"}, lines(compareWanted(secret, withFields("Secret", fields{"stringData": fields{"a": "s2"}}))))
}

func TestFieldsBeside(t *testing.T) {
	apply, update := metav1.ManagedFieldsOperationApply, metav1.ManagedFieldsOperationUpdate
	byCLI := func(raw string) metav1.ManagedFieldsEntry { return setBy(fieldManagerName, apply, raw) }
	dns := fields{"spec": fields{"ports": []any{fields{"port": int64(53), "name": "a", "protocol": "TCP"},
		fields{"port": int64(53), "name": "b", "protocol": "UDP"}}}}
	secret := fields{"data": fields{"a": "czE=", "b": "czI="}}
	for name, tc := range map[string]struct {
		live, build *unstructured.Unstructured
		want        []AppliedField
	}{
		"a port without its protocol is the one of TCP": {withFields("Service", dns, byCLI(portFields)),
			withFields("Service", fields{"spec": fields{"ports": []any{fields{"port": int64(53), "name": "a"}}}}),
			[]AppliedField{{Path: `.spec.ports[port=53,protocol="UDP"]`, Absent: true}}},
		"a whole list": {withFields("Service", dns, byCLI(portFields)), withFields("Service", nil),
			[]AppliedField{{Path: `.spec.ports[port=53,protocol="TCP"]`, Absent: true}, {Path: `.spec.ports[port=53,protocol="UDP"]`, Absent: true}}},
		"keys written as stringData": {withFields("Secret", secret, byCLI(`{"f:stringData":{"f:a":{},"f:b":{}}}`)),
			withFields("Secret", fields{"stringData": fields{"a": "s1"}}), []AppliedField{{Path: ".data.b", Absent: true}}},
		"one of them changed by hand": {withFields("Secret", secret, byCLI(`{"f:stringData":{"f:a":{},"f:b":{}}}`), setBy("kubectl-edit", update, `{"f:data":{"f:a":{}}}`)),
			withFields("Secret", fields{"stringData": fields{"a": "old", "b": "s2"}}), nil},
		"another form of a quantity": {withFields("Pod", fields{"spec": fields{"limits": fields{"cpu": "1"}}}, byCLI(`{"f:spec":{"f:limits":{"f:cpu":{}}}}`)),
			withFields("Pod", fields{"spec": fields{"limits": fields{"cpu": "1000m"}}}), nil},
		"text that reads like a quantity": {withFields("ConfigMap", fields{"data": fields{"v": "1"}}, byCLI(`{"f:data":{"f:v":{}}}`)),
			withFields("ConfigMap", fields{"data": fields{"v": "1.0"}}), []AppliedField{{Path: ".data.v"}}},
		"an empty object that others fill": {withFields("Pod", fields{"spec": fields{"x": fields{"a": "1"}}}, byCLI(`{"f:spec":{"f:x":{}}}`)),
			withFields("Pod", fields{"spec": fields{"x": fields{}}}), nil},
		"no managed fields":                  {withFields("ConfigMap", fields{"data": fields{"v": "1"}}), withFields("ConfigMap", nil), nil},
		"managed fields that cannot be read": {withFields("ConfigMap", fields{"data": fields{"v": "1"}}, byCLI(`{"a":{}}`)), withFields("ConfigMap", nil), nil},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, FieldsBeside(tc.live, tc.build))
		})
	}
}
