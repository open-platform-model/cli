## ADDED Requirements

### Requirement: The version that ran before is remembered too

When an apply finds that the version in the record is not the newest revision, and that the last apply of that version finished, it SHALL add that version before its own, with its module, version, values and render digest and the time of its last apply. That entry SHALL have `healthyAt` when the instance was healthy right before the first write of an apply that changes it.

#### Scenario: The first change after the update

- **WHEN** an instance that release 1.6.0 applied has no list, is healthy, and gets another value
- **THEN** revision 1 has the earlier value, the time of the earlier apply and `healthyAt`, and revision 2 has the new value

#### Scenario: An earlier release in between

- **WHEN** the newest revision is 2 and release 1.6.0 applied another value after it
- **THEN** the next apply with a third value adds that value as revision 3 and its own as 4

#### Scenario: The same files after the update

- **WHEN** an instance without a list is applied again with the same files
- **THEN** the list holds one revision

#### Scenario: The last apply did not finish

- **WHEN** the record has no list and is one of an apply that did not finish
- **THEN** the next apply adds only its own version

#### Scenario: Somebody edited the record

- **WHEN** somebody wrote another value into `spec.values`, which no apply took
- **THEN** the next apply adds only its own version, because the digests of the last apply are not those of that value

#### Scenario: The answer is lost

- **WHEN** the API server stores the list with both versions and the connection breaks before the answer
- **THEN** each of the two stands in the list once

### Requirement: The limit of an instance is kept

An apply SHALL keep as many revisions as `spec.revisionHistoryLimit` of the instance says, and ten when the field is absent. With `0` the apply SHALL remove the list, also when it changes nothing else. An apply SHALL NOT change that field.

#### Scenario: A limit of three

- **WHEN** the limit is 3 and the instance gets a fifth healthy version
- **THEN** the list holds revisions 3, 4 and 5

#### Scenario: Turned off

- **WHEN** the limit is set to 0 and the same files are applied
- **THEN** the record has no revision and no earlier value any more, and the apply exits 0

#### Scenario: The commands when it is turned off

- **WHEN** the limit is 0 and the list is empty
- **THEN** `opm instance history` says that remembering is turned off for this instance and exits 0, and `opm instance rollback` says so and exits 5

### Requirement: An apply says when the values are too large to keep

When the version that was applied has an entry without its values, the apply SHALL say in one line that it cannot be brought back because its values are too large to keep, and exit as it would have.

#### Scenario: Large values

- **WHEN** an instance is applied with more than 256 KiB of values
- **THEN** the apply says so and exits 0, and the record holds the entry without values

#### Scenario: The version is shown

- **WHEN** `opm instance history` shows that revision
- **THEN** the line says that its values were not kept, and `--revision` with its number exits 2 and prints no values file

### Requirement: The commands count the version that runs

When the list of an instance that the CLI looks after has entries, but the newest one is not the version in the record and the last apply finished, `opm instance history` and `opm instance rollback` SHALL treat the version in the record as the next revision.

#### Scenario: An earlier release applied last

- **WHEN** revision 2 was seen healthy and release 1.6.0 applied another value after it
- **THEN** `opm instance history` shows that value's version as revision 3 that runs now, and `opm instance rollback` without a number goes from 3 to 2

## MODIFIED Requirements

### Requirement: An apply remembers the version that it applied

After `opm instance apply` or `opm module apply` has written the record of an instance that the CLI looks after, it SHALL bring `status.revisions` up to date by the rules of the library package `opm/k8s/revisions`, with the limit of the instance. A new revision SHALL hold the module, the version, the values, the time and the render digest. This SHALL need no flag.

#### Scenario: A new instance

- **WHEN** an instance is applied for the first time
- **THEN** its list holds revision 1 with the module, the version, the values and the digest

#### Scenario: A changed value

- **WHEN** the instance is applied again with another value
- **THEN** the list holds one more revision, and the earlier one still has the earlier value

#### Scenario: Nothing changed

- **WHEN** the same files are applied again
- **THEN** the list is as it was
