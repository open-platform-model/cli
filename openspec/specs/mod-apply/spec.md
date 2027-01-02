## Purpose

Defines the behavior of the `opm module apply` (alias `opm mod apply`) subcommand, which deploys a module package to a Kubernetes cluster via the synthetic-instance flow. The subcommand reuses the same render/apply pipeline as `opm instance apply`, with module-directory-specific inputs (values, synthetic name/namespace) and module-directory provenance recorded in the inventory.

## Requirements

### Requirement: Instance identity is derived in CUE, not the CLI

The synthetic instance's `metadata.uuid` SHALL be computed by the catalog's CUE schema (`SHA1(OPMNamespace, "<moduleUUID>:<name>:<namespace>")`) and SHALL NOT be generated, randomized, or persisted by the CLI itself. The CLI SHALL read the computed UUID from the rendered `ModuleInstance` and use it as the `instanceID` passed to the apply workflow. <!-- Was: synthetic release, ModuleRelease, releaseID (enhancement 0002: hard rename with no alias window; instance files are `instance.cue`) -->

#### Scenario: Stable UUID across runs

- **WHEN** the user runs `opm module apply ./foo` twice with identical inputs
- **THEN** both invocations SHALL produce the same instance UUID
- **AND** SHALL access the same inventory record

### Requirement: Inventory ChangeDescriptor reflects module-directory provenance

When the subcommand writes an inventory record, the embedded `ChangeDescriptor` SHALL record:
- `Path`: the absolute path of the module directory.
- `Local`: `true` (the module was loaded from disk, not from a registry).
- `Version`: the module's `metadata.version` value as decoded, which MAY be empty during local development.

#### Scenario: Inventory records module-directory path

- **WHEN** the user runs `opm module apply /workspace/my-module`
- **AND** the apply succeeds
- **THEN** the inventory record SHALL record `Path = "/workspace/my-module"`
- **AND** SHALL record `Local = true`

### Requirement: Apply log surfaces the synthetic instance name

The subcommand SHALL log the resolved synthetic instance name (including the default `<module>-debug` suffix when applicable) prominently in the apply summary so the operator can recognise a synthetic-instance deployment in command-line scrollback or CI logs. <!-- Was: synthetic release name (enhancement 0002, "The instance-file naming convention moves: `release.cue` → `instance.cue`") -->

#### Scenario: Synthetic instance name in apply log

- **WHEN** the user runs `opm module apply ./my-module` against a cluster
- **THEN** the apply log SHALL include a line identifying the instance as `my-module-debug` (or the user-provided `--name` value)

### Requirement: Failures surface validation errors before any cluster contact

The subcommand SHALL validate and synthesize the `#ModuleInstance` before opening any connection to the Kubernetes cluster. Render-time errors SHALL exit with the validation-error exit code and SHALL NOT contact the apiserver. <!-- Was: #ModuleRelease (enhancement 0002, "Hard rename, no alias window; `semver: major` (resolves OQ3, OQ4)") -->

#### Scenario: Synthesis failure exits before cluster contact

- **WHEN** the module is missing a required `cue.mod/module.cue` catalog dependency
- **AND** the user runs `opm module apply ./broken-module`
- **THEN** the subcommand SHALL exit with the validation-error exit code
- **AND** SHALL NOT issue any apiserver requests

### Requirement: The `module apply` subcommand accepts an optional module-package directory and deploys the synthesized `#ModuleInstance`

The CLI SHALL provide a `module apply` subcommand (with alias `mod apply`) under the `module` command group that accepts an optional positional argument (the module-package directory, defaulting to `"."`) and deploys the synthesized `#ModuleInstance` to a Kubernetes cluster. <!-- Was: synthetic release flow / #ModuleRelease (enhancement 0002, "Hard rename, no alias window; `semver: major` (resolves OQ3, OQ4)") -->

#### Scenario: Default to current directory

- **WHEN** the user runs `opm module apply` with no positional argument from inside a module package directory
- **THEN** the subcommand SHALL synthesize a `#ModuleInstance` from that directory and apply the result to the cluster

### Requirement: The `module apply` subcommand accepts only directory inputs

The subcommand SHALL accept only directory inputs. <!-- Was: synthetic release flow / #ModuleRelease (enhancement 0002, "Hard rename, no alias window; `semver: major` (resolves OQ3, OQ4)") -->
(Requirement: The `module apply` subcommand accepts an optional module-package directory and deploys the synthesized `#ModuleInstance`)

#### Scenario: File argument rejected

- **WHEN** the user runs `opm module apply ./my-module/module.cue`
- **THEN** the subcommand SHALL return an error stating that `module apply` expects a directory
- **AND** SHALL point the user to `opm instance apply <file>` for instance files

### Requirement: The `module apply` subcommand produces the same cluster-side effects as `opm instance apply` after the render stage

The subcommand SHALL produce the same cluster-side effects as `opm instance apply` after the render stage: server-side apply of all rendered resources, inventory record read/write keyed on the instance UUID, stale-resource pruning, ownership checks, and dry-run support. <!-- Was: opm release apply, release UUID -->
(Requirement: The `module apply` subcommand accepts an optional module-package directory and deploys the synthesized `#ModuleInstance`)

#### Scenario: Dry-run is one of the cluster-side effects

- **WHEN** the user runs `opm module apply ./my-module --dry-run`
- **THEN** the subcommand SHALL perform a server-side dry-run apply
- **AND** SHALL NOT write or modify any inventory record
- **AND** SHALL NOT prune any resources
- **AND** SHALL log a summary of resources that would be applied

### Requirement: `opm module apply` accepts the flags `-f` and `--platform`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `-f`, `--values` | repeatable string | empty | Values files overriding the module's `debugValues` |
| `--platform` | string | resolved by precedence | Platform module directory override |

#### Scenario: Values files override debugValues

- **WHEN** the user runs `opm module apply ./my-module -f overrides.cue`
- **THEN** the subcommand SHALL use `overrides.cue` as the source of values
- **AND** SHALL NOT fall back to the module's `debugValues`

### Requirement: `opm module apply` accepts the flags `--name` and `-n`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--name` | string | `<module>-debug` | Synthetic `metadata.name` override |
| `-n`, `--namespace` | string | from config | Target namespace (also propagates to synthetic `metadata.namespace`) |

#### Scenario: Namespace flag participates in instance identity

- **WHEN** the user runs `opm module apply ./foo -n staging`
- **AND** the user later runs `opm module apply ./foo -n production`
- **THEN** the two invocations SHALL produce two distinct instance UUIDs
- **AND** SHALL write two independent inventory records in their respective namespaces

#### Scenario: Name flag participates in instance identity

- **WHEN** the user runs `opm module apply ./foo --name myapp`
- **AND** the user later runs `opm module apply ./foo` (no `--name`)
- **THEN** the two invocations SHALL produce two distinct instance UUIDs
- **AND** SHALL not interfere with each other's inventory

### Requirement: `opm module apply` accepts the flags `--kubeconfig`, `--context` and `--dry-run`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--kubeconfig` | string | from env/config | Path to kubeconfig file |
| `--context` | string | current-context | Kubernetes context to use |
| `--dry-run` | bool | false | Server-side dry-run; no cluster changes |

#### Scenario: Dry-run makes no cluster changes

- **WHEN** the user runs `opm module apply ./my-module --dry-run`
- **THEN** the subcommand SHALL perform a server-side dry-run apply
- **AND** SHALL NOT write or modify any inventory record
- **AND** SHALL NOT prune any resources
- **AND** SHALL log a summary of resources that would be applied

### Requirement: `opm module apply` accepts the flags `--create-namespace`, `--no-prune` and `--force`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--create-namespace` | bool | false | Create the target namespace if it does not exist |
| `--no-prune` | bool | false | Skip pruning of stale resources |
| `--force` | bool | false | Allow a 0-resource render to prune previously tracked resources |

#### Scenario: Create-namespace auto-creates the target namespace

- **WHEN** the user runs `opm module apply ./my-module -n new-ns --create-namespace`
- **AND** namespace `new-ns` does not exist
- **THEN** the subcommand SHALL create the `new-ns` namespace before applying resources

#### Scenario: No-prune preserves stale resources

- **WHEN** a previous inventory recorded resources that are no longer rendered
- **AND** the user runs `opm module apply ./my-module --no-prune`
- **THEN** the stale resources SHALL be left in the cluster
- **AND** the inventory SHALL still be updated to reflect the new resource set

#### Scenario: Force allows 0-resource render to prune all

- **WHEN** a previous inventory has N>0 entries
- **AND** the user runs `opm module apply ./my-module` with a module that now renders 0 resources
- **AND** `--force` is NOT provided
- **THEN** the subcommand SHALL refuse to proceed and SHALL return an error explaining the situation
- **WHEN** the same conditions hold and `--force` IS provided
- **THEN** the subcommand SHALL prune all previously tracked resources

### Requirement: `opm module apply` accepts the flag `--wait`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--wait` | bool | false | After a successful apply and inventory write, block until every applied resource is healthy; for a controller-managed instance, until the controller reports the instance healthy; ignored on `--dry-run` |

#### Scenario: Wait blocks until the applied resources are healthy

- **WHEN** the user runs `opm module apply ./my-module --wait` against a CLI-managed instance
- **THEN** after the apply and inventory write the subcommand SHALL poll every applied resource until each is healthy per the library's `health.IsHealthy(health.Evaluate(...))` from `opm/k8s/health`
- **AND** SHALL print a success line and exit 0 once all are healthy
- **WHEN** `--timeout` elapses first, or an applied resource has disappeared
- **THEN** the subcommand SHALL exit non-zero with an error that lists the resources not yet healthy
- **AND** the applied resources and the inventory SHALL be left in place

#### Scenario: Wait is skipped on dry-run

- **WHEN** the user runs `opm module apply ./my-module --wait --dry-run`
- **THEN** the subcommand SHALL NOT poll the cluster for readiness

### Requirement: `opm module apply` accepts the flag `--timeout`

The `module apply` subcommand SHALL accept the following flags with the listed behavior:

| Flag | Type | Default | Behavior |
| --- | --- | --- | --- |
| `--timeout` | duration | 5m | Bound on the CustomResourceDefinition establish wait, counted from the start of the apply; on the `--wait` readiness wait, which gets a full `--timeout` of its own; and, for a controller-managed instance, on the wait for the controller, which covers the reconcile and, with `--wait`, the health together |

#### Scenario: The timeout bounds the readiness wait

- **WHEN** the user runs `opm module apply ./my-module --wait` against a CLI-managed instance
- **THEN** after the apply and inventory write the subcommand SHALL poll every applied resource until each is healthy per the library's `health.IsHealthy(health.Evaluate(...))` from `opm/k8s/health`
- **AND** SHALL print a success line and exit 0 once all are healthy
- **WHEN** `--timeout` elapses first, or an applied resource has disappeared
- **THEN** the subcommand SHALL exit non-zero with an error that lists the resources not yet healthy
- **AND** the applied resources and the inventory SHALL be left in place

### Requirement: The wait for the applied resources ends at once at a failure

With `--wait`, `opm instance apply` and `opm module apply` of a CLI-managed instance SHALL exit 1 as soon as a resource has failed by the library's `health.Failed`: a Job that ended in failure, or a Deployment past its progress deadline. The error SHALL name every resource that has failed by then, each with its reason (`JobFailed` or `ProgressDeadlineExceeded`).

#### Scenario: A task fails

- **WHEN** an applied Job gets the condition `Failed=True` while another resource is not healthy yet
- **THEN** the command exits 1 at the next look, names the Job and `JobFailed`, and does not wait for `--timeout`

#### Scenario: A rollout is stuck

- **WHEN** an applied Deployment that observed its generation reports `Progressing=False` with reason `ProgressDeadlineExceeded`, and an earlier look of this wait found it without that report
- **THEN** the command exits 1 at the next look and names the Deployment and `ProgressDeadlineExceeded`

### Requirement: A rollout that was stuck before the apply does not end the wait

`ProgressDeadlineExceeded` SHALL end the wait for a CLI-managed instance only when an earlier look of the same wait found the Deployment without that report. A report that is still about an earlier generation counts as the report, not as its absence. Until then the Deployment SHALL count as not ready yet. A failed Job SHALL end the wait at the first look too.

#### Scenario: A stuck rollout that gets healthy

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` from the first look on, and becomes healthy before `--timeout` is over
- **THEN** the command exits 0

#### Scenario: A stuck rollout that stays so

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` at every look
- **THEN** the command exits 1 when `--timeout` is over and names the Deployment

#### Scenario: Only the number of pods changes

- **WHEN** the report is there before the apply, the apply changes only the replicas, and the report is first about the earlier generation and then about the new one
- **THEN** the command goes on waiting

#### Scenario: A rollout that gets stuck again

- **WHEN** the report of the first look goes away and comes back later
- **THEN** the command exits 1 at that look and names the Deployment

#### Scenario: A task that had failed before

- **WHEN** the first look finds a Job with the condition `Failed=True`
- **THEN** the command exits 1 at once

### Requirement: Only a failure ends the wait early

With `--wait`, a resource that is not healthy and has not failed by `health.Failed` SHALL keep the wait going. No other wait of the CLI, such as the one for a CustomResourceDefinition or for a deleted resource, SHALL end because a resource has failed.

#### Scenario: The report is about the version before

- **WHEN** a Deployment reports `ProgressDeadlineExceeded` and has not observed the generation of this apply yet
- **THEN** the command goes on waiting

#### Scenario: A pod that crashes again and again

- **WHEN** a pod of an applied Deployment restarts, and Kubernetes does not report the Deployment as stuck
- **THEN** the command goes on waiting

#### Scenario: A failed task is deleted

- **WHEN** `opm instance delete --wait` waits for a failed Job to disappear
- **THEN** the wait goes on until the Job is gone

### Requirement: The wait covers a task that the apply left unchanged

With `--wait`, an apply of a CLI-managed instance SHALL also wait for a one-time task that did not change, also when it left the task as it is because the API server refuses to update it. It SHALL NOT wait for a task that finished and that the cluster has cleaned up.

#### Scenario: An unchanged task has failed

- **WHEN** the same version is applied again with `--wait`, a policy of the cluster rewrote the image of its Job, and the Job has failed
- **THEN** the command exits 1 and names the Job

#### Scenario: An unchanged task has succeeded

- **WHEN** the same version is applied again with `--wait` and its Job has completed
- **THEN** the command exits 0

#### Scenario: A task that was cleaned up

- **WHEN** the same version is applied again with `--wait` and its Job finished and is gone because of its time to live
- **THEN** the command does not wait for the Job

### Requirement: The wait ends well only when all resources are healthy at one look

With `--wait`, an apply of a CLI-managed instance SHALL exit 0 only after a look at which every resource of the version was healthy. A resource that was healthy at an earlier look SHALL be read again, except a Job that has completed, which counts as healthy from then on.

#### Scenario: An app breaks while another resource is not ready yet

- **WHEN** a Deployment was healthy, its pod crashes for good, and a Job of the same version completes after that
- **THEN** the command goes on waiting, and exits 1 when `--timeout` is over and names the Deployment

#### Scenario: A completed task is cleaned up during the wait

- **WHEN** a look finds a Job completed, and the cluster deletes it because of its time to live before the other resources are healthy
- **THEN** the command does not miss it, and exits 0 when the others are healthy

### Requirement: The wait ends when another version is applied meanwhile

With `--wait`, an apply of a CLI-managed instance SHALL exit 1 and say that the instance was changed while it waited, when the `ModuleInstance` no longer records the render of this apply or is no longer managed by the CLI. It SHALL exit 1 too when the `ModuleInstance` is gone or is being deleted. A failed read of it SHALL NOT end the wait, and the command SHALL NOT exit 0 without an answer. An end for these reasons SHALL say that the health is not known, and not that the instance is not healthy.

#### Scenario: Somebody else applies another version

- **WHEN** a second apply records another version while the first one waits, and that version is healthy
- **THEN** the first command exits 1 and does not report the health of the other version

#### Scenario: Somebody else applies the same version

- **WHEN** a second apply records the same render
- **THEN** the first command goes on waiting

### Requirement: The error names how a failed task runs again

An apply leaves a failed Job that did not change as it is. When a failed Job ends the wait, the error SHALL say that the task has to be deleted before the same version runs it again, and SHALL give the command.

#### Scenario: A task has failed

- **WHEN** the Job `migrate` ends the wait
- **THEN** the error holds `kubectl delete job migrate -n <namespace>`

### Requirement: The error does not advise to delete a task that the cluster cleans up

An apply takes a Job that sets `ttlSecondsAfterFinished` and is gone as finished. When such a Job ends the wait, the error SHALL NOT advise to delete it, and SHALL say that it runs again only when its spec changes.

#### Scenario: A failed task with a time to live

- **WHEN** the Job `migrate` sets `ttlSecondsAfterFinished` and ends the wait
- **THEN** the error names it, holds no `kubectl delete`, and says to change its spec

### Requirement: An apply leaves the fields alone that an object names

For an object that exists, `opm instance apply` and `opm module apply` of a CLI-managed instance SHALL send what the library's `fieldowner.KeepUnmanaged` returns for the live object and the render, so that each field that the annotation `opmodel.dev/unmanaged-fields` names keeps the value of the cluster. The check before the first write, the takeover of a list entry, the dry run and the apply SHALL all use it. An object that does not exist, or that is made anew, SHALL be sent as it is rendered.

#### Scenario: A field was changed by hand

- **WHEN** a live Deployment has the annotation with the line `.spec.replicas` and five replicas, and the module renders two and another image
- **THEN** the apply sets the image and the Deployment keeps five replicas

#### Scenario: The module sets the annotation

- **WHEN** the rendered object has the annotation and the live object has none
- **THEN** the apply leaves the named fields alone

#### Scenario: A second apply

- **WHEN** the same version is applied again after an apply that left a field alone
- **THEN** the object is reported as unchanged

#### Scenario: Another program holds the field

- **WHEN** an autoscaler holds the named field `.spec.replicas`
- **THEN** the apply does not send the field, and the autoscaler stays its only other owner

#### Scenario: A finished task is replaced

- **WHEN** a finished Job names a field and the apply deletes it and makes it anew
- **THEN** the new Job has the values of the module

#### Scenario: The live object changed during the apply

- **WHEN** somebody changes a named field between the read of the object and its apply
- **THEN** the cluster answers the apply with a conflict, the apply reads the object again, and the field keeps the newer value

#### Scenario: The object changes again and again

- **WHEN** an object that names fields changes before each of several tries
- **THEN** the object is not applied, and the command exits non-zero and names it

#### Scenario: The module drops the annotation

- **WHEN** only OPM set the annotation and the module no longer renders it
- **THEN** the same apply sets the fields to the values of the module

#### Scenario: No annotation

- **WHEN** neither the rendered nor the live object has the annotation
- **THEN** the apply sends the object as it is rendered and prints no line about fields

### Requirement: An apply names the fields that it left alone

An apply and its dry run SHALL print one line for each field that was left alone and whose value is not the one of the module, with the object, the field and the annotation. They SHALL print a warning for a line of the annotation that the library cannot follow. Such a line SHALL NOT fail the command. No output SHALL show a value of a field. Each line SHALL be printed once for each object.

#### Scenario: A field differs

- **WHEN** an apply leaves `.spec.replicas` of the Deployment `web` alone and the value is not the one of the module
- **THEN** it prints `Deployment/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)`

#### Scenario: A field is the same

- **WHEN** the value in the cluster is the one of the module
- **THEN** there is no line about the field

#### Scenario: A typing error

- **WHEN** the annotation holds the line `.spec.replica`
- **THEN** the apply warns `Deployment/web: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone`, goes on, and exits 0

#### Scenario: A key of a Secret

- **WHEN** an apply leaves `.data.password` of a Secret alone
- **THEN** the line names the key and no value

### Requirement: No line prints the value of a list entry

A list without keys names an entry by its value, which can be a password. Each line about a field that is left alone, taken back or held by another program MUST print the list with `[an entry]` behind it in place of the value.

#### Scenario: An entry of a list without keys

- **WHEN** an object names `.spec.tokens[="abc"]` and the value differs from the module
- **THEN** the output says that the apply leaves `.spec.tokens[an entry]` alone, and does not hold `abc`

#### Scenario: Such a line is copied into the annotation

- **WHEN** the annotation holds `.spec.tokens[an entry]`
- **THEN** the apply warns that the line names no field, and goes on

### Requirement: A line that fits another object of the component gives no warning

An apply and its dry run SHALL NOT warn about a line that an object has from the module, which sets the annotation on a whole component, when another object of the same component, by the label `component.opmodel.dev/name`, has the line and the field. An object that does not exist yet, or could not be read, counts as one that has it. A line that only the object in the cluster holds, and a line that no object of the component has, SHALL give the warning.

#### Scenario: A Service beside a Deployment

- **WHEN** the module gives the Deployment and the Service of one component the line `.spec.replicas`
- **THEN** there is no warning for the Service

#### Scenario: No object of the component has the field

- **WHEN** the module gives both the line `.spec.replica`
- **THEN** there is a warning for each of them

#### Scenario: A line set by hand

- **WHEN** somebody sets the line `.spec.replicas` on the Service in the cluster, and the module does not
- **THEN** there is a warning for the Service

#### Scenario: Another component has the field

- **WHEN** only an object of another component has the field
- **THEN** there is a warning

### Requirement: A refusal points to the fields that the object keeps

When Kubernetes refuses an object as not valid, and the apply keeps fields of it that differ from the module, the message of an apply, of its dry run and of `opm instance diff` SHALL name these fields and the annotation `opmodel.dev/unmanaged-fields` beside the reason of Kubernetes.

#### Scenario: A port named with its number

- **WHEN** a Service names `.spec.ports[port=8080,protocol="TCP"]`, which somebody changed from 80, and the module renders the port 80 under the same name
- **THEN** Kubernetes refuses the two ports of one name, and the message names `.spec.ports[port=8080,protocol="TCP"]` and the annotation

#### Scenario: No field that is kept

- **WHEN** the object that Kubernetes refuses keeps no field that differs from the module
- **THEN** the message does not name the annotation

### Requirement: An object that cannot be read is not applied

Right before it applies an object, the apply reads it. When the cluster gives no answer to this read, the apply SHALL try again for some seconds. When the object still cannot be read, or the cluster refuses the read, the apply SHALL NOT send the object, SHALL go on with the others, and SHALL end as for an object that the cluster refused: with a non-zero exit code and the object named. An object that does not exist SHALL be created as before.

#### Scenario: A short failure

- **WHEN** the first read of an object is answered with status 500 and the second one works
- **THEN** the object is applied and the command exits 0

#### Scenario: A lasting failure

- **WHEN** every read of one object is answered with status 500
- **THEN** the object is not sent, the other objects are applied, and the command exits non-zero and names it

#### Scenario: The cluster is away

- **WHEN** the reads of many objects get no answer
- **THEN** the apply waits for some seconds in all and not for some seconds for each object

#### Scenario: The read fails before the first write

- **WHEN** an object cannot be read in the check before the first write
- **THEN** the apply stops and nothing is applied

### Requirement: A task that the apply deleted for its replacement is always made anew

An apply that has just deleted a finished task to replace it SHALL create the new one, also when the read before it fails.

#### Scenario: The read after the deletion fails

- **WHEN** the apply has deleted a finished task for its replacement, and every read of it fails from then on
- **THEN** the new task is created and the command exits 0
