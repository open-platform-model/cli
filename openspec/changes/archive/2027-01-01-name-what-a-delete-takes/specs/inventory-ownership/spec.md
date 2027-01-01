## ADDED Requirements

### Requirement: The dry run of a thin-editor apply names marked objects by the version of the controller

With `spec.prune` set, the dry run SHALL read the live objects that the render no longer holds. One that a keeping `opmodel.dev/keep` annotation holds SHALL be listed as kept when the controller knows the mark, as removed when the controller is older, and, when the version cannot be read, as kept only from the version that knows the mark. An object that cannot be read SHALL be listed as without a mark, and SHALL NOT fail the dry run.

#### Scenario: A marked object leaves the render

- **WHEN** a tracked, marked Secret is not in the render, `spec.prune` is true and the controller knows the mark
- **THEN** the dry run lists it as kept, with the mark as the reason, and does not count it as one the controller would remove

#### Scenario: The controller is older than the mark

- **WHEN** the same dry run finds the controller `1.6.0`
- **THEN** the Secret is listed as one the controller would remove, and a warning says that this controller does not know the mark

#### Scenario: A marked claim with the data policy Delete

- **WHEN** a tracked, marked PersistentVolumeClaim is not in the render, `spec.dataPolicy` is `Delete` and the controller knows the mark
- **THEN** it is listed as kept
