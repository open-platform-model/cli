# Spec Delta

## ADDED Requirements

### Requirement: Uninstall stops the controller before it removes finalizers

With `--remove-finalizers`, `opm controller uninstall` SHALL delete the controller Deployment and wait until the Deployment and its pods are gone before it removes any finalizer, because a running controller puts the finalizer back. Without the flag it SHALL NOT wait for the controller.

#### Scenario: Finalizers are removed after the controller stopped

- **WHEN** `opm controller uninstall --remove-finalizers` is run while the controller runs
- **THEN** no finalizer is removed while the controller Deployment or one of its pods exists
- **AND** an instance that got the finalizer while the controller stopped loses it too

#### Scenario: Controller Deployment already absent

- **WHEN** `opm controller uninstall --remove-finalizers` is run and the recorded Deployment does not exist and no controller pod exists
- **THEN** the finalizers are removed and the uninstall completes

### Requirement: Uninstall changes no instance while the controller may still run

The wait for the controller SHALL be bounded by `--timeout` (default 5m). On a timeout the command SHALL exit 1, name what still exists, change no instance and say that it can be run again. It SHALL also change no instance when the controller Deployment cannot be read, or exists and uninstall does not delete it.

#### Scenario: Controller pods outlive the timeout

- **WHEN** a controller pod still exists when `--timeout` has passed
- **THEN** the command SHALL exit 1 naming the pod
- **AND** no instance SHALL be changed and the instance record SHALL still exist
- **AND** a later run SHALL succeed once the pod is gone

#### Scenario: Controller Deployment that uninstall may not delete

- **WHEN** the running controller Deployment is adopted by another instance, or the record does not list it
- **THEN** the command SHALL exit 2 and change nothing

#### Scenario: Unreadable controller Deployment

- **WHEN** `--remove-finalizers` is given and reading the controller Deployment fails with Forbidden
- **THEN** the command SHALL exit 4 and change nothing

## MODIFIED Requirements

### Requirement: Uninstall removes only the cleanup finalizer on request

With `--remove-finalizers`, `opm controller uninstall` SHALL, once the controller has stopped, attempt to remove exactly the `opmodel.dev/cleanup` finalizer (leaving all other finalizers intact) from every instance that carries it, state that the instances and their workloads are now orphaned, and then delete the remaining recorded objects only if every such instance was successfully stripped.

#### Scenario: Override strips only the controller's finalizer

- **WHEN** `opm controller uninstall --remove-finalizers` is run while an instance carries both `opmodel.dev/cleanup` and a foreign finalizer
- **THEN** `opmodel.dev/cleanup` is removed from the instance, the foreign finalizer remains
- **AND** the command states the orphaning consequence and proceeds with the uninstall

#### Scenario: Partial finalizer-removal failure blocks the delete step

- **WHEN** `--remove-finalizers` is given and stripping the finalizer fails for one of several armed instances
- **THEN** the command still attempts every armed instance rather than stopping at the first failure
- **AND** the returned error names every instance that failed
- **AND** apart from the Deployment, the controller's recorded objects and its record are not deleted unless every armed instance was successfully stripped

### Requirement: Uninstall keeps the record when a recorded object could not be read

When `opm controller uninstall` cannot read an object its instance record lists (an error other than NotFound), it SHALL list that object with the error and not delete it, delete the other recorded objects, keep the instance record, exit 1 and not report the controller uninstalled. With `--remove-finalizers`, an unreadable controller Deployment stops the command before any delete.

#### Scenario: Unreadable recorded object keeps the record

- **WHEN** `opm controller uninstall` runs and reading the recorded ClusterRole fails with Forbidden
- **THEN** the recorded ServiceAccount and Deployment SHALL be deleted
- **AND** the ClusterRole SHALL be listed with the Forbidden error and SHALL NOT be deleted
- **AND** the instance record SHALL NOT be deleted
- **AND** the command SHALL exit 1 without reporting the controller uninstalled
