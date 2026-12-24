# Spec Delta

## MODIFIED Requirements

### Requirement: An instance that tracks no resource is shown

`opm instance status` SHALL show an instance with a written, empty inventory, or a controller-managed one, with 0 resources, and SHALL NOT report it as not found. Such an instance of the CLI SHALL be `Ready`.

#### Scenario: Empty instance of the CLI

- **WHEN** a CLI-owned record holds a written, empty inventory
- **THEN** the status SHALL be `Ready` with 0 resources

## ADDED Requirements

### Requirement: An unfinished apply is not Ready

A CLI-owned instance whose record holds an inventory and neither the render nor the configuration digest of an apply SHALL be `NotReady` with exit code 2, saying that the last apply did not finish.

#### Scenario: After a refused object

- **WHEN** the last apply wrote the record of what it applied and failed
- **THEN** the status SHALL be `NotReady` and SHALL say that the last apply did not finish

### Requirement: Versions are shown with a leading v

The applied and the wanted version SHALL be compared without regard to a leading `v` and shown with it.

#### Scenario: The controller records no v

- **WHEN** the status holds `0.2.0` as applied and the spec asks for `v0.2.0`
- **THEN** only one version SHALL be shown
