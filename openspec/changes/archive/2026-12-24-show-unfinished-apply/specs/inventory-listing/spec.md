# Spec Delta

## MODIFIED Requirements

### Requirement: The listing shows the controller's verdict

`opm instance list` SHALL show a controller-managed instance as `NotReady`, with the reason, unless its `Ready` condition describes the present spec and is `True`, and SHALL show the applied version beside the wanted one when they differ. An instance with a written, empty inventory that is not otherwise unready SHALL be `Ready (0/0)`. A CLI-owned instance whose last apply did not finish SHALL be `NotReady`.

#### Scenario: Failed instance in the list

- **WHEN** the `Ready` condition of a listed instance is `False`
- **THEN** its status SHALL be `NotReady` with the reason
