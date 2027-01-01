## ADDED Requirements

### Requirement: An apply checks whether the record alone can build the version

Before the first write of an apply of files that adds a revision, gives the newest one other objects, or finds it unchecked, the CLI SHALL build the instance from what its revision holds alone, and SHALL write the result into the revision. When it cannot tell, it SHALL write none. A version that `opm instance rollback` applies SHALL be `Exact`.

#### Scenario: Only values

- **WHEN** the files of an instance set its values and nothing else
- **THEN** the revision is `Exact`

#### Scenario: A memory limit in the files

- **WHEN** the files also set the memory limit of a container
- **THEN** the revision is `PackageFields` and names the object and the path, and not the limit

#### Scenario: Only the memory limit changes

- **WHEN** the files are applied again and only that limit is another one
- **THEN** the list has one more revision

#### Scenario: A module from a folder

- **WHEN** `opm module apply` takes a module from a folder
- **THEN** the revision is `LocalModule`, and there is no second build

#### Scenario: The registry does not hold the module

- **WHEN** the second build finds no such module in the registry
- **THEN** the revision is `LocalModule`

#### Scenario: The second build fails

- **WHEN** the registry does not answer during the second build
- **THEN** the apply goes on, says that nobody knows whether the version can come back, and the revision has no `restore`

#### Scenario: Nothing changed

- **WHEN** the files of the newest revision are applied again and it was checked
- **THEN** there is no second build, and the revision is as it was

#### Scenario: Interrupted during the second build

- **WHEN** the command is interrupted while it builds the second time
- **THEN** nothing was changed, and it exits 1

#### Scenario: Nothing is remembered

- **WHEN** the limit of the instance is 0, or with `--dry-run`, or for the controller's own instance
- **THEN** there is no second build for this

### Requirement: The result says what is missing

The result SHALL be `Exact` when the render digest of the second build is the same, `PackageFields` with the names of at most 20 fields when it is not, and `LocalModule` when the module came from a folder or the registry does not hold it. A name SHALL be the object and the path of the field, and SHALL NOT hold a value.

#### Scenario: More fields than fit

- **WHEN** the files set 25 fields beside the values, and one of them is a keep mark
- **THEN** the revision names 20 of them, and the mark is the first

### Requirement: An apply says when the version cannot come back

When the revision is `PackageFields` or `LocalModule`, the apply SHALL say once that `opm instance rollback` cannot bring this version back, and why, and SHALL exit as it would have.

#### Scenario: A memory limit in the files

- **WHEN** the files set a memory limit
- **THEN** the output names the field, the apply exits 0, and no limit is shown

### Requirement: Files that got more than values are not stopped

An apply of a version that somebody went back from SHALL go through when its files now set something beside the values that they did not set then, or no longer set it.

#### Scenario: The repair is a memory limit

- **WHEN** somebody went back from revision 3, which was `Exact`, and its files get a memory limit
- **THEN** the apply goes through as a new revision, without `--allow-rolled-back`

#### Scenario: Only the catalog is newer

- **WHEN** the same files give other objects because of a newer catalog, and the second build gives those too
- **THEN** the apply exits 2

#### Scenario: Nobody can tell

- **WHEN** the objects differ and the second build fails
- **THEN** the apply exits 2

### Requirement: The history shows what only the files can bring back

`opm instance history` SHALL mark a revision that is `PackageFields` or `LocalModule` in the table, and SHALL give `restore` and `packageFields` in `yaml` and `json`. When two revisions differ only in their objects because of what the files set, it SHALL say `files of the instance` as what changed.

#### Scenario: Only the memory limit changed

- **WHEN** revision 2 is revision 1 with a memory limit in the files
- **THEN** its line says `files of the instance`, and that it can come only from its files
