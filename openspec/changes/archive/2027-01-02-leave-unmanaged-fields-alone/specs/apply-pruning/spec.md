# apply-pruning

## MODIFIED Requirements

### Requirement: An apply leaves a keep mark that was set by hand

When a rendered object sets `opmodel.dev/keep` to another value than the live object, and the live object carries a mark that something other than the CLI or the controller set, `opm instance apply` and `opm module apply` SHALL apply the object without that annotation, so that the mark stays. All other fields of the object SHALL be applied. When the owner of the annotation cannot be read, the mark SHALL count as set by hand.

#### Scenario: Marked with kubectl

- **WHEN** the module sets `false`, a person set `true` with `kubectl annotate --overwrite`, and the instance is applied with a changed value
- **THEN** the changed value is stored, and the annotation still says `true`

#### Scenario: Applied twice

- **WHEN** the same instance is applied a second time
- **THEN** the annotation still says `true`, and the object is listed as unchanged

#### Scenario: The mark of an earlier version of the module

- **WHEN** an earlier version of the module set `true`, nobody else set it, and the new version sets `false`
- **THEN** the annotation says `false` after the apply

#### Scenario: A wrong value of the module

- **WHEN** a person set `true`, a version of the module sets `False`, and the next version sets `false` or leaves the annotation out
- **THEN** the annotation says `true` after each apply, and the apply of `False` reports that value as the one of the module and says that the mark set by hand stays

#### Scenario: The check before the first write

- **WHEN** an admission policy denies an object that carries `false`, the module sets `false` and a person set `true`
- **THEN** the check accepts the object and the apply goes through

#### Scenario: Marked while the apply takes over the fields of the controller

- **WHEN** a person sets `true` after the first read and the write of the apply conflicts with it
- **THEN** the apply reads the object again and leaves the mark

#### Scenario: The object cannot be read

- **WHEN** the module sets `false` and the read of the object fails with anything but "not found"
- **THEN** the apply does not send the object and names it in its error, and a mark in the cluster stays

#### Scenario: An object that the module marks cannot be read

- **WHEN** the module sets `true` and the read of the object fails
- **THEN** the apply does not send the object, so that the mark of the module stays

#### Scenario: Dry run

- **WHEN** the apply runs with `--dry-run` on an object marked by hand that has no other change
- **THEN** the object is listed as unchanged, and nothing is written

#### Scenario: A wrong value set by hand

- **WHEN** the module sets `false` and a person set `ture`
- **THEN** the value stays, and the apply reports it as not allowed

#### Scenario: An object marked by hand that names fields

- **WHEN** a person set `opmodel.dev/keep` to `true` and scaled an object whose annotation `opmodel.dev/unmanaged-fields` names `.spec.replicas`, and the module sets `false` and another number of replicas
- **THEN** the mark and the number of replicas stay after the apply, its dry run and the diff say so, and the other fields are those of the module
