# Spec Delta

## MODIFIED Requirements

### Requirement: The delete of a provider in use is refused

Before anything is written, `opm instance delete` SHALL read the registrations that name the instance as provider and, for one that the platform may serve, the instances that require a contract it provides. When there is such an instance, the delete SHALL be refused with exit code 2, naming each as `<namespace>/<name>`, also on a dry run. A controller-managed instance SHALL be refused also without `spec.prune`. An instance that is being deleted SHALL NOT count.

#### Scenario: Provider with a consumer

- **WHEN** another instance requires a contract of the registration
- **THEN** the delete SHALL exit 2, name that instance and write nothing

#### Scenario: A user appears before the registration is deleted

- **WHEN** an instance starts to use a CLI-owned provider after the first check
- **THEN** the delete SHALL exit 2 and delete nothing
