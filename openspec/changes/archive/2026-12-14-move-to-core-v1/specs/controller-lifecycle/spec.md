## ADDED Requirements

### Requirement: The pinned controller module is built on the core major of the kernel

The controller module version that a CLI release pins SHALL be built on the core major of that release's kernel, so that install, the pin task and the release pin check render it with the kernel of the tree. The controller release that the pinned module deploys SHALL be built on the same core major.

#### Scenario: The release pin check renders the pinned module

- **WHEN** `task deps:release-check` runs on the tree after the move
- **THEN** it exits 0: the registry serves the pinned module, the pin records the controller release that the module deploys, the kernel of the tree renders the module, and the embedded CRD manifests equal that render

#### Scenario: The cluster check installs the pinned module

- **WHEN** the check `E2E (kind, embedded operator)` runs on the pull request of the move
- **THEN** `opm controller install` installs the pinned module with the cli of the tree, the controller becomes ready, the Platform with catalog `4.9.0` becomes ready, and every cluster test passes
