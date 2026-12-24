## Why

An apply that fails part way writes no record. The objects it created are then unknown to `status`, `list` and `delete`, and they keep running. The same happens when a signal stops the apply. Several other cluster paths of apply end with output that does not say what happened, or refuse a user who has the rights to apply.

## What Changes

- A failed or interrupted apply records what it applied, on top of what the record held. It prunes nothing and exits with failure.
- `--no-prune` keeps the skipped objects in the record.
- An empty values map is recorded without an error on a later apply.
- Each refused object is reported once. A missing namespace and a change that Kubernetes forbids get one short line with the command that solves it.
- Apply names each object it prunes, and one closing line says what happened. A dry run says what would happen.
- A user who may not read CustomResourceDefinitions can apply. `--rbac` grants the two reads that apply and delete use.

SemVer: PATCH.

## User stories

- As a user of the CLI, I want a failed apply to stay visible to `delete`, so that nothing runs that I cannot find.
- As a user with rights in one namespace, I want to apply, so that I do not need cluster rights.
- As a user, I want apply to say what it removed, so that a deletion is never silent.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-pruning`: the record of an unfinished apply, `--no-prune`, and the output of an apply.
- `deploy`: a failed CustomResourceDefinition wait records what was applied.
- `instance-inventory`: an empty values map.
- `apply-preflight-gates`: the CRD gates for a user who may not read CustomResourceDefinitions.
- `controller-lifecycle`: the rules of `opm-cli-user`.

## Impact

`internal/workflow/apply`, `internal/kubernetes`, `internal/inventory`, `internal/controller` and `docs/site`. No new flag.
