# Design

## Context

`checkToController` builds the app from its ModuleInstance and compares it with the running objects. The controller applies as the user `system:serviceaccount:<namespace>:<account>`, and as itself without an account. It applies a provider registration always as itself.

## Goals / Non-Goals

**Goals:** a move that would fail for a missing right is refused before the first write, with everything that is needed to repair it.

**Non-Goals:** granting a right. Who gives rights does it knowingly, with `kubectl apply`. Refusing for `list` and `watch`: the controller does not use them for hand edits yet.

## Research & Decisions

### How the rights are found out

**Options considered**:
1. Read the roles and bindings. It needs rights that few have, and misses other authorizers.
2. Ask the cluster with a `LocalSubjectAccessReview` for each right in a namespace and a `SubjectAccessReview` for the others.

**Decision**: 2. **Rationale**: the cluster gives the answer that it will give to the controller, and the role `admin` may ask for its namespace. Before the single rights the command asks once for all rights in the cluster, so an admin costs one request. Each question is asked for the kind; only when the answer is no, `get`, `patch` and `delete` are asked again for each object by name, so that a narrow role is not refused wrongly. The review names the groups that a token of the account carries. A kind that the cluster does not serve yet takes its resource from the CustomResourceDefinition of the app.

### The roles that an app brings

Kubernetes refuses an apply of a role whose rights the applier does not hold, also when the role does not change. Six of 23 first-party modules bring roles. The rights of a role of the app are asked one by one, `*` as `*`. For a role that is not of the app, such as `system:auth-delegator`, `bind` on that one name is asked and printed: it is smaller than the rules, stays right when the role changes, and can be written without reading the role. Who may only `escalate` a role of the app needs `bind` for its binding too. A ClusterRole that aggregates others needs `escalate`, because the cluster fills in its rights.

### What the YAML holds

**Decision**: a RoleBinding to `edit`, and a second role with what `edit` lacks. **Rationale**: a later version of the app then mostly works without new rights. Who wants it narrower changes the YAML. The second role always holds everything that `edit` lacks, and not only what is missing now: `kubectl apply` of a role replaces its rules, so a shorter one would take back what an earlier YAML gave. `edit` is read from the cluster, because clusters extend it. When it cannot be read, everything is written down: too much does no harm there, too little would. When the read of it gets no answer, the check has not passed, and nothing is printed.

**Names**: `<account>-edit`, and `<namespace>:<account>:<instance>` for the second role. No name of an instance, namespace or account holds a colon, so no two instances write the same role. In another namespace than that of the instance the first is `<namespace>:<account>-edit`. The controller's own account is written `<its namespace>:<account>` in each name.

### Standard output

The YAML goes there alone, so that `> rights.yaml` gives a file for `kubectl apply`. Each check goes to standard error, as before. The YAML is printed also when a missing right only warns, because the warning names a repair.

## Interfaces

```go
// package handoff
// Request gets: Rights func(yaml string), which is called at most once, with
// the YAML that gives the account what it lacks.

// package inventory
// ControllerRun gets: Account, the ServiceAccount of the controller's pods,
// and DefaultAccount, the one of --default-service-account. Both are empty
// when the Deployment was not read.

// package kubernetes
// Subject is a ServiceAccount.
type Subject struct{ Namespace, Name string }

// Right is one verb on one resource. Namespace is empty for the whole cluster,
// and Name for every object.
type Right struct{ Verb, Group, Resource, Subresource, Namespace, Name, NonResourceURL string }

// Allowed asks whether the subject holds the right.
func Allowed(ctx context.Context, client *Client, who Subject, right Right) (bool, error)
```

Example:

```text
$ opm instance handoff shop -n shop --to controller --service-account shop-applier > rights.yaml
[x] the controller runs
[x] the module is in the registry
[x] the app runs as the module describes it
[ ] shop-applier lacks rights that the controller needs
      deployments.apps, services in namespace shop: create, delete, get, list, patch, watch
      The YAML on standard output gives them. Apply it with kubectl, then repeat the command
Nothing was changed.
```

## Risks / Trade-offs

- [A right that only an admission webhook refuses] -> not seen here. The dry run of the comparison sees a part of them, and a failed move is taken back.
- [A ServiceAccount loses a right after the check] -> the same.
