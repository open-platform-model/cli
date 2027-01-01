## Context

`ownership.CanDelete` of the library is asked before each delete. It now answers `marked-keep` for an object of the instance whose annotation `opmodel.dev/keep` is there and not `"false"`. `DeleteVerdict.Owned()` says that an object is the instance's own, whether it may be deleted or only the mark holds it.

## Decisions

### A marked object is a group of its own in the result

`DeleteResult.Marked` stands beside `Kept` (claims kept for lack of `--delete-data`) and `LeftBehind` (not deleted, and to look after). A marked claim is in `Marked` only, because `--delete-data` would not delete it.

Considered: reuse `Kept`. Its closing text offers `--delete-data`, which is wrong for a marked object.

### A marked claim never enters the prune

Without `--delete-data`, a stale claim is read before the prune. A marked one goes into `Removal.Marked`: it is printed as kept and not recorded.

Considered: hand it to the prune, which asks the verdict and skips it. If somebody removed the mark between the two reads, the prune would delete the disk although `--delete-data` is not set.

### Places that ask whose an object is use `Owned()`

`OwnedStale` (`--no-prune`), the new identity of a kept object and the replacement of a finished `Job` do not ask whether a delete is allowed for good. They ask `Owned()`.

### The uninstall looks at the mark before it removes finalizers

`opm controller uninstall --remove-finalizers` deletes the controller's Deployment first and stops when it stays, because a running controller puts the finalizers back. A marked Deployment stays too, so it stops there as well.

## Error handling

A kept object is no failure: exit code 0. An object that cannot be read is a failed delete, as before. No flag and no exit code is added.

## Example

```text
r:Deployment/club/guestbook-web    - deleted
r:Cluster/club/guestbook-db        = kept
Instance deleted

Kept 1 marked object. OPM no longer tracks it.
Applying the instance again takes it back. To delete it:
  kubectl delete clusters.postgresql.cnpg.io guestbook-db -n club
```
