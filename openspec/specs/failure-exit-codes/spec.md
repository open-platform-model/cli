# failure-exit-codes Specification

## Purpose

Define the one table of failures and exit codes that every command follows, and the wording the commands share for them, so that a user and a script read the same failure the same way.

## Requirements

### Requirement: One failure has one exit code in every command

Every command SHALL give the same failure the same exit code: 2 broken input (does not parse or load, outside the schema, a platform that does not build); 3 a registry or cluster that cannot be reached or fails, or a corrupt download; 4 access denied; 5 not found (a named file or directory, an unpublished module or version, an instance, a Platform). A usage error stays 1. A refusal keeps the code its own requirement states.

#### Scenario: A path that does not exist

- **WHEN** a command that takes a file or directory is given one that does not exist, `-f` included
- **THEN** it exits 5 and names the path, and no cluster is asked

#### Scenario: A broken file

- **WHEN** a module, instance or values file does not parse
- **THEN** the command exits 2 and names the file with its line and column

#### Scenario: The cluster cannot be reached

- **WHEN** a command that needs the cluster gets no answer from it
- **THEN** it exits 3 and says `cannot reach the cluster at <server>`

#### Scenario: The cluster denies the request

- **WHEN** the cluster answers 401 or 403 to a read the command needs
- **THEN** the command exits 4

### Requirement: A corrupt download is named

A download whose content does not match its digest SHALL exit 3 and SHALL say that the download is corrupt.

#### Scenario: Digest mismatch

- **WHEN** a blob arrives changed
- **THEN** the command exits 3 and the message says the download from the registry is corrupt

### Requirement: An instance is named by namespace and name

Output and refusals SHALL name an instance by its namespace and name, also when the user addressed it by its UUID, and also for the instance that owns an object a command may not take. Where no ModuleInstance of that UUID can be read, the UUID SHALL stay. The UUID that an adopt annotation must be set to SHALL stay a UUID.

#### Scenario: Addressed by UUID

- **WHEN** `opm instance status <uuid>` finds the record
- **THEN** the output names the instance, and JSON output carries its name

#### Scenario: An object of another instance

- **WHEN** an apply is refused because another instance owns an object
- **THEN** the refusal says `instance <namespace>/<name>`

### Requirement: A refused registry is said to have refused

A registry that answers 401 or 403 SHALL give exit 4 with the `opm registry login` command and the registry's answer. A 403 that is a rate limit SHALL exit 3 and say to try again later. Before it says that nothing is published, a command SHALL list once more; after a failed load it SHALL ask only about modules that the error names, and keep that error in the message.

#### Scenario: Listing refused

- **WHEN** the registry answers 403 and a command looks a module up
- **THEN** it exits 4, names the path and `opm registry login <host>`, and does not say that nothing is published

#### Scenario: Another module is refused

- **WHEN** a load fails on a broken import while an unrelated dependency is refused
- **THEN** the command reports the broken import with its file and line, exit 2

#### Scenario: Rate limit

- **WHEN** the registry answers 403 with a rate limit
- **THEN** the command exits 3, shows the answer and says to try again later

### Requirement: A controller-managed instance with certainly no controller is said so

No controller is certain only when neither the controller's Deployment nor the earlier install's exists, and the Platform is not found, or was read and names no controller. Then `apply` SHALL write the spec and exit 2 at once, and `status` SHALL say so (`notRunning`). When neither Deployment exists but the Platform names a `controllerVersion`, both SHALL warn once that no controller Deployment was found and go on. Otherwise both SHALL behave as without this check.

#### Scenario: Apply without a controller

- **WHEN** a controller-managed instance is applied and no controller was ever installed
- **THEN** the spec is written, the command exits 2 at once and names `opm controller install`

#### Scenario: Status without a controller

- **WHEN** `opm instance status` runs on such an instance
- **THEN** it says that no controller is running

#### Scenario: A controller that may run elsewhere

- **WHEN** neither Deployment exists and the Platform names a `controllerVersion`
- **THEN** the command warns once, names `opm controller install`, and goes on: the apply succeeds when the instance becomes ready

#### Scenario: The earlier controller runs

- **WHEN** only the Deployment of the earlier install exists
- **THEN** neither command says that no controller is running

### Requirement: A panic ends in one sentence

When a command panics, the CLI SHALL print one sentence and exit 1. It SHALL print the trace only with `--verbose`.

#### Scenario: The evaluator panics

- **WHEN** a command panics without `--verbose`
- **THEN** no trace is printed and the exit code is 1
