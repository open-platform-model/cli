## ADDED Requirements

### Requirement: Instance delete reports a keep annotation with a value that is not allowed

`opm instance delete` SHALL report each tracked object that is kept because of its mark and whose `opmodel.dev/keep` annotation has a value other than `true` and `false`, once for each object: in the lines before the question, and as a warning with `--yes` and with `--dry-run`. The report SHALL name the object, the value in quotes and the two allowed values. The object SHALL be kept, and the exit code SHALL NOT change.

#### Scenario: A mistyped value in the question

- **WHEN** a tracked `Cluster` `club/guestbook-db` carries `opmodel.dev/keep=ture` and the delete asks
- **THEN** the lines before the question name it as marked to stay, and say that the value is `"ture"` and that `"true"` and `"false"` are allowed

#### Scenario: Other letters, spaces and an empty value

- **WHEN** the value is `True`, `false` with a space behind it, or empty
- **THEN** it is reported and the object is kept

#### Scenario: Allowed values

- **WHEN** the value is `true` or `false`
- **THEN** nothing is reported

#### Scenario: An object of another instance

- **WHEN** a recorded object now belongs to another instance and carries a wrong value
- **THEN** it is left behind for that reason, and its value is not reported

#### Scenario: A claim that the mark does not decide about

- **WHEN** a claim with a wrong value goes with its deleted owner, or an older controller keeps it for another reason
- **THEN** its value is not reported, because the object is not kept by it

#### Scenario: An object that a delete never removes

- **WHEN** a tracked Namespace or CustomResourceDefinition carries a wrong value
- **THEN** it is left behind as without the annotation, and its value is not reported

### Requirement: The report of a wrong value says what the controller does

For an instance that the controller manages, the report of a wrong value SHALL say that the object is kept until the value is corrected only when the controller knows the annotation. For an older controller it SHALL say that this controller deletes the object. When the version cannot be read, it SHALL name the version from which a controller keeps it.

#### Scenario: An older controller

- **WHEN** the `Platform` reports the controller `1.6.0` and a tracked object carries a wrong value
- **THEN** the report says that this controller does not know the annotation and deletes the object all the same
