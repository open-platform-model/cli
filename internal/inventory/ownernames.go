package inventory

import (
	"context"
	"errors"
	"strings"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// OwnerNamer puts namespace and name where the library's ownership messages
// name an instance by its UUID, which no user can look up. It reads the
// ModuleInstances once, at the first message, across the cluster, or only of
// its namespace when the caller may not list everywhere. An instance it does
// not find keeps its UUID. The UUID of an adopt annotation to set is never
// replaced: that value is a UUID.
type OwnerNamer struct {
	client    *kubernetes.Client
	namespace string
	read      bool
	records   []*Record
}

// NewOwnerNamer names the owners of objects that an instance in namespace
// works on. It reads nothing yet.
func NewOwnerNamer(client *kubernetes.Client, namespace string) *OwnerNamer {
	return &OwnerNamer{client: client, namespace: namespace}
}

// Name is message with every instance it can find named.
func (n *OwnerNamer) Name(ctx context.Context, message string) string {
	if !strings.Contains(message, "module instance ") && !strings.Contains(message, "another instance (") {
		return message
	}
	if !n.read {
		n.read = true
		records, err := ListRecords(ctx, n.client, "")
		if err != nil {
			records, err = ListRecords(ctx, n.client, n.namespace)
		}
		if err == nil {
			n.records = records
		}
	}
	for _, r := range n.records {
		if r.InstanceUUID == "" {
			continue
		}
		name := r.Namespace + "/" + r.Name
		message = strings.ReplaceAll(message, "module instance "+r.InstanceUUID, "instance "+name)
		message = strings.ReplaceAll(message, "("+r.InstanceUUID+")", "("+name+")")
	}
	return message
}

// Guard names the owners in every message of an apply guard's answer: the let
// go entries of result and the refused ones of err.
func (n *OwnerNamer) Guard(ctx context.Context, result *GuardResult, err error) {
	for i := range result.LetGo {
		result.LetGo[i].Message = n.Name(ctx, result.LetGo[i].Message)
	}
	var refusal *GuardRefusalError
	if errors.As(err, &refusal) {
		for i := range refusal.Refused {
			refusal.Refused[i].Message = n.Name(ctx, refusal.Refused[i].Message)
		}
	}
}
