## Purpose

Defines the `opm instance` command group (alias `inst`) — a top-level CLI surface for instance lifecycle management. Only `#ModuleInstance` instance files are accepted; bundle handling was removed (enhancement 0002, "The `BundleRelease` stub is removed, not renamed (supersedes D7)"). It provides two classes of commands: render commands (operate on a `.cue` instance file) and cluster-query commands (operate on a deployed instance by name or UUID).

## Requirements

### Requirement: instance command group exists as a top-level command

The CLI SHALL expose `opm instance` (alias: `inst`) as a top-level command group registered in `internal/cmd/root.go`. The group SHALL contain subcommands for instance lifecycle management. Running `opm instance` without a subcommand SHALL display help. The former `release`/`rel` verb and alias are removed (no back-compat alias — enhancement 0002 ("Hard rename, no alias window; `semver: major` (resolves OQ3, OQ4)")).

#### Scenario: instance group registered at root level

- **WHEN** `opm instance` is run without a subcommand
- **THEN** the CLI SHALL display help listing all `instance` subcommands
- **AND** the exit code SHALL be 0

#### Scenario: inst alias resolves to instance group

- **WHEN** `opm inst` is run without a subcommand
- **THEN** the CLI SHALL display the same help as `opm instance`
- **AND** the exit code SHALL be 0

#### Scenario: removed release verb is not recognised

- **WHEN** `opm release` or `opm rel` is run
- **THEN** the CLI SHALL exit non-zero with an unknown-command error
- **AND** SHALL NOT display the instance group help

#### Scenario: instance group implemented in dedicated package

- **WHEN** the `internal/cmd/instance/` directory is inspected
- **THEN** it SHALL contain `instance.go` with `NewInstanceCmd(*config.GlobalConfig)` constructor
- **AND** the cobra command SHALL use `Use: "instance"` and `Aliases: []string{"inst"}`
- **AND** it SHALL contain one file per subcommand

### Requirement: instance command group accepts ModuleInstance files

The `opm instance` command group operates on `#ModuleInstance` instance files. When an instance file declares an unrecognised `kind`, the CLI SHALL return a clear error rather than silently misbehaving.

#### Scenario: ModuleInstance file is accepted

- **WHEN** a render command is run with a `.cue` file containing `kind: "ModuleInstance"`
- **THEN** the CLI SHALL proceed with the standard `ModuleInstance` render pipeline

#### Scenario: unknown instance kind is rejected

- **WHEN** a render command is run with a `.cue` file whose `kind` field is not a recognised instance kind
- **THEN** the CLI SHALL exit with code 1 and display an error describing the unrecognised kind (e.g. `unknown instance kind: "<kind>"`)

### Requirement: instance render commands accept an instance file as positional argument

The render commands (`vet`, `build`, `apply`, `diff`) under `opm instance` SHALL accept a `.cue` file path as a required positional argument. This file SHALL contain a `#ModuleInstance` definition.

#### Scenario: instance build with instance file

- **WHEN** `opm instance build jellyfin_instance.cue` is run
- **THEN** the CLI SHALL load the instance file, render it through the pipeline, and output manifests

#### Scenario: instance build without file argument

- **WHEN** `opm instance build` is run without a positional argument
- **THEN** the CLI SHALL exit with code 1 and display a usage error

#### Scenario: instance apply with instance file

- **WHEN** `opm instance apply jellyfin_instance.cue` is run
- **THEN** the CLI SHALL load the instance file, render it, and apply resources to the cluster via SSA

#### Scenario: instance vet with instance file

- **WHEN** `opm instance vet jellyfin_instance.cue` is run
- **THEN** the CLI SHALL load and validate the instance file through the render pipeline
- **AND** output per-resource validation results
- **AND** exit with code 0 on success or code 2 on validation failure

#### Scenario: instance diff with instance file

- **WHEN** `opm instance diff jellyfin_instance.cue` is run
- **THEN** the CLI SHALL render the instance and compare against live cluster state

#### Scenario: instance build without #module imported

- **WHEN** `opm instance build instance.cue` is run
- **AND** the instance file does not import or fill `#module`
- **THEN** the CLI SHALL exit with code 1
- **AND** display an error indicating `#module` is not filled and the user must import a module

### Requirement: instance list command lists deployed instances

The `opm instance list` command SHALL list all deployed instances in the target namespace. It SHALL accept no positional argument.

#### Scenario: list instances in namespace

- **WHEN** `opm instance list -n production` is run
- **THEN** the CLI SHALL list all `ModuleInstance` records in the `production` namespace
- **AND** display instance names, UUIDs, and status

#### Scenario: list with no instances

- **WHEN** `opm instance list` is run in a namespace with no deployed instances
- **THEN** the CLI SHALL display an empty list message
- **AND** exit with code 0

### Requirement: instance cluster-query commands accept -n/--namespace flag

All cluster-query commands (`status`, `tree`, `events`, `delete`, `list`) SHALL accept `-n`/`--namespace` flag to specify the target namespace.

#### Scenario: namespace flag with instance name

- **WHEN** `opm instance status jellyfin -n media` is run
- **THEN** the CLI SHALL look up the instance named `jellyfin` in the `media` namespace

### Requirement: instance cluster-connectivity commands accept K8s flags

The commands that connect to the cluster (`apply`, `diff`, `delete`, `status`, `tree`, `events`, `list`) SHALL accept `--kubeconfig` and `--context` flags. `build` and `vet`, which read the cluster only to find its `Platform`, SHALL accept the same two flags plus `--offline`, a boolean defaulting to false that forbids any cluster contact.

#### Scenario: kubeconfig flag

- **WHEN** `opm instance apply instance.cue --kubeconfig ~/.kube/prod-config` is run
- **THEN** the CLI SHALL use the specified kubeconfig file for cluster connectivity

#### Scenario: build reads the Platform from the named context

- **WHEN** `opm instance build instance.cue --context staging` is run
- **THEN** the CLI SHALL look up the cluster `Platform` through the `staging` context

#### Scenario: offline build and vet

- **WHEN** `opm instance vet instance.cue --offline` is run
- **THEN** the CLI SHALL NOT load a kubeconfig or contact a cluster

### Requirement: Instance cluster-query commands take one instance identifier, detected as a path, a UUID or a name from its shape
The cluster-query commands (`status`, `tree`, `events`, `delete`) under `opm instance` SHALL accept an instance identifier as a required positional argument. The CLI SHALL auto-detect whether the identifier is a path, a UUID or an instance name, from the identifier's shape alone and never from what exists on disk.

#### Scenario: status by instance name

- **WHEN** `opm instance status jellyfin` is run
- **THEN** the CLI SHALL look up the instance by a direct `ModuleInstance` GET by name
- **AND** display the instance health status

#### Scenario: status by UUID

- **WHEN** `opm instance status 550e8400-e29b-41d4-a716-446655440000` is run
- **THEN** the CLI SHALL look up the instance by listing `ModuleInstance` CRs and matching `status.instanceUUID`
- **AND** display the instance health status

#### Scenario: delete by instance name

- **WHEN** `opm instance delete jellyfin` is run
- **THEN** the CLI SHALL look up the instance by name and delete its resources from the cluster

#### Scenario: identifier auto-detection

- **WHEN** the positional argument ends with `.cue`, contains `/` or the OS path separator, or starts with `.` or `~`
- **THEN** the CLI SHALL treat it as a path
- **WHEN** the positional argument matches the pattern `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`
- **THEN** the CLI SHALL treat it as a UUID
- **WHEN** the positional argument is neither
- **THEN** the CLI SHALL treat it as an instance name

#### Scenario: a bare word is a name even when a directory of that name exists

- **WHEN** `opm instance status hello` is run in a directory that contains a `hello` directory
- **THEN** the CLI SHALL look up the instance named `hello`
- **AND** SHALL NOT read the `hello` directory
- **WHEN** `opm instance status ./hello` is run in the same directory
- **THEN** the CLI SHALL treat `./hello` as a path

### Requirement: A path identifier is acquired through the library kernel and the `--namespace` flag overrides the namespace in the file
A path (an `instance.cue` file, or a directory holding one) SHALL be acquired through the library kernel as an instance package with the invocation's resolved registry, and the instance name and namespace SHALL be read from the acquired instance's metadata; the `--namespace` flag SHALL take precedence over the namespace in the file. (Requirement: Instance cluster-query commands take one instance identifier, detected as a path, a UUID or a name from its shape)

#### Scenario: status by instance path

- **WHEN** `opm instance status ./jellyfin/instance.cue` is run and the package declares `metadata.name: "jellyfin"` and `metadata.namespace: "media"`
- **THEN** the CLI SHALL acquire the package through the kernel and look up the instance named `jellyfin` in the `media` namespace

#### Scenario: namespace flag overrides the file

- **WHEN** `opm instance status ./jellyfin -n staging` is run and the package declares `metadata.namespace: "media"`
- **THEN** the CLI SHALL look up the instance in the `staging` namespace

### Requirement: Instance render commands accept a `--platform <dir>` flag that names the highest-precedence platform source
Render commands (`vet`, `build`, `apply`, `diff`) SHALL accept a `--platform <dir>` flag naming a platform module directory, the highest-precedence platform source (see the `platform-resolution` capability), through the shared `cmdutil.InstanceFileFlags` set alongside `-f`/`--values`. The flag help SHALL say it overrides the cluster Platform and the instance's own deps.

#### Scenario: platform flag overrides the resolved platform source

- **WHEN** `opm instance build instance.cue --platform ./my-platform` is run
- **THEN** the render SHALL use the platform module in `./my-platform` regardless of the cluster Platform CR or the instance's deps

### Requirement: The platform is not specified in the instance file and there is no `--provider` flag
The platform SHALL NOT be specified in the instance file, and there SHALL be no `--provider` flag: it was retired together with the provider concept. (Requirement: Instance render commands accept a `--platform <dir>` flag that names the highest-precedence platform source)

#### Scenario: There is no `--provider` flag on the render commands

- **WHEN** a render command (`vet`, `build`, `apply` or `diff`) under `opm instance` is run
- **THEN** the platform SHALL NOT be specified in the instance file, and there SHALL be no `--provider` flag: it was retired together with the provider concept

### Requirement: `opm instance apply`, `build`, `diff` and `vet` refuse a namespace override that differs from the instance's `metadata.namespace`
The instance file owns its namespace: `metadata.namespace` is part of the instance's identity. When `opm instance apply`, `build`, `diff` or `vet` resolves its namespace from the `-n`/`--namespace` flag or the `OPM_NAMESPACE` environment variable, and that value differs from the acquired instance's `metadata.namespace`, the command SHALL refuse with exit code 2 before resolving the platform, rendering, diffing or applying anything.

#### Scenario: Flag differs from the file's namespace

- **WHEN** `opm instance apply ./jellyfin -n staging` is run and the instance declares `metadata.namespace: "media"`
- **THEN** the command SHALL exit with code 2 and apply nothing
- **AND** the error SHALL name `--namespace`, `staging`, `media` and `./jellyfin`, and tell the user to edit `metadata.namespace` in the instance file

### Requirement: The namespace refusal names the source of the override, the override value, the instance's namespace and the instance argument
The refusal SHALL name the source of the override (`--namespace` or `OPM_NAMESPACE`), the override value, the instance's `metadata.namespace` value and the instance argument, and SHALL tell the user to edit `metadata.namespace` in the instance file to deploy the instance elsewhere. (Requirement: `opm instance apply`, `build`, `diff` and `vet` refuse a namespace override that differs from the instance's `metadata.namespace`)

#### Scenario: Environment variable differs from the file's namespace

- **WHEN** `OPM_NAMESPACE=staging opm instance build ./jellyfin` is run without `-n` and the instance declares `metadata.namespace: "media"`
- **THEN** the command SHALL exit with code 2 and print no manifests
- **AND** the error SHALL name `OPM_NAMESPACE`, `staging` and `media`

### Requirement: An override equal to the instance's `metadata.namespace` is accepted and a configured or default namespace is not an override
An override equal to `metadata.namespace` SHALL be accepted. A namespace that comes from `kubernetes.namespace` in `~/.opm/config.cue` or from the built-in default is not an override and SHALL NOT be compared; the instance renders in its file's namespace. (Requirement: `opm instance apply`, `build`, `diff` and `vet` refuse a namespace override that differs from the instance's `metadata.namespace`)

#### Scenario: Flag equal to the file's namespace

- **WHEN** `opm instance apply ./jellyfin -n media` is run and the instance declares `metadata.namespace: "media"`
- **THEN** the command SHALL render and apply the instance in `media` as without the flag

#### Scenario: Flag matches while OPM_NAMESPACE differs

- **WHEN** `OPM_NAMESPACE=staging opm instance apply ./jellyfin -n media` is run and the instance declares `metadata.namespace: "media"`
- **THEN** the flag SHALL win and the command SHALL NOT refuse: the shadowed `OPM_NAMESPACE` value is not compared

#### Scenario: No override

- **WHEN** `opm instance diff ./jellyfin` is run with neither `-n` nor `OPM_NAMESPACE`, and `~/.opm/config.cue` sets `kubernetes.namespace: "staging"`
- **AND** the instance declares `metadata.namespace: "media"`
- **THEN** the command SHALL NOT refuse, and SHALL diff the instance in `media`

### Requirement: The `-n` help text of `opm instance apply`, `build`, `diff` and `vet` states the constraint on the value
The `-n` help text of these four commands SHALL state that the value must equal the instance file's `metadata.namespace`. (Requirement: `opm instance apply`, `build`, `diff` and `vet` refuse a namespace override that differs from the instance's `metadata.namespace`)

#### Scenario: Help text states the constraint

- **WHEN** `opm instance apply --help`, `opm instance build --help`, `opm instance diff --help` or `opm instance vet --help` is run
- **THEN** the `-n, --namespace` line SHALL say the value must equal the instance file's `metadata.namespace`

### Requirement: The module commands are unaffected by the namespace refusal of the instance render commands
The module commands (`opm module build`, `apply`, `vet`) SHALL be unaffected: they synthesize the instance in the override namespace, so the override and `metadata.namespace` agree. (Requirement: `opm instance apply`, `build`, `diff` and `vet` refuse a namespace override that differs from the instance's `metadata.namespace`)

#### Scenario: Module path still honours the override

- **WHEN** `opm module apply ./my-module -n staging` is run
- **THEN** the synthesized instance's `metadata.namespace` SHALL be `staging` and the command SHALL NOT refuse

### Requirement: `opm instance diff` treats a rendered resource it could not read or compare as a failure
`opm instance diff` SHALL treat a rendered resource whose live read fails with an error other than NotFound, and a rendered resource whose comparison with the live object fails, as a failure. For each failure the command SHALL print an error that names the resource and carries the cause. The command SHALL still compare the resources it can read and SHALL print the differences it found.

#### Scenario: One unreadable resource beside a modified one

- **WHEN** one rendered resource differs from its live object
- **AND** the read of another rendered resource fails with an internal server error
- **THEN** the command SHALL print the difference of the first resource
- **AND** SHALL print an error naming the second resource
- **AND** SHALL exit 1

### Requirement: `opm instance diff` exits non-zero and prints no `No differences found` when a failure exists
When at least one failure exists, the `opm instance diff` command SHALL NOT print `No differences found` and SHALL exit non-zero: with the code of the failures when all of them have the same class (4 for a denied read, 3 for a connectivity failure, 1 for any other failure, as `cmdutil.ExitCodeFromK8sError` classes them), and 1 when the classes differ. (Requirement: `opm instance diff` treats a rendered resource it could not read or compare as a failure)

#### Scenario: Every rendered resource is unreadable

- **WHEN** `opm instance diff` runs and the read of every rendered resource fails with Forbidden
- **THEN** the command SHALL print one error per resource naming it
- **AND** SHALL NOT print `No differences found`
- **AND** SHALL exit 4

#### Scenario: Failures of two classes

- **WHEN** one read fails with Forbidden and another with an internal server error
- **THEN** the command SHALL exit 1

### Requirement: `opm instance diff` keeps NotFound as a new resource, behaves as before with no failure and warns on an unreadable tracked resource
A NotFound answer for a rendered resource SHALL still mean a new resource. With no failure the `opm instance diff` command SHALL behave as before. A tracked resource that orphan detection could not read stays a warning that does not change the exit code.

#### Scenario: Unreadable tracked resource that is not rendered

- **WHEN** every rendered resource is read
- **AND** orphan detection cannot read a tracked resource that is not rendered
- **THEN** the command SHALL warn that orphan detection could not check it
- **AND** the exit code SHALL NOT change

#### Scenario: Nothing failed and nothing differs

- **WHEN** every rendered resource is read and equals its live object
- **THEN** the command SHALL print `No differences found` and exit 0

### Requirement: opm instance diff renders a controller-owned instance with the controller runtime name

`opm instance diff` SHALL read the ModuleInstance of the instance before it renders. When the ModuleInstance exists and its `spec.owner` is not `cli`, the command SHALL render with the controller runtime name (`opm-controller`). With no ModuleInstance, or with `spec.owner: cli`, it SHALL render with the cli runtime name (`opm-cli`), as before.

#### Scenario: Controller-owned instance shows no managed-by change

- **WHEN** the ModuleInstance of the instance has no `spec.owner`
- **AND** its live objects carry `app.kubernetes.io/managed-by: opm-controller`
- **AND** the instance file renders the same objects
- **THEN** `opm instance diff` SHALL print `No differences found` and exit 0

#### Scenario: Instance owned by the cli renders as the cli

- **WHEN** the ModuleInstance of the instance has `spec.owner: cli`
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

#### Scenario: Instance with no ModuleInstance renders as the cli

- **WHEN** no ModuleInstance of the instance exists
- **THEN** every rendered object SHALL carry `app.kubernetes.io/managed-by: opm-cli`

### Requirement: opm instance diff warns and renders as the cli when it cannot read the ModuleInstance

When the read of the ModuleInstance fails with an error other than NotFound, `opm instance diff` SHALL print a warning that names the ModuleInstance and the cause and says that the managed-by label in the diff may be wrong, SHALL render with the runtime name of the cli, and SHALL NOT change its exit code for that failure.

#### Scenario: Forbidden read of the ModuleInstance

- **WHEN** the read of the ModuleInstance fails with Forbidden
- **AND** every rendered resource is read and equals its live object
- **THEN** the command SHALL warn that it could not read the owner and that the managed-by label may be wrong
- **AND** SHALL print `No differences found` and exit 0

### Requirement: Diff says of each orphan what apply does with it

`opm instance diff` SHALL list as orphaned what the instance tracks and the render does not hold, also for an empty render, and SHALL say of each whether the next apply removes, keeps or leaves it, by the rules apply uses. It SHALL accept `--no-prune` and `--delete-data`, with their effect on apply. For a CLI-owned instance a mark `opmodel.dev/keep` SHALL be named. For a controller-managed instance it SHALL follow `namespace-annotations` and `spec.dataPolicy`, and name what decided.

#### Scenario: Kept volume claim

- **WHEN** a tracked `PersistentVolumeClaim` is no longer rendered and `--delete-data` is not set
- **THEN** it SHALL be listed as kept, naming `--delete-data`

#### Scenario: Empty render

- **WHEN** the module renders nothing and the instance tracks resources
- **THEN** each SHALL be listed as orphaned

#### Scenario: Marked resource

- **WHEN** a tracked resource is no longer rendered and is marked to stay
- **THEN** it SHALL be listed as `kept: marked with opmodel.dev/keep`, with and without `--delete-data`

#### Scenario: The namespace protects

- **WHEN** a controller-managed instance has `status.prune` with `value: false` and `from: Namespace`
- **THEN** each orphan SHALL be listed as kept, naming `opmodel.dev/prune`

### Requirement: A path identifier whose package is not a valid instance is refused as broken input
A path whose package is not a valid instance (wrong kind, no concrete `metadata.name` or `metadata.namespace`, build failure) SHALL be refused with exit code 2 and an error naming the path, and a path that does not exist SHALL exit 5. (Requirement: Instance cluster-query commands take one instance identifier, detected as a path, a UUID or a name from its shape)

#### Scenario: path that is not a valid instance is refused

- **WHEN** `opm instance status ./jellyfin` is run and the package's `metadata.namespace` is not concrete, or its `kind` is not `ModuleInstance`
- **THEN** the CLI SHALL exit with code 2 and an error naming the path and the refusal

### Requirement: Diff compares with the dry run of the apply

For a resource that exists, `opm instance diff` SHALL compare the live object with the result of a server-side dry run of the apply, with the field manager and force of the real one. It SHALL name the keys of a Secret that differ and SHALL NOT print a value of a Secret. Without the right to patch a resource it SHALL warn that the comparison cannot show everything and compare only the fields the render holds. The exit code SHALL NOT change.

#### Scenario: A removed field

- **WHEN** the live object holds a field of the apply that the render no longer holds
- **THEN** the diff shows it

#### Scenario: A server default

- **WHEN** the dry run equals the live object
- **THEN** the diff shows no difference

#### Scenario: A removed Secret key

- **WHEN** a Secret key is removed
- **THEN** the diff names the key and prints no value

### Requirement: Delete waits for the controller to let go

Before it reads the list of objects of a CLI-owned instance, `instance delete` SHALL wait, while the controller Deployment runs, until `Ready` has reason `ManagedExternally` at the present generation. No wait SHALL exceed `--timeout`.

#### Scenario: Right after a change of owner

- **WHEN** the controller has not yet acknowledged the change
- **THEN** delete waits and then deletes by the list it reads afterwards

#### Scenario: No answer from a controller that took the instance over

- **WHEN** no acknowledgement comes within `--timeout`
- **THEN** delete fails and deletes nothing

#### Scenario: No controller

- **WHEN** there is no controller Deployment, or it asks for no replica
- **THEN** delete does not wait

#### Scenario: An instance the controller never took over

- **WHEN** no acknowledgement comes within 10 seconds
- **THEN** delete warns and goes on

#### Scenario: A Deployment that may not be read

- **WHEN** the caller may not read the controller Deployment and no acknowledgement comes within 15 seconds
- **THEN** delete warns what was not known and goes on

#### Scenario: Only the earlier install may not be read

- **WHEN** the present Deployment was read and holds no running controller, and that of the earlier install may not be read
- **THEN** delete does not wait, and warns that an earlier controller would not be seen

#### Scenario: An interrupt during the wait

- **WHEN** the command is interrupted while it waits
- **THEN** it says that it was interrupted, deletes nothing and exits with a failure code

#### Scenario: A read that fails during the wait

- **WHEN** a read of the instance fails during the wait
- **THEN** it is tried again
- **AND** when an instance the controller took over cannot be read by the end, delete deletes nothing
- **AND** any other instance goes on with a warning

### Requirement: Diff says what the apply takes back

For a resource whose apply the API server refuses because of entries that the apply takes over, `opm instance diff` SHALL NOT say that the apply would be refused. It SHALL say for each entry that the apply takes the field back and from which program, and that the rest of the object is not checked. For an instance that the controller applies, it SHALL say that the controller takes the field back, from version 1.6.1 on. It SHALL write nothing, and the exit code SHALL NOT change.

#### Scenario: An instance of the CLI

- **WHEN** `kubectl edit` changed port 80 of a Service to 8080, and the render has port 9090
- **THEN** the diff shows the change of the port
- **AND** it holds `the apply takes .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit; the rest of this object is not checked`

#### Scenario: An instance of the controller

- **WHEN** the controller applies the instance, and `kubectl edit` changed the port
- **THEN** the diff holds `the controller takes .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit (from 1.6.1 on); the rest of this object is not checked`

#### Scenario: Another program changed the port

- **WHEN** `some-ui` owns the port in the way
- **THEN** the diff says that the apply would be refused, and names `some-ui` and the field

#### Scenario: Another object stays refused

- **WHEN** a Service can be repaired and a Deployment of the same instance stays refused
- **THEN** the diff says for both that the apply would be refused, because the apply takes nothing back then

#### Scenario: A new object with a mistake

- **WHEN** a Service can be repaired, and the render holds a Deployment that is not in the cluster yet and has no image
- **THEN** the diff says for both that the apply would be refused

#### Scenario: A new object that a policy denies

- **WHEN** a Service can be repaired, and an admission policy denies a Deployment that is not in the cluster yet
- **THEN** the diff says for both that the apply would be refused

#### Scenario: A disk that the apply refuses

- **WHEN** a Service can be repaired, and the apply would refuse the version because a StatefulSet would start on another disk
- **THEN** the diff ends with that refusal and does not say that something is taken back

#### Scenario: An object that the user may not write

- **WHEN** a Service of an instance of the CLI can be repaired and the user may not patch another object of it
- **THEN** the diff does not say that something is taken back

#### Scenario: No answer about another object

- **WHEN** a Service can be repaired and the cluster gives no answer about another object of the instance
- **THEN** the diff does not say that something is taken back

### Requirement: Diff names a marked orphan of a controller-managed instance by the version of the controller

For an orphan of a controller-managed instance with `spec.prune` set that carries a keeping `opmodel.dev/keep` annotation, `opm instance diff` SHALL say that the mark keeps it when the controller knows the mark, that the controller removes it when the controller is older, and from which version a controller keeps it when the version cannot be read.

#### Scenario: The controller knows the mark

- **WHEN** a tracked, marked Secret is no longer rendered and the `Platform` reports a controller that knows the mark
- **THEN** its line says `kept: marked with opmodel.dev/keep`

#### Scenario: The controller is older

- **WHEN** the `Platform` reports the controller `1.6.0`
- **THEN** its line says that the controller removes it, and that controller `1.6.0` does not know the mark

#### Scenario: The version cannot be read

- **WHEN** the user may not read the `Platform`
- **THEN** its line names the version from which a controller keeps it, and says that an older controller removes it

### Requirement: Diff reports a keep annotation with a value that is not allowed

`opm instance diff` SHALL warn once for each rendered or orphaned object of the instance whose `opmodel.dev/keep` annotation has, after an apply, a value other than `true` and `false`. The warning SHALL NOT count as a difference and SHALL NOT change the exit code. For a controller-managed instance it SHALL say what the controller in the cluster does with such an object.

#### Scenario: The live object carries a wrong value

- **WHEN** a rendered object exists with `opmodel.dev/keep=ture` set by hand
- **THEN** the diff warns, and still says that there are no differences when there is none

#### Scenario: The next apply corrects the value

- **WHEN** the live object carries `ture` and the render sets `true`
- **THEN** the diff does not warn

#### Scenario: A new object and an orphan

- **WHEN** a rendered object that does not exist yet and an orphan of the instance carry a wrong value
- **THEN** the diff warns once for each

### Requirement: Diff shows no change for a keep mark that was set by hand

`opm instance diff` SHALL compare an object whose render sets `opmodel.dev/keep` to another value than the mark that was set by hand without that annotation, because an apply leaves it. This SHALL hold with and without the right to send a dry run.

#### Scenario: Only the mark differs

- **WHEN** the module sets `false`, a person set `true`, and nothing else differs
- **THEN** the diff says that there are no differences

#### Scenario: No right to send a dry run

- **WHEN** the same diff runs for a user who may only read
- **THEN** it does not name the annotation

#### Scenario: A controller that is older than the mark

- **WHEN** the instance is managed by a controller that does not know the mark, which writes `false`
- **THEN** the diff shows the change to `false`

#### Scenario: The version of the controller cannot be read

- **WHEN** a controller manages the instance and the user may not read the `Platform`
- **THEN** the diff does not name the annotation

#### Scenario: The mark of an earlier version of the module

- **WHEN** only the CLI set the live value `true` and the render sets `false`
- **THEN** the diff shows the change to `false`

### Requirement: The diff leaves the fields alone that the apply leaves alone

`opm instance diff` SHALL compare an object with what the apply would send for it, and print the same lines about fields that are left alone and about lines that name no field. An object whose only difference is a field that is left alone SHALL count as unchanged. The lines SHALL be printed also when no difference is left.

#### Scenario: Only a named field differs

- **WHEN** the live Deployment names `.spec.replicas` and only its replicas are not those of the module
- **THEN** the diff prints the line about `.spec.replicas` and `No differences found`

#### Scenario: Another field differs too

- **WHEN** the image differs as well
- **THEN** the diff shows the image and not the replicas

#### Scenario: The cluster gives no dry run

- **WHEN** the caller may not send a dry run
- **THEN** the named fields are left out of the comparison all the same

### Requirement: The diff for a controller that does not know the annotation shows the difference

For a controller-managed instance, the diff SHALL leave named fields out only when the `Platform` reports a controller that knows the annotation, by the version in one constant. Else it SHALL show the difference, because that controller sets the field to the value of the module.

#### Scenario: An older controller

- **WHEN** the instance is controller-managed and the `Platform` reports controller 1.6.1, or no version
- **THEN** the diff shows the replicas as a difference, and prints no line about a field that is left alone

### Requirement: The diff warns about the same lines as the apply

For a line of the annotation that the module gives to several objects of a component, the diff SHALL give a warning only where the apply gives one.

#### Scenario: A Service beside a Deployment in the diff

- **WHEN** the module gives the Deployment and the Service of one component the line `.spec.replicas`
- **THEN** the diff prints no warning for the Service

#### Scenario: No object of the component has the field in the diff

- **WHEN** the module gives both the line `.spec.replica`
- **THEN** the diff prints a warning for each of them
