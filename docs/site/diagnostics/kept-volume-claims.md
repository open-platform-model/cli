---
title: "Kept PersistentVolumeClaims"
description: "opm instance delete and the prune of apply keep PersistentVolumeClaims by default, and any object that is marked with opmodel.dev/keep: what the kept lines mean, which disks can still go with a deleted object, how to delete a claim, and what the controller does for the instances it manages."
type: how-to
weight: 29
---

For an instance that the CLI manages, `opm instance delete` and the prune of `opm instance apply` and `opm module apply` do not delete a PersistentVolumeClaim. Deleting a claim deletes the data on its volume under the usual reclaim policy, so `opm` does it only when you pass `--delete-data`.

Two things on this page are not covered by that rule. You can [mark any object to stay](#mark-an-object-to-stay). And a claim that OPM does not track [can go with the object it belongs to](#a-disk-that-goes-with-a-deleted-object), such as the disk of a database that an operator runs.

> [!WARNING]
> **The default changed after `v1.0.0-beta.10`**
>
> Releases up to `v1.0.0-beta.10` deleted a tracked PersistentVolumeClaim on `opm instance delete`, and pruned one that the module no longer rendered. Later releases keep it. A script that relied on delete or prune to remove claims must now pass `--delete-data`. Nothing else changes: the exit code of a run that keeps a claim is 0.

## The message

A kept claim is listed with the status `kept`, on an `INFO` line. It is not a warning and not an error.

`opm instance delete` lists each kept claim, deletes everything else, and prints the command that deletes each claim:

```text
INFO r:PersistentVolumeClaim/media/config                = kept
INFO r:Deployment/media/jellyfin                         - deleted
Instance deleted

Kept 1 PersistentVolumeClaim(s) and the data on them. OPM no longer tracks them.
Applying the instance again takes them back. To delete a claim and its data:
  kubectl delete pvc config -n media
To delete claims together with an instance, pass --delete-data.
```

`opm instance apply` and `opm module apply` list each stale claim that the prune kept:

```text
INFO keeping 1 stale PersistentVolumeClaim(s) and the data on them; pass --delete-data to prune them
INFO r:PersistentVolumeClaim/media/old-cache             = kept
Instance applied
```

With `--dry-run`, each command lists the same claims and says how many it would keep.

## What it means

The claim and its data are still in the cluster. The command did everything else it was asked to do and exited 0.

What happens to the claim next depends on the command:

| Command | The claim afterwards |
| --- | --- |
| `opm instance delete` | The `ModuleInstance` is deleted, so OPM no longer tracks the claim. No later `opm` command deletes it. If you apply the instance again, the apply takes the claim back and warns that it was not recorded. For a marked claim it prints one short line in place of the warning. |
| `opm instance apply`, `opm module apply` | The claim stays in the inventory of the instance. Every later apply lists it as kept again, until an apply with `--delete-data` prunes it or you delete the claim yourself. An apply drops a claim that is no longer in the cluster from the inventory and does not list it. A marked claim leaves the inventory at once, and `--delete-data` does not prune it. |

## Mark an object to stay

Set the annotation `opmodel.dev/keep` to `true` on an object, and OPM does not delete it: not when you delete the instance, and not when a new version of the module no longer has it. This works for every kind of object. A marked claim stays also with `--delete-data`, but not when [the object it belongs to](#a-disk-that-goes-with-a-deleted-object) is deleted.

Set the mark in the module, or on the object in the cluster:

```sh
kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true
```

When the controller applies the instance, do not set the mark in the files of the instance beside the values. The controller does not see it there, and `opm instance apply` stops before it changes anything.

A mark that you set by hand stays when you apply the instance again, also when the module sets the annotation to `false` or to another value. Then `kubectl annotate` needs `--overwrite`, because the object carries a value already. Only you take such a mark off again: remove the annotation, or set it to `false`. A mark that the module set goes when a new version of the module sets `false` or leaves the annotation out.

One case differs. When the module already marks the object `true` and you set `true` too, `kubectl` changes nothing, and Kubernetes does not record that you want the mark. A later version that says `false`, or no longer sets the mark, then takes it off. To hold the mark yourself, take it off and set it again.

One more thing takes a mark off without you: a finished `Job` that a new version of the module changes is deleted and created again, and the new one has the annotations of the module.

Do not set a mark while an apply of the same instance runs. `opm` reads each object shortly before it writes it. When the module sets the annotation to another value, that value replaces a mark that you set in between, and nothing tells you. The same happens to an older mark when `opm` cannot read the object at that moment and the module has a wrong value, such as `False`. After such an apply, look at the annotation of the object. A mark that you set at the moment of a delete can come too late as well.

The question before a delete names what stays, and the end of the output gives the command that deletes it:

```text
Marked to stay:
  Cluster/club/guestbook-db
Delete the resources for instance "guestbook" in namespace "club" (CRDs and Namespaces are left behind, the PersistentVolumeClaims it tracks are kept)? [y/N]: y
INFO r:ConfigMap/club/guestbook-page                   - deleted
INFO r:Cluster/club/guestbook-db                       = kept
Instance deleted

Kept 1 marked object. OPM no longer tracks it.
Applying the instance again takes it back. To delete it:
  kubectl delete clusters.postgresql.cnpg.io guestbook-db -n club
```

The printed `kubectl` commands act on the current context of `kubectl`. When `opm` used another cluster, by a flag, an environment variable or its config file, add `--context` or `--kubeconfig` to them.

When `opm instance apply` keeps a marked object that the module no longer has, OPM stops tracking it:

```text
INFO r:Secret/shop/key                                 = kept reason="marked with opmodel.dev/keep; no longer tracked"
```

OPM does not delete such an object later, also not when you take the mark off. When a version of the module has the object again, the apply takes it back.

The mark binds only OPM. `kubectl delete` still deletes the object, and deleting its Namespace deletes everything in it.

### A value that is not allowed

Only `true` and `false` are allowed, in small letters. Any other value keeps the object, because an object that stayed by mistake can be deleted later. `opm` warns once for each such object:

```text
WARN Cluster/club/guestbook-db: the annotation opmodel.dev/keep has the value "ture"; allowed are "true" and "false". The object is kept until it is corrected
```

When you marked the object yourself and only the module writes a wrong value, the warning says `has the value "False" in the module`, and your mark stays.

## A disk that goes with a deleted object

A claim can belong to another object. CloudNativePG, for example, makes the claim for the disk of each `Cluster`. The claim belongs to the `Cluster`, and Kubernetes deletes it, with its data, when the `Cluster` is deleted. The rule at the top of this page does not help there, because `opm` does not delete the claim itself.

**A mark on the claim does not help either:** Kubernetes does not know the mark. Mark the object that the claim belongs to.

The same holds for every other object that names a deleted object as its owner: Kubernetes deletes it, marked or not. For such an object `opm` does not say so, and lists a marked one as `kept`. An apply that drops both the owner and a marked claim does that for the claim too.

So the question before a delete names each claim that belongs directly to an object that is deleted:

```text
This disk claim goes too. It belongs to an object that is deleted:
  club/guestbook-db-1, belongs to Cluster/club/guestbook-db
To keep that object and what belongs to it, answer n, mark it, and run the delete again:
  kubectl annotate clusters.postgresql.cnpg.io guestbook-db -n club opmodel.dev/keep=true
Delete the resources for instance "guestbook" in namespace "club" (CRDs and Namespaces are left behind, the PersistentVolumeClaims it tracks are kept)? [y/N]:
```

With `--yes` nobody is asked. `opm` prints the same lines as warnings and deletes. `--dry-run` prints them too, so run it first.

An apply gives no such warning. When a new version of the module no longer has the object, `opm instance apply`, its dry run and `opm instance diff` say that the object is removed, but not that a claim goes with it. Mark the object before you apply a version without it.

> [!WARNING]
> **The list can miss a disk**
>
> `opm` finds a claim only when the claim itself names the deleted object as its owner. It does not find a claim that belongs to an object between the two, or data that an operator removes in its own way. For an object without a namespace, it looks only in the namespace of the instance. Mark the object that holds your data when you want to keep it.

`opm` needs the right to list claims for this. Without it, the question says `opm cannot tell which disk claims in namespace club go too`, with the reason, and is asked all the same.

## Causes and fixes

### You want to keep the data

Do nothing. To reuse the data, apply the instance again with a module that renders a claim of the same name.

### You want to delete the data with the instance

Pass `--delete-data` to `opm instance delete`. Without `--yes`, the confirmation prompt names every claim that the run deletes:

```text
--delete-data: these PersistentVolumeClaims and the data on them will be deleted:
  media/config
Delete the resources for instance "jellyfin" in namespace "media" (CRDs and Namespaces are left behind)? [y/N]:
```

`--yes` alone skips the prompt and still keeps the claims. Run the command with `--dry-run` first to see which claims a real run deletes.

### You already deleted the instance and want to delete a kept claim

Run the `kubectl delete pvc` command that the delete printed. `opm` has no record of the claim any more.

### A claim that the module no longer renders is listed on every apply

Run the apply once with `--delete-data`. It prunes every stale claim of the instance, also one that an earlier apply kept. `--delete-data` and `--no-prune` exclude each other.

## What the flag does not cover

- **Claims that a StatefulSet creates.** A StatefulSet creates one claim per replica from its `volumeClaimTemplates`. OPM does not track those claims, so `opm` never deletes them, with or without `--delete-data`. Kubernetes keeps them when the StatefulSet is deleted, unless the StatefulSet sets `persistentVolumeClaimRetentionPolicy`. Then they go with the StatefulSet, and the question names them. Delete them with `kubectl delete pvc`.
- **Controller-managed instances.** There the controller deletes, not `opm`, and `--delete-data` does not change what it does. See [Controller-managed instances](#controller-managed-instances).
- **Other kinds.** Without a mark, only a `PersistentVolumeClaim` of the core API group is kept. Namespaces and CustomResourceDefinitions are never deleted, and no flag changes that.
- **`opm controller uninstall`.** The controller module renders no claim, so uninstall has no claim to keep. It keeps a marked object, and its last line counts it.

## Controller-managed instances

For an instance that the controller manages, `opm instance delete` deletes only the `ModuleInstance`. The controller then removes what the instance tracks, or leaves it. What it does with PersistentVolumeClaims depends on the controller release.

### A controller without the field deletes claims

`spec.dataPolicy` is new in the controller. A controller released before the field deletes PersistentVolumeClaims and the data on them whenever `spec.prune` is set. Its `ModuleInstance` CRD has no `spec.dataPolicy` in its schema, and `opm` reads the field's absence there as "this controller deletes claims", whatever the instance carries.

To see the release of the controller that runs in a cluster, read the `Controller` column of the Platform:

```sh
kubectl get platform cluster
```

### A controller with the field keeps claims

A controller that has `spec.dataPolicy` reads two fields of the `ModuleInstance`:

| `spec.prune` | `spec.dataPolicy` | The controller on delete |
| --- | --- | --- |
| not set | any | Leaves every tracked resource running, claims included. |
| `true` | not set, or `Keep` | Deletes the tracked resources and keeps PersistentVolumeClaims and the data on them. |
| `true` | `Delete` | Deletes the tracked resources, PersistentVolumeClaims and the data on them included. |

From controller 1.8.0 on, the annotation `opmodel.dev/prune` on the namespace and a default of the controller can stand in for `spec.prune`, or overrule it. `status.prune` of the `ModuleInstance` holds the answer that counts, and `opm` goes by it. Claims still need `spec.dataPolicy: Delete`. See [Suspend or protect a namespace](/docs/operating/suspend-or-protect-a-namespace/).

The same holds for the prune of the controller: a claim that a new render no longer produces is kept unless `spec.dataPolicy` is `Delete`. A kept claim stays in the cluster and the controller no longer tracks it.

Only `Delete` makes the controller delete claims. `opm` shows the value as it is written; a value other than `Keep` and `Delete` is shown in quotes and read as `Keep`, which is also how the controller reads it.

To have such a controller delete the claims of an instance, set the field before you delete the instance. This needs a controller and CRDs that have the field:

```sh
kubectl patch moduleinstance jellyfin -n media --type=merge -p '{"spec":{"dataPolicy":"Delete"}}'
```

### A controller that is older than the mark deletes marked objects

The controller knows `opmodel.dev/keep` from version 1.7.0 on. An older controller deletes marked objects. For an instance with `spec.prune` set, `opm` compares the version that the `Platform` reports, and the question says it:

```text
The controller in this cluster (v1.6.0) does not know the mark opmodel.dev/keep and deletes marked objects too. To keep one, answer n and upgrade the controller first, or set spec.prune to false.
Marked, but this controller deletes them:
  Cluster/club/guestbook-db
```

When `opm` cannot read the version, it says from which version on a controller keeps a marked object:

```text
Marked to stay (a controller older than 1.7.0 deletes them, and their disk claims with them):
  Cluster/club/guestbook-db
```

When you apply a version that no longer has a marked object, `opm instance diff` and `opm instance apply --dry-run` say what this controller does with it. The apply itself does not. An older controller also writes the value of the module over a mark that you set by hand. So upgrade the controller before you set the first mark.

### What the confirmation prompt says

Before it asks, `opm instance delete` reads the `ModuleInstance`, with its `spec.prune`, its `status.prune`, its `spec.dataPolicy` and its inventory, and the resources that the inventory tracks. For a controller-managed instance it then checks that the controller is ready: it reads the four CRDs of the controller and the Deployment of its controller. A controller that is not ready, or that `opm` cannot read, ends the command with a refusal, before any question. From the `ModuleInstance` CRD that this check reads, `opm` also takes whether the controller has `spec.dataPolicy`.

When the controller deletes and the inventory tracks a PersistentVolumeClaim, the prompt says one of these:

| The cluster | The prompt says |
| --- | --- |
| The CRD has no `spec.dataPolicy` | The controller has no `spec.dataPolicy` and deletes the claims and the data on them. |
| `spec.dataPolicy` is `Delete` | The controller deletes the claims and the data on them. |
| The CRD has the field, and the value is `Keep`, not set, or unknown | The controller keeps the claims. One more sentence says that a controller older than its CRDs deletes them. |
| The CRD has no schema that `opm` can read | A controller with the field keeps the claims, an older one deletes them, and `opm` could not tell which runs. |

When marked objects stay, the prompt leaves them out: `the controller deletes its tracked resources (but not the 2 marked to stay)`. When `opm` cannot read the version of the controller, it says `(a controller from 1.7.0 on keeps the 2 marked to stay)`.

An instance that tracks no PersistentVolumeClaim gets no sentence about tracked claims. The lines about marked objects, and about a claim that goes with a deleted object, stand before these sentences.

When the instance was changed and the controller has not looked at it yet, the prompt says that the controller may delete the tracked resources.

On a controller without the field:

```text
This instance is controller-managed: spec.prune is set and the controller in this cluster has no spec.dataPolicy, so the controller deletes its tracked resources, PersistentVolumeClaims and the data on them included.
Delete the ModuleInstance for instance "jellyfin" in namespace "media"? [y/N]:
```

On a controller with the field, for an instance without `spec.dataPolicy`:

```text
This instance is controller-managed: spec.prune is set and spec.dataPolicy is not set, so the controller deletes its tracked resources and keeps PersistentVolumeClaims and the data on them.
The ModuleInstance CRD has spec.dataPolicy, but a controller older than its CRDs deletes the claims whatever the field says.
Delete the ModuleInstance for instance "jellyfin" in namespace "media"? [y/N]:
```

The second sentence is there because the CRDs can be newer than the controller that runs beside them: `opm controller install --crds-only` updates the CRDs alone. `opm instance delete` decides from the CRD only. It compares no controller release, because no release with the field existed to compare with when this was written. If you are not sure, read the running release with `kubectl get platform cluster` before you answer.

The opposite state, a controller that is newer than its CRDs, is not supported. In that state the CRD has no `spec.dataPolicy`, so the prompt says that the controller deletes the claims, while a controller with the field keeps them.

With `--yes` and with `--dry-run` there is no prompt; the same outcome is on the `INFO` line of the run. After a delete that may have kept claims, the closing output lists them with the `kubectl get pvc` and `kubectl delete pvc` commands. It does not say that the claims are still there: `opm` does not read them back.

### The flag does not change what the controller does

`--delete-data` steers only what `opm` itself deletes. On a controller-managed instance, `opm instance delete`, `opm instance apply` and `opm module apply` print a warning and go on as without the flag:

```text
WARN --delete-data does not change what the controller does with a controller-managed instance: a controller that has spec.dataPolicy keeps PersistentVolumeClaims unless that field of the ModuleInstance is Delete, and an older controller deletes them
```

### A forced recreate deletes a claim under any data policy

`spec.dataPolicy` covers pruning and deletion only. With `spec.rollout.forceConflicts` set, an apply that the API server refuses as a change to an immutable field makes the controller delete the object and create it again. This includes a PersistentVolumeClaim, for example when a new module version changes its `storageClassName` or `accessModes`, and the data on the old claim is lost, with `Keep` too. A controller from 1.7.0 on does not do this to an object that is [marked to stay](#mark-an-object-to-stay): it refuses the apply. Without a mark, do not set `spec.rollout.forceConflicts` on an instance whose claims hold data that you need.
