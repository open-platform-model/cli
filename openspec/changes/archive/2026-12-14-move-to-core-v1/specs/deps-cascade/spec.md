## MODIFIED Requirements

### Requirement: The core pin moves to the core that the file's resulting catalog pins

`task -x deps:cascade` SHALL move the following pins in the working tree only. **Catalog and core as a consistent set.** `opmodel.dev/core@v1` SHALL move to the core version that the file's resulting catalog pins. A file without a catalog SHALL use `templates/minimal`'s resulting catalog. The source is workspace RELEASING.md, sections "The cascade" and "What each repo's task moves".

#### Scenario: Core already ahead of the catalog's pin stays

- **WHEN** a file pins a core newer than the core its catalog pins
- **THEN** that file's core is unchanged, and a warning names both versions

### Requirement: No pin moves backwards, past a hold, or holds a catalog back by a lower core hold

How every move behaves: No pin SHALL move backwards. No pin SHALL move past an in-date `.cascade-hold` `max`. When a hold on core is below the core a newer catalog pins, the catalog SHALL stay too, with a warning. The source is workspace RELEASING.md, sections "The cascade" and "What each repo's task moves".

#### Scenario: A hold on core holds the catalog

- **WHEN** `.cascade-hold` holds `opmodel.dev/core@v1` in date at the tree's core, and the newest catalog pins a newer core
- **THEN** no catalog or core pin changes, the task exits 3, and a warning says the catalog is held too

### Requirement: The pins script reports the catalog and core pins

`.tasks/cascade/pins.sh <ref>` SHALL report five pins, each `v`-prefixed: `opmodel.dev/catalogs/opm@v4` from `templates/minimal/cue.mod/module.cue`; `opmodel.dev/core@v1` from `templates/minimal/cue.mod/module.cue`. Source: workspace RELEASING.md, section "The cascade", "Title from diff class".

#### Scenario: Catalog and core are reported
- **WHEN** `.tasks/cascade/pins.sh <ref>` runs
- **THEN** it SHALL report `opmodel.dev/catalogs/opm@v4` and `opmodel.dev/core@v1`, each `v`-prefixed, from `templates/minimal/cue.mod/module.cue`

## ADDED Requirements

### Requirement: A move across a core major is made with the cue module commands

When the kernel moves to another core major, each tracked module file that pins core SHALL cross to the new core key with `cue mod get` and `cue mod tidy` in its own directory, in the change that moves the kernel. A consumer of a published test fixture SHALL take its module file from the fixture script. No pin SHALL be edited by hand. After the crossing, the task and the pin report SHALL name core under the new key only, and no hold SHALL remain.

#### Scenario: The pin report names core at major 1

- **WHEN** `.tasks/cascade/pins.sh WORKTREE` runs on the tree after the move
- **THEN** it prints one core row with the key `opmodel.dev/core@v1` and the version `v1.2.0`, and no row with the key `opmodel.dev/core@v2`

#### Scenario: The task finds nothing to move after the crossing

- **WHEN** `task -x deps:cascade` runs on the tree after the move, with the newest published versions equal to the tree's
- **THEN** it exits 3 and changes no file

#### Scenario: No hold is left

- **WHEN** the tree after the move is read
- **THEN** it holds no `.cascade-hold`, and `hack/kind-platform.yaml` names catalog `4.9.0`
