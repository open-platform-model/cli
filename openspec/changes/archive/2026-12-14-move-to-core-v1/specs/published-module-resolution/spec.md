## MODIFIED Requirements

### Requirement: A major with no selectable release, no core dependency or a different core major is skipped, and the command exits 2 when every major is skipped

A major SHALL be skipped when it holds no selectable release, declares no `opmodel.dev/core` dependency, or declares a different core major. When every major is skipped, the command SHALL exit 2 naming each major and why it was skipped. (Requirement: Without `--version` the command walks the majors from highest to lowest and selects the first major on the core major the CLI renders against)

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

### Requirement: After resolving, the command reports the choice and the skipped higher majors on standard error

After resolving, the command SHALL report one line naming the module path, the selected major and version, and how it was chosen (pinned, newest in the named major, or highest major on the CLI's core major), followed by one line per higher major it skipped with the reason. The report SHALL go to standard error, so manifests or other data a command writes to standard output stay parseable.

**Source**: enhancement 0016 ("`opm instance init` mirrors `opm module init`, takes a major-free module path, and floats to the highest core-compatible major when no version is given").

#### Scenario: Report names the selection

- **WHEN** `opm module build opmodel.dev/modules/web_app` resolves to `1.0.4` in major v1 as the highest major on core v1
- **THEN** standard error carries a line naming `opmodel.dev/modules/web_app`, `v1`, `1.0.4` and that it is the highest major on core v1, and standard output carries only manifests
