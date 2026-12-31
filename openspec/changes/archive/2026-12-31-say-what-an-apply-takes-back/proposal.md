# Proposal

## Why

`opm instance apply` takes back a list entry that `kubectl` changed when the cluster refuses the apply because of it. `--dry-run` and `opm instance diff` still report that apply as refused, so they say the opposite of what the apply does.

## What Changes

- `opm instance apply --dry-run` and `opm module apply --dry-run` say which fields the apply would take back and from whom, and exit 0 when nothing else is wrong.
- `opm instance diff` says the same in place of `apply would be refused`. For an instance of the controller it says that the controller takes the field back, and from which controller version on.
- Both say that the rest of such an object is not checked, because the cluster stops at the first refusal.
- When another program owns the entry, both keep the refusal and name the program and the field.

Neither writes anything to the cluster.

SemVer: PATCH. No command, flag or exit code is new. A dry run of an apply that goes through now exits 0 where it exited 1.

## User stories

- As an operator, I want the dry run to tell me what a real apply does, so that I can trust it before I change production.
- As an operator, I want the diff to name what was changed by hand and will go away.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `apply-preflight-gates`: the dry run says what the apply takes back.
- `inst-commands`: the diff says it too.

## Impact

`internal/kubernetes`, `internal/workflow/apply`, `internal/cmd/instance`.
