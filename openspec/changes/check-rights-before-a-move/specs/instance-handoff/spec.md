## ADDED Requirements

### Requirement: A right that the account lacks stops the move to the controller

Before a move to the controller the command SHALL ask the cluster whether the account may `get`, `list`, `watch`, `create`, `patch` and `delete` each kind of object that the controller will apply, in the namespace of the object. A missing right SHALL refuse the move, also with `--force`, and the output SHALL name the resource, the verbs and the namespace. A provider registration SHALL need no right, because the controller applies it as itself.

#### Scenario: An account without rights

- **WHEN** the account may do nothing and the app has a Deployment and a Service
- **THEN** the command exits 2, writes nothing to the cluster, and names `deployments.apps` and `services` with the verbs that are missing

#### Scenario: All rights

- **WHEN** the account holds all six for each kind
- **THEN** the check passes and standard output stays empty

#### Scenario: Delete is missing and objects go

- **WHEN** the account lacks only `delete` and the instance says nothing about `spec.prune`, which the move turns on
- **THEN** the command exits 2

#### Scenario: An object that the controller would delete

- **WHEN** the move would make the controller delete an object that the module no longer has, which `--force` accepts, and the account may not delete that kind
- **THEN** the command exits 2

#### Scenario: Together with other checks

- **WHEN** the Deployment was scaled by hand and the account lacks a right
- **THEN** the output shows both

#### Scenario: The question gets no answer

- **WHEN** a request for a right fails for another reason than a refusal
- **THEN** the command writes nothing, prints no YAML, and exits with the code of that request

### Requirement: A right that the controller does not use yet only warns

A missing `list` or `watch` SHALL only warn, and so SHALL a missing `delete` while `spec.prune` is `false`. An account that holds `get`, `patch` or `delete` only for the objects by their names SHALL count as holding it.

#### Scenario: Only list and watch are missing

- **WHEN** the account lacks nothing but `list` and `watch`
- **THEN** the command warns and names them, and the move goes on

#### Scenario: Delete is missing and objects stay

- **WHEN** the account lacks only `delete` and `spec.prune` is `false`
- **THEN** the command warns, and the move goes on

#### Scenario: Rights by name

- **WHEN** the account may `patch` the Deployment `web` by its name only, and it is the only Deployment of the app
- **THEN** `patch` does not count as missing

### Requirement: The account must hold the rights that the roles of the app grant

For each Role and ClusterRole that the app brings, the account SHALL hold each right in it, in the namespace of the Role or in the whole cluster, or the verb `escalate` on that role. A missing right SHALL refuse the move, and the output SHALL name the role.

#### Scenario: A role of the app

- **WHEN** the app brings a Role that grants `get` on `secrets`, and the account may change Roles and may not `get` Secrets
- **THEN** the command exits 2 and names the Role

#### Scenario: A role that takes its rights from others

- **WHEN** the app brings a ClusterRole with an `aggregationRule`, and the account may not `escalate` it
- **THEN** the command exits 2, and the YAML lets the account `escalate` it

### Requirement: The account may bind the roles that the app binds

For each RoleBinding and ClusterRoleBinding of the app, the account SHALL hold the verb `bind` on the role, or each right in it when the caller may read the role. Else the command SHALL refuse the move and name the role. A role of the app whose rights the account holds SHALL need no `bind`.

#### Scenario: A role that the account may only escalate

- **WHEN** the app brings a Role and a RoleBinding to it, and the account may `escalate` that Role, and neither may `bind` it nor holds its rights
- **THEN** the command exits 2, and the YAML lets the account `bind` it

#### Scenario: A binding to a role of the cluster

- **WHEN** the app binds the ClusterRole `system:auth-delegator`, and the account neither may `bind` it nor holds its rights
- **THEN** the command exits 2 and names `system:auth-delegator`

### Requirement: The missing rights are printed as YAML on standard output

When a right is missing, standard output SHALL hold YAML that gives the account what it lacks, and nothing else, with `--dry-run` too. Applied with `kubectl apply`, it SHALL make the check pass. Without a missing right standard output SHALL stay empty. The command SHALL NOT grant a right itself.

#### Scenario: Into a file

- **WHEN** the command runs with `--dry-run > rights.yaml` and a right is missing
- **THEN** the file holds only the YAML, the checks go to standard error, and the command exits 2

### Requirement: The YAML binds `edit` and adds what it lacks

The YAML SHALL bind the ClusterRole `edit` in the namespace of the objects when that gives a right that is missing, and add a Role or ClusterRole, with its binding, that holds every right the app needs and `edit` does not give. When the caller may not read `edit`, it SHALL hold every right that the app needs. It SHALL NOT replace what an earlier YAML of the command gave.

#### Scenario: What `edit` gives

- **WHEN** the account has no rights and the app has a Deployment and a Service
- **THEN** standard output holds one RoleBinding of `edit` to the account, and no role

#### Scenario: What `edit` lacks

- **WHEN** the app also has a Role that grants `get` on `pods`
- **THEN** standard output also holds a Role with the six verbs on `roles`, and its RoleBinding

#### Scenario: An object without a namespace

- **WHEN** the app has a CustomResourceDefinition
- **THEN** standard output holds a ClusterRole for it and its ClusterRoleBinding

#### Scenario: `edit` cannot be read

- **WHEN** the caller may not read the ClusterRole `edit`
- **THEN** standard output holds the RoleBinding of `edit` and a Role with every right that the app needs in the namespace

#### Scenario: Two instances with one account

- **WHEN** the YAML for a second instance with the same account is applied after that for the first
- **THEN** the account still has the rights for the first

### Requirement: The account is checked that the controller will use

The command SHALL check the account of `--service-account`, else the one in `spec.serviceAccountName`, else the one that the controller uses by default, else the ServiceAccount of the controller itself. Without an account from the flag or the instance it SHALL say as whom the controller will work, recommend an account for the app, and go on when that one has the rights. When an account of the namespace does not exist, the command SHALL refuse the move, and the YAML SHALL hold the ServiceAccount.

#### Scenario: The account of the instance

- **WHEN** no flag is given and `spec.serviceAccountName` is `old-applier`
- **THEN** the rights of `old-applier` are checked

#### Scenario: A default account

- **WHEN** neither names an account and the controller runs with `--default-service-account=applier`
- **THEN** the rights of `applier` in the namespace of the instance are checked, the command recommends an account for the app, and the move goes on

#### Scenario: The controller's own rights

- **WHEN** there is no default account either and the controller has admin rights
- **THEN** the command recommends an account for the app, and the move goes on

#### Scenario: The controller cannot be seen

- **WHEN** no account is named and the caller may not read the Deployment of the controller
- **THEN** the command warns that the rights were not checked, and the move goes on

#### Scenario: An account that does not exist

- **WHEN** `--service-account` names an account that the namespace does not have
- **THEN** the command exits 2, and standard output holds the ServiceAccount beside its missing rights

### Requirement: A caller who may not ask about rights can move an instance

When the cluster refuses to tell the caller what the account may do, or whether it exists, the command SHALL warn, name what was not checked, and go on. When another right is known to be missing, the move SHALL be refused, and the YAML SHALL hold the rights that could not be checked too.

#### Scenario: The role `edit`

- **WHEN** the caller may not create `localsubjectaccessreviews`
- **THEN** the command warns, and the move goes on

#### Scenario: Only a part can be asked

- **WHEN** the caller may ask in the namespace and not for the whole cluster, and the app has a ClusterRole
- **THEN** the rights in the namespace are checked, and the command warns that those for the whole cluster were not

## MODIFIED Requirements

### Requirement: `opm instance handoff` moves an instance to the owner that `--to` names

`opm instance handoff <name> --to controller|cli` SHALL move one instance between the CLI and the controller. `--to` SHALL be required and take exactly these two values. The instance SHALL be named as for the other commands that read the cluster. Progress and results SHALL go to standard error, and nothing to standard output but the YAML that gives an account its missing rights.

#### Scenario: No target

- **WHEN** the command runs without `--to`, or with another value
- **THEN** it exits 1, names the two values and reads nothing from the cluster

#### Scenario: No such instance

- **WHEN** no ModuleInstance has that name in the namespace
- **THEN** it exits 5

#### Scenario: An account for the CLI

- **WHEN** `--to cli` is combined with `--service-account`
- **THEN** it exits 1 and changes nothing

#### Scenario: An instance that is being deleted

- **WHEN** the ModuleInstance has a deletion timestamp
- **THEN** it exits 2 and changes nothing

#### Scenario: A CLI older than the controller

- **WHEN** the CLI is of an earlier minor version than the controller that serves the cluster
- **THEN** the command is refused as `opm instance apply` is, and changes nothing
