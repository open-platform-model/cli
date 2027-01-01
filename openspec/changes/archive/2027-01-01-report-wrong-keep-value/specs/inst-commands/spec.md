## ADDED Requirements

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
