## MODIFIED Requirements

### Requirement: An apply names what the controller will not apply

Before `opm instance apply` writes the spec of an instance of the controller, and on a dry run, it SHALL warn of each field that only the files of the instance set: a field that a build of the same module version and values without the files does not have, or has with another value. The warning SHALL give kind and name of the object and the path of the field as `kubectl` prints it, and SHALL NOT print a value. The apply SHALL then go on, with the exit code that it has without the warning, unless it refuses a mark.

#### Scenario: A memory limit in the files

- **WHEN** the files set a memory limit on a container, and the module gives the container without one
- **THEN** the command names the Deployment and the path of the limit, writes module and values, and exits 0 when the controller is ready

#### Scenario: An object that only the files have

- **WHEN** the files add a ConfigMap
- **THEN** the ConfigMap is named as a whole, once

#### Scenario: A mark that keeps an object

- **WHEN** the files set the annotation `opmodel.dev/keep` and other fields, and somebody marked the object by hand
- **THEN** the annotation is named first

#### Scenario: What the module or a value brings

- **WHEN** a new module version or a changed value brings a field that the running object does not have
- **THEN** it is not named

#### Scenario: Files without such fields

- **WHEN** the files set the module and the values only
- **THEN** the output is as without this requirement

#### Scenario: Another platform than that of the cluster

- **WHEN** the build of the files used `--platform`, or the catalogs that the files pin because the Platform cannot be read
- **THEN** the second build uses the same platform, and nothing that comes from it is named

#### Scenario: Dry run

- **WHEN** `--dry-run` is given
- **THEN** the same fields are named, and nothing is written

#### Scenario: Secret

- **WHEN** the files set a key of a Secret
- **THEN** its path is named, and its value does not show

### Requirement: An apply goes on when it cannot tell what the files add

When the build without the files fails, `opm instance apply` SHALL warn that it cannot say which fields the controller will not apply, and SHALL go on, unless an object of the build of the files carries a keeping `opmodel.dev/keep` annotation and the live object carries none: then it SHALL write nothing and end with the error of that build. An interrupt during that build SHALL end the command before anything is written.

#### Scenario: The second build fails

- **WHEN** the build without the files fails
- **THEN** the command warns, writes module and values, and its exit code follows the controller

#### Scenario: Interrupt

- **WHEN** the command is interrupted during the second build
- **THEN** the spec is not written

#### Scenario: The second build fails and an object is to be marked

- **WHEN** the build without the files fails, the files give a claim with `opmodel.dev/keep: "true"`, and the live claim has no mark
- **THEN** nothing is written and the command fails with the reason of the failed build

#### Scenario: The second build fails and the object has the mark

- **WHEN** the live claim carries the mark already
- **THEN** the command warns and goes on

### Requirement: A thin-editor apply reports the wrong keep values of the module

An apply of a controller-managed instance, and its dry run, SHALL warn once for each object that the controller will apply and whose `opmodel.dev/keep` annotation has a value other than `true` and `false`. It SHALL NOT read the live objects for it: the controller reports a value that was set by hand. The warning SHALL say what the controller in the cluster does with such an object, and SHALL NOT stop the apply.

#### Scenario: The module sets a wrong value

- **WHEN** a rendered Secret of a controller-managed instance carries `opmodel.dev/keep: "ture"`
- **THEN** the apply and its dry run warn with the object and the value, and the spec is written as without it

#### Scenario: Only the files set a wrong value

- **WHEN** the files set `opmodel.dev/keep: "ture"` on an object that the module does not mark
- **THEN** this warning is not printed, and the mark is refused or named as one of the files

## ADDED Requirements

### Requirement: An apply refuses a mark that the controller would not see

When only the files of an instance of the controller set an `opmodel.dev/keep` annotation that keeps its object, and the live object has no such mark that somebody set by hand, `opm instance apply` and its dry run SHALL write nothing and exit 2. `--force` SHALL NOT change that. The output SHALL name each such object and, for one that exists, the `kubectl annotate` command that marks it.

#### Scenario: A mark only in the files

- **WHEN** the files mark the PersistentVolumeClaim `shop-data`, which has no mark in the cluster
- **THEN** the command exits 2, the ModuleInstance is as before, and the output holds `kubectl annotate persistentvolumeclaims shop-data -n shop opmodel.dev/keep=true`

#### Scenario: Dry run

- **WHEN** the same apply runs with `--dry-run`
- **THEN** it exits 2 with the same text

#### Scenario: Marked by hand too

- **WHEN** somebody put `opmodel.dev/keep=true` onto the claim with `kubectl`
- **THEN** the command names the field as one that the controller will not apply, writes the spec and exits 0

#### Scenario: Marked with false by hand

- **WHEN** the live claim carries `opmodel.dev/keep=false`
- **THEN** the command exits 2, and its `kubectl annotate` command ends with `--overwrite`

#### Scenario: The mark comes with the module

- **WHEN** a new version of the module brings the mark, and the live object does not have it
- **THEN** the spec is written, and nothing is said of the mark

#### Scenario: The module had the mark and no longer has it

- **WHEN** only the controller holds the annotation of the live object, and only the files set it now
- **THEN** the command exits 2, and says to take the mark out of the files, to apply, and to mark the object then

#### Scenario: The object is not there yet

- **WHEN** the object of the mark is not in the cluster
- **THEN** the command exits 2, and says to take the mark out of the files, to apply, and to mark the object then

#### Scenario: A value that keeps nothing

- **WHEN** the files set `opmodel.dev/keep: "false"`
- **THEN** it is named like every other field of the files, and the apply goes on

#### Scenario: The object cannot be read

- **WHEN** the read of the object is denied or gets no answer
- **THEN** the command writes nothing, names the object and exits 4 or 3

#### Scenario: A controller that does not know the mark

- **WHEN** the controller is older than 1.7.0
- **THEN** the refusal also says that it deletes marked objects

#### Scenario: An instance of the CLI

- **WHEN** the files of an instance of the CLI set the mark
- **THEN** it is applied as before

#### Scenario: An object that only the files bring

- **WHEN** the files bring a marked object that the module does not have
- **THEN** the command exits 2 when that object is in the cluster without the mark, and else names it as one that the controller will not apply
