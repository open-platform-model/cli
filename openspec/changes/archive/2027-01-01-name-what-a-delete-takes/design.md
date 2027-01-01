## Context

`opm instance delete` reads the record and every tracked object before it asks. `kubernetes.JudgeLive` gives the delete verdict of the library for an object that was read. A `PersistentVolumeClaim` names its owners in `metadata.ownerReferences`.

## Decisions

### The question asks the rule that the delete asks

`kubernetes.JudgeDelete` splits the objects that were read into those that go, those that are marked, and those that stay for another reason. It uses the verdict of the library and sends no request, so the question cannot say something else than the delete does.

Considered: a dry run of the whole deletion plan before the question. It reads each object a second time.

### A claim is named when the delete removes its last owner in the app

`kubernetes.OwnedClaims` lists the claims in the namespaces of the objects that go, and compares the owners by UID. A claim is named when one owner goes and no other owner is an object of the app that stays. An owner outside the app cannot be judged: the claim is named, and its line says that it also belongs to that object and stays as long as that is there. A warning too many costs a look, one too few costs a disk.

The lookup goes one step: claims that belong to an object which belongs to a deleted object are not found. For an object without a namespace, only the claims in the namespace of the instance are looked at. So the question never says that the list is complete.

A marked claim whose owner goes is named as going, and not as staying: Kubernetes does not know the mark.

### An object that could not be read

`opm` does not delete an object it could not read, so for an instance of the CLI it counts as staying. The controller reads with its own rights and does delete it, so there its claims are found by the kind and the name of the owner.

### The version of the controller decides, not its CRD

`Platform.status.controllerVersion` is compared with the constant `KeepMarkSince`, MAJOR.MINOR only. CRDs can be newer than the controller. When the version cannot be read, the output names the version from which a controller keeps a marked object, and claims nothing about this one.

### Lines, not one long text

The lines are built once. The question prints them before it asks. `--yes` and `--dry-run` print each as a warning, without the words "answer n".

## Error handling

A failed read of the claims or of the `Platform` never stops the delete. A failed read of the claims is said, because the user cannot know otherwise.

## Example

```text
$ opm instance delete guestbook -n club
This disk claim goes too. It belongs to an object that is deleted:
  club/guestbook-db-1, belongs to Cluster/club/guestbook-db
To keep that object and what belongs to it, answer n, mark it, and run the delete again:
  kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true
Delete the resources for instance "guestbook" in namespace "club" (CRDs and Namespaces are left behind, the PersistentVolumeClaims it tracks are kept)? [y/N]:
```
