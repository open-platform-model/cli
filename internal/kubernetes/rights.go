package kubernetes

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	authorizationv1 "k8s.io/api/authorization/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// rightsInParallel bounds the questions about rights that are open at once.
const rightsInParallel = 16

// Subject is a ServiceAccount.
type Subject struct{ Namespace, Name string }

// Right is one verb on one resource. Namespace is empty for the whole cluster,
// and Name for every object. NonResourceURL takes the place of all but the
// verb.
type Right struct{ Verb, Group, Resource, Subresource, Namespace, Name, NonResourceURL string }

// Allowed asks the cluster whether the subject holds the right. It tells the
// subject apart as the API server does for a token of that ServiceAccount.
func Allowed(ctx context.Context, client *Client, who Subject, right Right) (bool, error) {
	spec := authorizationv1.SubjectAccessReviewSpec{
		User:   fmt.Sprintf("system:serviceaccount:%s:%s", who.Namespace, who.Name),
		Groups: []string{"system:serviceaccounts", "system:serviceaccounts:" + who.Namespace, "system:authenticated"},
	}
	if right.NonResourceURL != "" {
		spec.NonResourceAttributes = &authorizationv1.NonResourceAttributes{Path: right.NonResourceURL, Verb: right.Verb}
	} else {
		spec.ResourceAttributes = &authorizationv1.ResourceAttributes{
			Verb: right.Verb, Group: right.Group, Resource: right.Resource, Subresource: right.Subresource,
			Namespace: right.Namespace, Name: right.Name,
		}
	}
	reviews := client.Clientset.AuthorizationV1()
	if right.Namespace == "" {
		review, err := reviews.SubjectAccessReviews().Create(ctx, &authorizationv1.SubjectAccessReview{Spec: spec}, metav1.CreateOptions{})
		if err != nil {
			return false, err
		}
		return review.Status.Allowed, nil
	}
	review, err := reviews.LocalSubjectAccessReviews(right.Namespace).Create(ctx, &authorizationv1.LocalSubjectAccessReview{
		ObjectMeta: metav1.ObjectMeta{Namespace: right.Namespace}, Spec: spec,
	}, metav1.CreateOptions{})
	if err != nil {
		return false, err
	}
	return review.Status.Allowed, nil
}

// Holding is what the cluster says about one right of a subject.
type Holding int

const (
	// RightUnknown: the caller may not ask.
	RightUnknown Holding = iota
	RightDenied
	RightHeld
)

// Holdings remembers which rights a subject holds.
type Holdings struct {
	client *Client
	who    Subject
	known  map[Right]Holding
	// all says that the subject holds every right on every resource.
	all bool
	// closed are the namespaces that the caller may not ask about.
	closed map[string]bool
}

// NewHoldings asks first whether the subject may do everything, which makes
// the other questions unnecessary.
func NewHoldings(ctx context.Context, client *Client, who Subject) (*Holdings, error) {
	h := &Holdings{client: client, who: who, known: map[Right]Holding{}, closed: map[string]bool{}}
	everything := Right{Verb: "*", Group: "*", Resource: "*"}
	if err := h.Learn(ctx, everything); err != nil {
		return nil, err
	}
	h.all = h.known[everything] == RightHeld
	return h, nil
}

// Of says what is known about right, after Learn.
func (h *Holdings) Of(right Right) Holding {
	if h.all && right.NonResourceURL == "" {
		return RightHeld
	}
	return h.known[right]
}

// Learn asks for the rights that are not known yet. Only a request that got no
// answer is an error; a refusal leaves the right unknown.
func (h *Holdings) Learn(ctx context.Context, rights ...Right) error {
	var open []Right
	for _, r := range rights {
		if _, asked := h.known[r]; asked || (h.all && r.NonResourceURL == "") {
			continue
		}
		h.known[r] = RightUnknown
		open = append(open, r)
	}
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		first error
		slots = make(chan struct{}, rightsInParallel)
	)
	for _, r := range open {
		slots <- struct{}{}
		mu.Lock()
		skip := h.closed[r.Namespace] || first != nil
		mu.Unlock()
		if skip {
			<-slots
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			held, err := Allowed(ctx, h.client, h.who, r)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case apierrors.IsForbidden(err):
				h.closed[r.Namespace] = true
			case err != nil && first == nil:
				first = fmt.Errorf("asking what %s may do: %w", h.who.Name, err)
			case err == nil && held:
				h.known[r] = RightHeld
			case err == nil:
				h.known[r] = RightDenied
			}
		})
	}
	wg.Wait()
	return first
}

// RightsOf are the rights that rules give in namespace, or in the whole
// cluster when it is empty. A "*" stays one.
func RightsOf(rules []rbacv1.PolicyRule, namespace string) []Right {
	var rights []Right
	for i := range rules {
		rule := &rules[i]
		names := rule.ResourceNames
		if len(names) == 0 {
			names = []string{""}
		}
		for _, verb := range rule.Verbs {
			for _, url := range rule.NonResourceURLs {
				rights = append(rights, Right{Verb: verb, NonResourceURL: url})
			}
			for _, group := range rule.APIGroups {
				for _, full := range rule.Resources {
					resource, sub, _ := strings.Cut(full, "/")
					for _, name := range names {
						rights = append(rights, Right{
							Verb: verb, Group: group, Resource: resource, Subresource: sub, Namespace: namespace, Name: name,
						})
					}
				}
			}
		}
	}
	return rights
}

// Gives reports whether rules give the right, as RBAC decides it. It does not
// look at the namespace.
func Gives(rules []rbacv1.PolicyRule, right Right) bool {
	has := func(list []string, want string) bool {
		return slices.Contains(list, "*") || slices.Contains(list, want)
	}
	resource := right.Resource
	if right.Subresource != "" {
		resource += "/" + right.Subresource
	}
	return slices.ContainsFunc(rules, func(rule rbacv1.PolicyRule) bool {
		switch {
		case !has(rule.Verbs, right.Verb):
			return false
		case right.NonResourceURL != "":
			return has(rule.NonResourceURLs, right.NonResourceURL)
		case !has(rule.APIGroups, right.Group):
			return false
		case !has(rule.Resources, resource) && (right.Subresource == "" || !slices.Contains(rule.Resources, "*/"+right.Subresource)):
			return false
		}
		return len(rule.ResourceNames) == 0 || (right.Name != "" && slices.Contains(rule.ResourceNames, right.Name))
	})
}
