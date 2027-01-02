## ADDED Requirements

### Requirement: A version that the record alone cannot build is refused

When the revision is `PackageFields` or `LocalModule`, `opm instance rollback` SHALL change nothing and exit 2. For the first it SHALL name the fields. This SHALL hold with and without a number, and with `--dry-run`.

#### Scenario: A memory limit in its files

- **WHEN** the revision that is asked for is `PackageFields`
- **THEN** the command exits 2, names each field of the entry, says to apply that version from its files, and nothing changes

#### Scenario: A module from a folder

- **WHEN** the revision is `LocalModule`
- **THEN** the command exits 2 and says that the module came from files, and nothing changes

#### Scenario: Away from such a version

- **WHEN** the version that runs is `PackageFields`, and the one before it is `Exact`, healthy, and has the same module, version and values
- **THEN** the command without a number goes to that one, and the objects no longer have what the files set

### Requirement: A version that nobody checked has to give the same objects

When the revision has no `restore` and its build gives another render digest than the revision holds, the command SHALL change nothing and exit 2.

#### Scenario: The same objects

- **WHEN** an entry of an earlier release has the digest of the new build
- **THEN** the command goes on, and the new revision is `Exact`

#### Scenario: The files named a newer catalog than the module

- **WHEN** an earlier release applied the version, which noted no catalogs, the cluster has no Platform, and the revision after it notes the catalogs of the files
- **THEN** the command builds with those catalogs, and goes on when that gives the digest of the revision

#### Scenario: Other objects

- **WHEN** the digest differs
- **THEN** the command exits 2 and says that the version would not be the same as then

### Requirement: A version that cannot be built any more is refused

When the registry does not hold the module or a catalog any more, or the platform cannot build the version, the command SHALL say that the revision cannot be brought back, change nothing and exit 2. When the registry does not answer it SHALL exit 3, and when it denies 4.

#### Scenario: The catalog is gone

- **WHEN** the registry does not hold the catalog that the revision notes
- **THEN** the command exits 2, names the revision and the catalog, and nothing changes

#### Scenario: No answer

- **WHEN** the registry cannot be reached
- **THEN** the command exits 3, and nothing changes

### Requirement: Another catalog is named

When the revision is `Exact` and its build gives another render digest, the command SHALL say that the objects are not the same as then because the catalogs are others, and go on.

#### Scenario: A newer catalog in the Platform

- **WHEN** the Platform of the cluster has a newer catalog than at the time of the revision
- **THEN** the output says so before the first write, and the version is applied

### Requirement: A way back takes no keep mark off that the files set

Before the first write the command SHALL look at each object of the version that comes back. When an object in the cluster has `opmodel.dev/keep` with `true`, nobody set it by hand, and that version does not set it, the command SHALL find out whether the module of the version that runs sets it. If so, it SHALL name the object and go on. Else it SHALL name the object, change nothing and exit 2. When an object cannot be read, or nobody can tell, it SHALL change nothing either.

#### Scenario: The mark stands only in the files

- **WHEN** the files of the version that runs mark a claim, and the version that comes back has that claim without the mark
- **THEN** the command exits 2, names the claim, and nothing changes

#### Scenario: The module brought the mark

- **WHEN** the newer version of the module marks an object and the earlier one does not
- **THEN** the command names the object and goes on

#### Scenario: Marked by hand

- **WHEN** somebody marked an object with `kubectl annotate`, and the earlier version writes `false`
- **THEN** the command goes on, and the object keeps the mark

#### Scenario: The earlier version does not have the object

- **WHEN** the files mark an object that only the newer version has
- **THEN** the command goes on, and the object stays in the cluster

#### Scenario: An object that may not be read

- **WHEN** the API server denies the read of an object
- **THEN** the command exits 4, and nothing changes

### Requirement: What other programs write is not brought back

The command SHALL change nothing and exit 2 when Flux or Argo CD writes the ModuleInstance, naming the program, and for the controller's own instance, naming `opm controller install --version`.

#### Scenario: Flux writes it

- **WHEN** the ModuleInstance carries the labels of Flux
- **THEN** the command exits 2, names Flux and says to change the version in Git

#### Scenario: The controller's own instance

- **WHEN** the name and the namespace are those of the controller's instance
- **THEN** the command exits 2 and names `opm controller install --version`
