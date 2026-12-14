## MODIFIED Requirements

### Requirement: A --platform directory with an older core gets a hint with the re-pin command

In the refusal of requirement "A platform pinning an older core fails as a validation failure with the library message", when the platform is a directory the user named with `--platform`, the command SHALL add a hint naming that directory and the exact `cue mod get opmodel.dev/core@<version>` command to run in it, where `<version>` is the core release the kernel was verified against (which satisfies every such floor, not only the one that fired).

#### Scenario: An older-core --platform directory is refused with the re-pin command

- **WHEN** `opm instance build` runs with `--platform <dir>` whose `cue.mod/module.cue` pins `opmodel.dev/core@v1` at `v1.1.0`
- **THEN** the command exits as a validation failure, prints `render failed` with the library's message naming `providedBy` and `1.2.0`, prints a hint naming `<dir>` and `cue mod get opmodel.dev/core@v1.2.0`, and prints no manifest

## ADDED Requirements

### Requirement: The render on core 1 was compared with the render before the move

The rendered objects of the three templates, of the podinfo fixture and of the module-apply test module SHALL have been compared between the cli before the move (core 2.0.0-beta.4, catalog 4.8.0) and after it (core 1.2.0, catalog 4.9.0). They SHALL differ in no line but the lines that hold the module's own version. The comparison SHALL live in the change as the record, made on a trial of the move and again on the built branch.

#### Scenario: The record shows the renders of the built branch

- **WHEN** the record of the comparison in the change is read
- **THEN** it names the two builds of the cli, the five modules, one sha256 for the rendered objects of each module before and after, and each line that differs, for the trial and for the built branch, and every such line holds the module's own version
