## Why

Two applies of one instance at the same moment could both succeed and leave an object that no record listed. No later apply or delete removed it. A delete that ran beside an apply had the same gap.

## What Changes

- The apply writes the record only over an inventory it has seen. When another command wrote it in between, the record becomes the union of both.
- If the other command applied another render or did not finish, the apply exits 1 and says to run it again. Two applies of the same render both succeed.
- `opm instance delete` and `opm controller uninstall` keep a record that another command wrote while they ran.
- An apply stops when a finalizer holds the deleted record of the instance.

SemVer: PATCH.

## User stories

- As a user, I want every object that opm installs on record, so that a later delete removes all of them.

## Enhancement

None.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `instance-inventory`: how the record is written.
- `deploy`: when a delete removes the record.

## Impact

`internal/inventory`, `internal/workflow/apply` and `internal/cmd/instance`.
