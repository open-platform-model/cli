## ADDED Requirements

### Requirement: Diff names a marked orphan of a controller-managed instance by the version of the controller

For an orphan of a controller-managed instance with `spec.prune` set that carries a keeping `opmodel.dev/keep` annotation, `opm instance diff` SHALL say that the mark keeps it when the controller knows the mark, that the controller removes it when the controller is older, and from which version a controller keeps it when the version cannot be read.

#### Scenario: The controller knows the mark

- **WHEN** a tracked, marked Secret is no longer rendered and the `Platform` reports a controller that knows the mark
- **THEN** its line says `kept: marked with opmodel.dev/keep`

#### Scenario: The controller is older

- **WHEN** the `Platform` reports the controller `1.6.0`
- **THEN** its line says that the controller removes it, and that controller `1.6.0` does not know the mark

#### Scenario: The version cannot be read

- **WHEN** the user may not read the `Platform`
- **THEN** its line names the version from which a controller keeps it, and says that an older controller removes it
