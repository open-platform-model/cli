## ADDED Requirements

### Requirement: An apply of a version that was left stops

Before its first write, `opm instance apply` and `opm module apply` SHALL ask `LeftBehind` of the library package `opm/k8s/revisions` whether somebody went back from the version that they would apply. If so, they SHALL change nothing and exit 2, each time. The message SHALL name the revision, the time of the way back, `--allow-rolled-back`, and the command that shows the values that run now, and SHALL NOT hold a value. This SHALL hold for an instance of either owner, and with `--dry-run`.

#### Scenario: The same files after a way back

- **WHEN** somebody went back from revision 3 to 2, and the files of revision 3 are applied twice
- **THEN** both applies exit 2, name revision 3 and the flag, and no object, no field of the record and no revision changes

#### Scenario: A change in the files

- **WHEN** one value in those files is another one
- **THEN** the apply goes through as a new revision

#### Scenario: The version that runs

- **WHEN** the files hold the version that came back
- **THEN** the apply goes through and adds no revision

#### Scenario: A newer catalog alone

- **WHEN** the same files give other objects because the catalog of the platform is newer
- **THEN** the apply exits 2

#### Scenario: A dry run

- **WHEN** the files of the version that was left are applied with `--dry-run`
- **THEN** the command exits 2 with the same message

#### Scenario: An instance of the controller

- **WHEN** the controller looks after the instance, and its list says that the version was left
- **THEN** the apply does not write the spec and exits 2

#### Scenario: Nobody went back

- **WHEN** the files of any earlier revision are applied, and no revision is a way back
- **THEN** the apply goes through

### Requirement: `--allow-rolled-back` applies it anyway

With `--allow-rolled-back`, `opm instance apply` and `opm module apply` SHALL apply a version that somebody went back from as any other. Afterwards the version SHALL NOT count as left until somebody goes back from it again. The flag SHALL change nothing for another version.

#### Scenario: With the flag, and then without

- **WHEN** the version that was left is applied with the flag, and the same files are applied again without it
- **THEN** both go through, and the list has one more revision

#### Scenario: Left once more

- **WHEN** somebody goes back again after that
- **THEN** the next apply of the files without the flag exits 2
