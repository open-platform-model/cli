## MODIFIED Requirements

### Requirement: The delete of a provider in use is refused

Before anything is written, `opm instance delete` SHALL look for instances that require a contract of a registration that names this instance as provider and that the platform may serve. When there is one, the delete SHALL be refused with exit code 2, naming each as `<namespace>/<name>`, also on a dry run. A controller-managed instance SHALL be refused also without `spec.prune`. An instance that is being deleted SHALL NOT count, unless its own delete is held for its users.

#### Scenario: Provider with a consumer

- **WHEN** another instance requires a contract of the registration
- **THEN** the delete SHALL exit 2, name that instance and write nothing

#### Scenario: A user appears before the registration is deleted

- **WHEN** an instance starts to use a CLI-owned provider after the first check
- **THEN** the delete SHALL exit 2 and delete nothing

#### Scenario: A user that is a held provider itself

- **WHEN** a user of the provider is being deleted and the controller holds it because others use it
- **THEN** the delete SHALL be refused and name that user

#### Scenario: A registration that is refused now

- **WHEN** the controller accepted the registration once and refuses it now
- **THEN** the registration has no users and the delete goes on
