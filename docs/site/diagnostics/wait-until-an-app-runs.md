---
title: "Wait until an app runs"
description: "opm instance apply returns when the cluster has accepted the change. With --wait it succeeds only when the app is healthy: what it waits for, when it ends early, what the errors mean, and what to do then."
type: how-to
weight: 34
---

`opm instance apply` and `opm module apply` return when the cluster has accepted the change. The app can still fail to start after that. Pass `--wait` in a script that must go on only when the app runs:

```bash
opm instance apply ./shop --wait --timeout 10m
```

The command exits 0 only when every object of the version that you applied is healthy at the same moment: the rollout of a workload is finished, a task has completed, a claim is bound. A workload without a readiness probe counts as ready as soon as its container runs, so give it a probe when the app needs time to start. Else it exits with an error that names the objects. The change stays in the cluster in both cases.

`--wait` works the same for an instance that `opm` manages and for one that the controller manages. `--timeout` bounds the wait, and the default is `5m0s`. Without `--wait`, nothing in the command looks at the health of the app.

## When the wait ends early

The wait ends at the first look that shows one of these two failures, because more waiting rarely helps:

| Reason | What happened |
| --- | --- |
| `JobFailed` | A task has used up its tries or its time |
| `ProgressDeadlineExceeded` | The rollout of a `Deployment` made no progress for its `progressDeadlineSeconds`, 10 minutes unless the module sets it |

```text
instance "shop" was applied but is not healthy: Job/shop-migrate in shop has failed (JobFailed)
The resources are in place. Inspect them with:
  opm instance status shop -n shop
A failed task that did not change does not run again at the next apply. Repair the cause, delete the task and apply again. This deletes the task and its pods, and no data of the app:
  kubectl delete job shop-migrate -n shop
```

An apply leaves a failed task as it is, so a second apply of the same version fails at once at the same task. Delete the task first, with the command of the message. For an instance of the controller with several tasks, the message leaves the name open, and the line above it names the task.

A task that sets `ttlSecondsAfterFinished` is different: the cluster deletes it some time after its end, so an apply takes it as finished when it is gone. To delete it does not run it again. Repair the cause, change something in the spec of the task, such as a variable, and apply that version. **Do this before the time to live is over:** when the cluster has deleted the failed task, `--wait` does not see it any more and the command can exit 0.

A rollout that was stuck already before the apply does not end the wait. You may have repaired the cause, such as a missing `Secret` or a full quota, and Kubernetes takes its report back only when the app is available. So the command waits until the app is healthy or the time is over. When the rollout moves on and gets stuck again, the wait ends. For an instance of the controller, it has to move on for 20 seconds first. With a `progressDeadlineSeconds` below that, the command can wait until the time is over.

The wait also ends early, with exit code 1, when it can no longer tell how your version does:

- Somebody applies another version, or deletes the instance, while the command waits.
- Somebody deletes an object of an instance that `opm` manages.
- The controller reports that it could not apply the version, or that the instance is suspended, also when somebody suspends its namespace while the command waits. The message says what suspends it. It also has the command that lets the controller go on, unless you may not read the namespace.

A slow or unsteady start does not end the wait. A container that crashes, or an image that cannot be pulled, counts as not ready yet, because both can still come right. So choose a `--timeout` that is long enough for a slow start and short enough for your script.

A controller older than 1.9.0 does not report `JobFailed`. For an instance that it manages, a failed task ends the wait when the time is over. It also looks less often: after a repair, the command can go on waiting until 30 seconds before the time is over, although the app runs already.

## When the time is over

The command exits 1 and names what is not healthy. When `opm` could not read an instance of the controller even once, it exits with the code of that failure, 3 for no connection or 4 for no permission. For an instance that the controller manages, it prints what the controller reported last:

```text
instance "shop" was applied but is not healthy: timed out after 5m0s
  0/1 objects ready: Deployment shop/shop-web (NotReady)
The change is written and the controller goes on with it. Look at it with:
  opm instance status shop -n shop
```

Then:

1. Run `opm instance status` as the message says, and `opm instance events`, to see what the objects wait for.
2. Repair the cause and apply again, or apply the version before. See above for a failed task.

## Instances that the controller manages

`opm` reads the report of the controller, not the objects. This leads to some messages of its own:

- **`nothing changed: asked the controller to look at the instance again`.** You applied a version that already runs. The last report can be half an hour old, so `opm` asks for a new one and counts only the answer. The controller renders the instance again for it. `opm` also asks once shortly before the time is over.
- **`the controller did not answer the request to look at the instance again`.** The controller does not run, is busy, or is older than 1.1.0.
- **`its spec was changed again while the command waited`.** Somebody else changed, suspended or moved the instance. The health of your version is then not known, and the command exits 1. An instance that `opm` manages has this message too, when somebody applies another version.
- **`the cluster refused the request to look at the instance again`.** You may not patch the `ModuleInstance`, or a policy of the cluster forbids it. The command exits 1, because an old report does not prove that the app runs now.

When you interrupt the command, it exits 1. The change is written, and the controller goes on with it.
