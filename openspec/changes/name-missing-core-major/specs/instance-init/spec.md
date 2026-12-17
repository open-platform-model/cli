# Spec Delta

## ADDED Requirements

### Requirement: Init takes one core major from the module file of the selected release

When the module file of the selected release lists `opmodel.dev/core` at several majors, `opm instance init` SHALL take the core major that the CLI renders against when the release lists it, and otherwise the highest core major that the release lists. The instance file SHALL import core at that major, and `cue.mod/module.cue` SHALL pin core at the version that the release lists for it. The written files SHALL be the same in every run. A release that lists no core SHALL be refused.

#### Scenario: The release lists the core major of the CLI and another one

- **WHEN** the CLI renders against core v1 and the selected release lists `opmodel.dev/core@v1` at `v1.2.0` and `opmodel.dev/core@v2` at `v2.0.0-beta.4`
- **THEN** the package imports `opmodel.dev/core@v1` and pins it at `v1.2.0`, in every run

#### Scenario: The release lists two core majors and neither is the core major of the CLI

- **WHEN** the CLI renders against core v1 and a release that the user pinned lists `opmodel.dev/core` at major v2 and at major v3
- **THEN** the package takes core at major v3, at the version that the release lists for it

#### Scenario: A release with one core major keeps its core

- **WHEN** the selected release lists `opmodel.dev/core` at one major
- **THEN** the package imports core at that major and pins the version that the release lists, as before

#### Scenario: A release with no core dependency is refused

- **WHEN** the module file of the selected release lists no `opmodel.dev/core` dependency
- **THEN** init is refused with a message that names the module version and says that it declares no `opmodel.dev/core` dependency, and no file is written
