## MODIFIED Requirements

### Requirement: Runtime identity in rendered output

The CLI SHALL inject its runtime identity (`opm-cli`) into the kernel render context, so rendered resources carry the CLI's runtime provenance the same way controller-rendered resources carry `opm-controller`. `opm instance diff` on a controller-owned instance is the one exception.

#### Scenario: Runtime label distinguishes actor

- **WHEN** the CLI renders an instance
- **AND** the command is not `opm instance diff` on a controller-owned instance
- **THEN** the render context's runtime identity SHALL be `opm-cli`

#### Scenario: Instance diff of a controller-owned instance renders as the controller

- **WHEN** `opm instance diff` renders an instance whose ModuleInstance has no `spec.owner: cli`
- **THEN** the render context's runtime identity SHALL be `opm-controller`, so the diff compares with what the controller applies

#### Scenario: Empty chosen runtime name is refused

- **WHEN** a runtime-name chooser returns an empty name and no error
- **THEN** the render SHALL fail as a general error, SHALL NOT fall back to `opm-cli`, and no object is rendered
