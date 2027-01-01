package inventory

import (
	"context"
	"errors"
	"fmt"

	"github.com/open-platform-model/cli/internal/kubernetes"
)

// ErrOwnerChanged is wrapped by the error of a write that stopped because the
// instance has another owner than the writer took it for. Nothing was written
// then.
var ErrOwnerChanged = errors.New("the instance has another owner now")

// OwnerChangedError is ErrOwnerChanged with the instance as it is now.
type OwnerChangedError struct{ Now *Record }

func (e *OwnerChangedError) Error() string {
	who := "the controller"
	if ResolveOwnership(e.Now) == ModeCLIExecutor {
		who = "the CLI"
	}
	return fmt.Sprintf("%s looks after %s now", who, e.Now.Name)
}

func (e *OwnerChangedError) Unwrap() error { return ErrOwnerChanged }

// CheckOwner reads the instance, and is an *OwnerChangedError when owner does
// not have it. An instance without a record has no other owner.
func CheckOwner(ctx context.Context, client *kubernetes.Client, name, namespace, owner string) error {
	_, err := ownedBy(ctx, client, name, namespace, owner)
	return err
}

func ownedBy(ctx context.Context, client *kubernetes.Client, name, namespace, owner string) (*Record, error) {
	now, err := GetRecord(ctx, client, name, namespace)
	if err != nil {
		return nil, err
	}
	if now != nil && ResolveOwnership(now) != ResolveOwnership(&Record{Owner: owner}) {
		return nil, &OwnerChangedError{Now: now}
	}
	return now, nil
}
