## ADDED Requirements

### Requirement: A module that lists no core at the major of the kernel fails as a validation failure

Every command that renders such a module SHALL exit 2 and print one finding under `render failed` that names the module and the core path of the kernel, and the core paths the module lists.

#### Scenario: A module with no core dependency

- **WHEN** a render runs on a module that lists no `opmodel.dev/core`
- **THEN** it exits 2, the finding names the module and core, and no manifest is printed

## MODIFIED Requirements

### Requirement: The CLI renders instances through one Kernel.Render call

The CLI SHALL render instances exclusively through `github.com/open-platform-model/library`'s kernel: one `Kernel.Render` call per render, taking a source-carrying instance and a source-carrying platform module, the CLI's runtime identity and the resolved skew policy; matching, execution and diagnostics happen inside that single build. The rendered resource set is the render result's compiled objects.

#### Scenario: Instance apply renders via the kernel

- **WHEN** `opm instance apply <file.cue>` runs
- **THEN** the rendered resource set SHALL be produced by `Kernel.Render`'s output, not by any `pkg/render` code

#### Scenario: Typed render causes keep their exit codes

- **WHEN** a render fails with unresolved demands or unmatched components
- **THEN** the command exits as a validation failure and prints the findings; a transform error or an over-subscribed provider contract exits the same way

## REMOVED Requirements

### Requirement: A module that lists no core at the major of the kernel fails as a validation failure with the library message

**Reason**: The refusal prints as a finding like every error of the kernel.

**Migration**: see the requirement that replaces it and the upgrade note.
