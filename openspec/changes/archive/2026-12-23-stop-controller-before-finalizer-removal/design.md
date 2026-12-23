## Context

The controller adds its cleanup finalizer to every controller-owned instance on each reconcile. Removing the finalizer is only safe once no controller runs.

Command: `opm controller uninstall [--remove-finalizers] [--timeout <duration>]`. `--timeout` defaults to 5m and is used only with `--remove-finalizers`. The command has no dry run.

Order with `--remove-finalizers`: read the record, list the instances (fail closed), read the recorded objects, delete the controller Deployment, wait for it and its pods, list the instances again, remove the finalizers, delete the other objects, delete the record.

## Research & Decisions

### How to find the controller's pods

**Context**: a re-run after a timeout can find the Deployment gone while a pod still runs, so there is no selector to read.
**Options considered**:
1. The Deployment's selector: not there once the Deployment is gone.
2. Pods of `opm-system` owned by a ReplicaSet named `opm-controller-manager-<pod-template-hash>`: works with and without the Deployment.
**Decision**: option 2.
**Rationale**: it names exactly the Deployment's pods and needs no other read.

### A Deployment uninstall does not delete

**Context**: the delete verdict can leave the Deployment behind, or the record may not list it. The controller then keeps running.
**Decision**: refuse with exit 2 and change no instance.
**Rationale**: removing finalizers would repeat the bug, and waiting would only run out the time.

## Error handling

| Case | Exit | Message |
| --- | --- | --- |
| Controller still there after `--timeout` | 1 | names what is still there, says no instance was changed, says to run again |
| Deployment cannot be read | by the API error (4 for Forbidden) | the read error; no instance is changed |
| Deployment left behind or not recorded | 2 | names the Deployment and the reason, says to delete it and run again |

## Risks

A pod that cannot terminate (a lost node) holds the command until the pod is removed by hand. That is intended: its controller may still write.
