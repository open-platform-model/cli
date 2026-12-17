# Spec Delta

## MODIFIED Requirements

### Requirement: Without `--version` the command walks the majors from highest to lowest and selects the first major on the core major the CLI renders against

Without `--version`, the command SHALL list the module's published versions across all majors and walk the majors from highest to lowest. For each major it takes the newest release (as the float defines it) and reads that release's declared dependencies. It SHALL select the first major whose release lists `opmodel.dev/core` at the core major this CLI build renders against. A release that lists core at several majors counts as built on each of them.

**Source**: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: The first core-compatible major is selected

- **WHEN** `--version` is not given and several majors of the module are published
- **THEN** the command lists the published versions across all majors, walks the majors from highest to lowest and selects the first major whose release lists `opmodel.dev/core` at the core major this CLI build renders against

#### Scenario: A release that lists core at two majors is selected by a CLI on either major

- **WHEN** `--version` is not given and the newest release of the highest major lists `opmodel.dev/core` at major v1 and at major v2
- **THEN** a CLI that renders against core v1 selects that release, a CLI that renders against core v2 selects it too, and the selection is the same in every run

### Requirement: A major with no selectable release, no core dependency or a different core major is skipped, and the command exits 2 when every major is skipped

A major SHALL be skipped when it holds no selectable release, declares no `opmodel.dev/core` dependency, or lists core only at other majors, a reason that SHALL name each listed core major, lowest first. When every major is skipped, the command SHALL exit 2 naming each major and why it was skipped. (Requirement: Without `--version` the command walks the majors from highest to lowest and selects the first major on the core major the CLI renders against)

**Source**: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: Newer major on an incompatible core is skipped

- **WHEN** the CLI renders against core v1, major v2 of a module depends on core v2, and major v1 depends on core v1
- **THEN** the newest release of v1 is selected, and v2 is reported as skipped because it requires core v2

#### Scenario: Major without a core dependency is skipped

- **WHEN** the highest major of a module declares no `opmodel.dev/core` dependency and the next major depends on the CLI's core major
- **THEN** the next major's newest release is selected, and the higher major is reported as skipped because it declares no core dependency

#### Scenario: Nothing compatible

- **WHEN** no major of the module depends on the CLI's core major
- **THEN** the command exits 2 and lists every major with its skip reason

#### Scenario: The skip reason names every core major that the release lists

- **WHEN** the CLI renders against core v1, and the newest release of a higher major lists `opmodel.dev/core` at major v2 and at major v3
- **THEN** that major is reported as skipped because it requires core v2 or v3, with the same words in every run
