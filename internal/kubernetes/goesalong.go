package kubernetes

import (
	"context"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// DeleteSplit is what a delete does with the objects that were read for it.
type DeleteSplit struct {
	// Going are deleted, Marked are kept by their keep annotation, and Staying
	// are kept for another reason.
	Going, Marked, Staying []*unstructured.Unstructured
}

// JudgeDelete splits live by the verdict that the delete of the instance uuid,
// known before as previous, asks. It sends no request.
func JudgeDelete(_ []*unstructured.Unstructured, _, _ string, _ bool) DeleteSplit {
	return DeleteSplit{}
}

// OwnedClaim is a PersistentVolumeClaim that goes with its owner.
type OwnedClaim struct {
	Namespace, Name string
	// Owners are its owners that go.
	Owners []*unstructured.Unstructured
	// AlsoOwnedBy are its owners outside the instance, as "Kind/name".
	AlsoOwnedBy []string
}

// UnreadClaims is a namespace whose claims could not be listed.
type UnreadClaims struct {
	Namespace string
	Err       error
}

// OwnedClaims lists the claims that belong directly to an object of going and
// to none of staying.
func OwnedClaims(_ context.Context, _ *Client, _ string, _, _ []*unstructured.Unstructured) ([]OwnedClaim, []UnreadClaims) {
	return nil, nil
}
