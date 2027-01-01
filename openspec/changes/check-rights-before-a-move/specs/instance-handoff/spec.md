## ADDED Requirements

### Requirement: A right that the account lacks stops the move to the controller

Before a move to the controller the command SHALL ask the cluster whether the account may `get`, `list`, `watch`, `create`, `patch` and `delete` each kind of object that the controller will apply, in the namespace of the object. A missing right SHALL refuse the move, also with `--force`, and the output SHALL name the resource, the verbs and the namespace. `list` and `watch` SHALL only warn. `delete` SHALL only warn while `spec.prune` is `false`. An account that holds `get`, `patch` or `delete` only for the objects by their names SHALL count as holding it. A provider registration SHALL need no right, because the controller applies it as itself.

#### Scenario: An account without rights

- **WHEN** the account may do nothing and the app has a Deployment and a Service
- **THEN** the command exits 2, writes nothing to the cluster, and names `deployments.apps` and `services` with the verbs that are missing

#### Scenario: All rights

- **WHEN** the account holds all six for each kind
- **THEN** the check passes and standard output stays empty

#### Scenario: Only list and watch are missing

- **WHEN** the account lacks nothing but `list` and `watch`
- **THEN** the command warns and names them, and the move goes on

#### Scenario: Delete is missing and objects stay

- **WHEN** the account lacks only `delete` and `spec.prune` is `false`
- **THEN** the command warns, and the move goes on

#### Scenario: Delete is missing and objects go

- **WHEN** the account lacks only `delete` and the instance says nothing about `spec.prune`, which the move turns on
- **THEN** the command exits 2

#### Scenario: Rights by name

- **WHEN** the account may `patch` the Deployment `web` by its name only, and it is the only Deployment of the app
- **THEN** `patch` does not count as missing

#### Scenario: An object that the controller would delete

- **WHEN** the move would make the controller delete an object that the module no longer has, which `--force` accepts, and the account may not delete that kind
- **THEN** the command exits 2

#### Scenario: Together with other checks

- **WHEN** the Deployment was scaled by hand and the account lacks a right
- **THEN** the output shows both

#### Scenario: The question gets no answer

- **WHEN** a request for a right fails for another reason than a refusal
- **THEN** the command writes nothing, prints no YAML, and exits with the code of that request

### Requirement: The account must hold the rights that the roles of the app grant

For each Role and ClusterRole that the app brings, the account SHALL hold each right in it, in the namespace of the Role or in the whole cluster, or the verb `escalate` on that role. For each RoleBinding and ClusterRoleBinding to a role that the app does not bring, it SHALL hold the verb `bind` on that role, or each right in it when the caller may read the role. A right that is missing SHALL refuse the move, and the output SHALL name the role. A ClusterRole that aggregates others SHALL need `escalate`.

#### Scenario: A role of the app

- **WHEN** the app brings a Role that grants `get` on `secrets`, and the account may change Roles and may not `get` Secrets
- **THEN** the command exits 2 and names the Role

#### Scenario: A binding to a role of the cluster

- **WHEN** the app binds the ClusterRole `system:auth-delegator`, and the account neither may `bind` it nor holds its rights
- **THEN** the command exits 2 and names `system:auth-delegator`

### Requirement: The missing rights are printed as YAML on standard output

When a right is missing, standard output SHALL hold YAML that gives the account what it lacks, and nothing else, with `--dry-run` too. Applied with `kubectl apply`, it SHALL make the check pass. It SHALL bind the ClusterRole `edit` in the namespace of the objects when that gives a right that is missing, and add a Role or ClusterRole, with its binding, that holds every right the app needs and `edit` does not give. When the caller may not read `edit`, it SHALL hold every right that the app needs. It SHALL NOT replace what an earlier YAML of the command gave to the same account for another instance. The command SHALL NOT grant a right itself. Without a missing right standard output SHALL stay empty.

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

#### Scenario: Into a file

- **WHEN** the command runs with `--dry-run > rights.yaml` and a right is missing
- **THEN** the file holds only the YAML, the checks go to standard error, and the command exits 2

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
