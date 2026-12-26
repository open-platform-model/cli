## MODIFIED Requirements

### Requirement: The catalog pin moves to the newest published catalog in its major

`task -x deps:cascade` SHALL move the following pins in the working tree only. **Catalog and core as a consistent set.** `opmodel.dev/catalogs/opm@v5` and `opmodel.dev/catalogs/opm@v4` SHALL each move to the newest published catalog of its own major, resolved against `templates/minimal` for major 5 and `hack/platform` for major 4. A file SHALL never cross a major. The source is workspace RELEASING.md, sections "The cascade" and "What each repo's task moves".

#### Scenario: The catalog pin moves
- **WHEN** a newer catalog is published in its major
- **THEN** the files that pin that major SHALL move to it, and no file of the other major SHALL change

### Requirement: The pins script reports the catalog and core pins

`.tasks/cascade/pins.sh <ref>` SHALL report six pins, each `v`-prefixed: `opmodel.dev/catalogs/opm@v5` from `templates/minimal/cue.mod/module.cue`; `opmodel.dev/catalogs/opm@v4` from `hack/platform/cue.mod/module.cue`; `opmodel.dev/core@v1` from `templates/minimal/cue.mod/module.cue`. Source: workspace RELEASING.md, section "The cascade", "Title from diff class".

#### Scenario: Catalog and core are reported
- **WHEN** `.tasks/cascade/pins.sh <ref>` runs
- **THEN** it SHALL report `opmodel.dev/catalogs/opm@v5` and `opmodel.dev/core@v1` from `templates/minimal/cue.mod/module.cue` and `opmodel.dev/catalogs/opm@v4` from `hack/platform/cue.mod/module.cue`, each `v`-prefixed

### Requirement: Each pin of the pins script is of class shipped with no label

`.tasks/cascade/pins.sh <ref>` SHALL report six pins, each `v`-prefixed. Each pin SHALL be of class `shipped` except `opmodel.dev/catalogs/opm@v4`, which only test trees pin and which SHALL be of class `test`. No pin SHALL have a label. Source: workspace RELEASING.md, section "The cascade", "Title from diff class".

#### Scenario: Class of a reported pin
- **WHEN** `.tasks/cascade/pins.sh <ref>` reports a pin
- **THEN** each pin SHALL be of class `shipped`, except catalog 4 of class `test`, with no label

### Requirement: Templates and the podinfo fixture get a new version when their tree differs from the merge base

The three templates (`opmodel.dev/templates/<name>@v2`) and the podinfo fixture (`testing.opmodel.dev/modules/cli/podinfo@v0`) SHALL get a new version through `opm module version set` whenever their tree differs from the merge base of `CASCADE_BASE` (default `origin/main`), apart from the `Version:` line itself. Source: workspace RELEASING.md, section "The cascade", "The receiver" ("Version advances happen once per PR").

#### Scenario: First run advances each changed module once

- **WHEN** the catalog moves in the templates and the podinfo fixture, and their declared versions are published
- **THEN** each of the four identity files carries the next patch version
- **AND** the podinfo pin in both consumers equals the fixture's new version

### Requirement: The new version is one patch above the merge base's, or the merge base's when unpublished

The new version of the three templates (`opmodel.dev/templates/<name>@v2`) and the podinfo fixture (`testing.opmodel.dev/modules/cli/podinfo@v0`) SHALL be one patch above the merge base's declared version when that version is published. It SHALL be the merge base's version when that version is not yet published. Source: workspace RELEASING.md, section "The cascade", "The receiver" ("Version advances happen once per PR").

#### Scenario: The target version
- **WHEN** a template tree differs from the merge base
- **THEN** the new version SHALL be one patch above the merge base's declared version when that version is published, and the merge base's version when it is not yet published
