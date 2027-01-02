## ADDED Requirements

### Requirement: An apply remembers the version that it applied

After `opm instance apply` or `opm module apply` has written the record of an instance that the CLI looks after, it SHALL bring `status.revisions` up to date by the rules of the library package `opm/k8s/revisions`, with a limit of ten. A new revision SHALL hold the module, the version, the values, the time and the render digest. This SHALL need no flag.

#### Scenario: A new instance

- **WHEN** an instance is applied for the first time
- **THEN** its list holds revision 1 with the module, the version, the values and the digest

#### Scenario: A changed value

- **WHEN** the instance is applied again with another value
- **THEN** the list holds one more revision, and the earlier one still has the earlier value

#### Scenario: Nothing changed

- **WHEN** the same files are applied again
- **THEN** the list is as it was

### Requirement: An apply that did not finish is remembered too

An apply that the cluster refused midway, or that was interrupted after its first object, SHALL be remembered as one that went through, because the record then holds that version. A dry run and an apply that is refused before its first write SHALL add nothing.

#### Scenario: The cluster refuses one object midway

- **WHEN** the apply of a changed version writes one object and the cluster refuses the next
- **THEN** the command fails as before, and the list holds the new version as its newest revision, never seen healthy

#### Scenario: The same version after that

- **WHEN** the same files are applied again and everything goes through
- **THEN** the list has no further revision

#### Scenario: A dry run

- **WHEN** `--dry-run` is given
- **THEN** the list is as it was

### Requirement: The list is written whole and never over the work of another writer

The list SHALL be written in a request of its own that replaces it as a whole and that the API server refuses when the record changed since it was read. After such a refusal, or when the answer is lost, the record SHALL be read again and the list be worked out anew from it. The values SHALL be kept exactly, also `null`, empty objects and large whole numbers. When the record holds another version or another owner than the one that was applied, the CLI SHALL leave the list alone.

#### Scenario: The record changes in between

- **WHEN** the controller writes a condition between the read and the write of the list
- **THEN** the list is written in the next try, with one new revision

#### Scenario: The answer is lost

- **WHEN** the API server stores the list and the connection breaks before the answer
- **THEN** the list holds the new revision once

#### Scenario: A value that is null

- **WHEN** the values hold a field that is `null`
- **THEN** the entry holds it too

#### Scenario: Another command was faster

- **WHEN** the record holds the values of another apply by the time the list is written
- **THEN** this command leaves the list as it is

### Requirement: An apply does not fail because of the list

When the list cannot be written, the apply SHALL warn that this version is not remembered, and SHALL end as it would have without the list. When the definition of ModuleInstance in the cluster has no `status.revisions`, the apply SHALL say once that nothing is remembered and name `opm controller install --crds-only`, and SHALL send no list.

#### Scenario: The write of the list is refused

- **WHEN** the API server refuses the list and everything else went well
- **THEN** the command warns and exits 0

#### Scenario: An older definition

- **WHEN** the definition has no `status.revisions`
- **THEN** the apply goes through, one line names the command that updates the definition, and no request holds the list

### Requirement: The controller's own instance is not remembered

`opm controller install` SHALL NOT add a revision: an earlier controller is brought back with `opm controller install --version`.

#### Scenario: The controller is installed

- **WHEN** `opm controller install` applies the controller
- **THEN** its record has no `status.revisions`

### Requirement: A version that was seen healthy says so

An entry SHALL get `healthyAt` when every object of the instance is healthy by the rule of `opm instance status`. The CLI SHALL look at that after `--wait` ended well, for the version that it applied, and right before the first write of an apply that changes the instance, for the version that the record holds. When an object is missing or cannot be read, the entry SHALL stay without it. A time that is there already SHALL stay.

#### Scenario: With --wait

- **WHEN** an apply with `--wait` ends well
- **THEN** the newest revision has `healthyAt`

#### Scenario: Before the next version

- **WHEN** a healthy instance that was applied without `--wait` gets another version
- **THEN** the revision before the new one has `healthyAt`

#### Scenario: Not healthy before the next version

- **WHEN** one object of the instance is not healthy at that moment
- **THEN** the revision before the new one has no `healthyAt`

#### Scenario: An object that may not be read

- **WHEN** one object cannot be read at that moment
- **THEN** the revision before the new one has no `healthyAt`, and the apply goes on

### Requirement: The catalogs are noted where no Platform names them

When an instance is built without a `Platform` in the cluster and without `--platform`, its entry SHALL note the path and the version of each catalog that it was built with. Else it SHALL note none.

#### Scenario: A cluster without a Platform

- **WHEN** the files of the instance pin the catalog `opmodel.dev/catalogs/opm@v4` at v4.11.0
- **THEN** the entry holds that path and that version

#### Scenario: A cluster with a Platform

- **WHEN** the instance was built with the Platform of the cluster
- **THEN** the entry notes no catalog

### Requirement: `opm instance history` shows the versions without their values

`opm instance history <name>` SHALL list the revisions of an instance of either owner, oldest first, with number, version, the time it was applied, whether it was seen healthy, and what changed since the revision before: `module`, `version` and the names of the settings. It SHALL mark the one that runs now: the newest one, when it is the version that the record holds. `-o` SHALL take `table`, `wide`, `yaml` and `json`. No format of the list SHALL hold a value.

#### Scenario: Three revisions

- **WHEN** the second revision changed the version and the third one `image.tag`
- **THEN** the table says `version` and `image.tag` in their lines, and the third line says that it runs now

#### Scenario: A setting that holds a password

- **WHEN** the values of a revision hold `password: hunter2` and the next one another password
- **THEN** the output says `password` in every format, and neither value

#### Scenario: JSON

- **WHEN** `-o json` is given
- **THEN** standard output is one JSON object with `name`, `namespace`, `owner` and `revisions`, and each revision has `revision`, `module`, `appliedAt`, `changed` and `current`

#### Scenario: Nothing is remembered yet

- **WHEN** the instance has no list
- **THEN** the command says so and exits 0, and with `-o json` the list is empty

#### Scenario: A definition without the list

- **WHEN** the instance has no list and the definition has no `status.revisions`
- **THEN** the command exits 2 and names `opm controller install --crds-only`

#### Scenario: No such instance

- **WHEN** no ModuleInstance has that name in the namespace
- **THEN** it exits 5

### Requirement: `--revision` shows one version with its values

`opm instance history <name> --revision <n>` SHALL show that revision with its values. With `-o yaml` standard output SHALL be a values file that `-f` takes. With `-o json` it SHALL be the entry with its `values`.

#### Scenario: A file for -f

- **WHEN** `--revision 2 -o yaml` is given
- **THEN** standard output is YAML with the values of revision 2 under `values`

#### Scenario: No such revision

- **WHEN** the list has no such number
- **THEN** the command exits 5 and names the numbers that there are
