# Spec Delta

## ADDED Requirements

### Requirement: A split replaces only its own files

`opm module build` and `opm instance build` with `--split` SHALL replace an existing target only when it is a regular file that is the same content, or holds one object with the same kind, API group and name that OPM manages; the namespace may differ. Else the command SHALL write nothing, name every such file and exit 2. It SHALL NOT follow a link.

#### Scenario: A second build

- **WHEN** a split is run again into the same folder
- **THEN** the files SHALL be replaced

#### Scenario: Another file is in the way

- **WHEN** a target holds another object, more than one object, no OPM label or is a link
- **THEN** the command SHALL write no file, name the target and exit 2

### Requirement: A split knows its own file of an object that OPM does not label as managed

When the rendered object carries no OPM `managed-by` value, a file of the same object SHALL also be replaced when its `managed-by` value equals that of the rendered object and both carry the same, non-empty module instance name label.

#### Scenario: A module states its own managed-by

- **WHEN** a module renders an object with `app.kubernetes.io/managed-by: Helm` and the split is run again
- **THEN** the file SHALL be replaced
