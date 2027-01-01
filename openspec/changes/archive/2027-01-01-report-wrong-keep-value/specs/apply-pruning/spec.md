## ADDED Requirements

### Requirement: An apply reports a keep annotation with a value that is not allowed

`opm instance apply` and `opm module apply`, and the dry run of each, SHALL warn once for each applied object whose stored `opmodel.dev/keep` annotation has a value other than `true` and `false`, also when the value was set by hand. The warning SHALL name the object, the value in quotes and the two allowed values, and SHALL say that the object is kept until the value is corrected. The exit code SHALL NOT change.

#### Scenario: The module sets a wrong value

- **WHEN** a rendered Secret carries `opmodel.dev/keep: "yes"`
- **THEN** the apply prints one warning that names the Secret and `"yes"`, and exits 0

#### Scenario: A value set by hand

- **WHEN** a rendered object has no annotation and the live object carries `opmodel.dev/keep=ture`
- **THEN** the apply prints the warning

#### Scenario: Dry run

- **WHEN** the same apply runs with `--dry-run`
- **THEN** it prints the same warning and writes nothing

#### Scenario: Allowed values

- **WHEN** the values are `true` and `false`
- **THEN** no such warning is printed

### Requirement: An apply reports the wrong value of a stale object that it keeps

When the prune, or its preview, keeps a stale object because of its `opmodel.dev/keep` annotation and the value is neither `true` nor `false`, the command SHALL print the same warning for it, once. A failed read of the object SHALL NOT fail the apply.

#### Scenario: A stale object with a wrong value

- **WHEN** a stale Secret and a stale PersistentVolumeClaim carry `opmodel.dev/keep=ture`
- **THEN** both are listed as kept, and one warning is printed for each
