# failure-exit-codes Specification

## Purpose

Define the one table of failures and exit codes that every command follows, and the wording the commands share for them, so that a user and a script read the same failure the same way.

## Requirements

### Requirement: An instance is named by namespace and name

Output and refusals SHALL name an instance by its namespace and name, also when the user addressed it by its UUID, and also for the instance that owns an object a command may not take. Where no ModuleInstance of that UUID can be read, the UUID SHALL stay. The UUID that an adopt annotation must be set to SHALL stay a UUID.

#### Scenario: Addressed by UUID

- **WHEN** `opm instance status <uuid>` finds the record
- **THEN** the output names the instance, and JSON output carries its name

#### Scenario: An object of another instance

- **WHEN** an apply is refused because another instance owns an object
- **THEN** the refusal says `instance <namespace>/<name>`

### Requirement: A controller-managed instance with certainly no controller is said so

No controller is certain only when neither the controller's Deployment nor the earlier install's exists, and no controller has stamped the Platform, where that can be read. Then `apply` SHALL write the spec and exit 2 at once, and `status` SHALL say so (`notRunning`). When neither Deployment exists but the Platform names a `controllerVersion`, both SHALL warn once that no controller Deployment was found and go on. Otherwise both SHALL behave as without this check.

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
