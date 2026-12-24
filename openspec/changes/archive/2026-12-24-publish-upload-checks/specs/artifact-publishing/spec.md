# Spec Delta

## ADDED Requirements

### Requirement: A publish lists what it uploads

`opm module publish` and `opm catalog publish`, also with `--dry-run`, SHALL print in the plan every file of the upload with its size, the number of files and the total size.

#### Scenario: The plan lists the files

- **WHEN** a publish or a dry run prints its plan
- **THEN** every file that the upload carries is listed, with the total size
- **AND** a file that stays behind is not listed

### Requirement: A publish refuses files that look like secrets

A publish SHALL refuse an upload that holds a file named `.env`, `.envrc`, `.env.<anything>` or `id_rsa`, `id_dsa`, `id_ecdsa` or `id_ed25519`, at any depth, naming each file and saying to move it out of the directory. The names `.env.example`, `.env.sample`, `.env.template` and `.env.dist` SHALL pass, and so SHALL an environment file that an embed attribute of the artifact names.

#### Scenario: An environment file is refused

- **WHEN** the directory holds `.env`
- **THEN** publish refuses and names the file

#### Scenario: An example file passes

- **WHEN** the directory holds `.env.example`
- **THEN** publish does not refuse it

#### Scenario: An embedded environment file passes

- **WHEN** the artifact embeds `files/.env.production`
- **THEN** publish does not refuse it

### Requirement: A publish refuses the symbolic links it loads through and judges the uploaded files

A publish SHALL refuse a symbolic link, naming it, when the artifact loads something through it: the link is or leads to a file that an embed attribute names, or it is a `.cue` file or a directory with CUE files in a package that is loaded. Every other link SHALL be left out of the upload, listed in the plan and warned about.

#### Scenario: A link the module loads through is refused

- **WHEN** an embedded file, or CUE in a package that is loaded, is a symbolic link
- **THEN** publish and the dry run refuse and name it

#### Scenario: A link nothing loads through is left out

- **WHEN** `CLAUDE.md` is a symbolic link to `README.md`, or `examples` links to CUE files that the module never imports
- **THEN** publish proceeds, and the plan lists the link as not uploaded

#### Scenario: An import of a file that stays behind is refused

- **WHEN** the module imports a package from a nested module, which the upload leaves out
- **THEN** publish refuses before any push

### Requirement: A publish judges the uploaded files

A directory argument that is itself a link SHALL be followed. The module's loader verdict SHALL be given on the files of the upload, and the bytes pushed SHALL be the bytes judged.

#### Scenario: The argument is a link

- **WHEN** the directory argument is itself a symbolic link
- **THEN** publish follows it and does not refuse the link

### Requirement: The packages that count as loaded

For a module, the loaded packages SHALL be its root package, its identity package and what they import from the module. For a catalog every package SHALL count as loaded, because a consumer may import any of them.

#### Scenario: Linked CUE that a module never imports

- **WHEN** a module holds a link with CUE behind it in no package that is loaded
- **THEN** publish does not refuse it

### Requirement: A publish checks the artifact kind

`opm module publish` SHALL refuse a tree whose `kind` is not `Module`, and `opm catalog publish` SHALL refuse a tree whose `kind` is not `Catalog`. A tree that states no `kind` is left to the other gates.

#### Scenario: A module published as a catalog is refused

- **WHEN** `opm catalog publish` runs on a module
- **THEN** publish refuses, naming both kinds, and nothing is pushed

### Requirement: One version rule for set, vet and publish

A version SHALL be `MAJOR.MINOR.PATCH` with an optional pre-release, with no build metadata and no leading zeros, and within the major of the declared module path. `version set`, `opm module vet`, the dry run and the publish SHALL apply this one rule.

#### Scenario: Build metadata is refused everywhere

- **WHEN** a version such as `0.2.0+b1` is set, declared or given to `--version`
- **THEN** the command refuses it and writes nothing

#### Scenario: A version outside the path major is not set

- **WHEN** `version set 1.0.0` runs on a module path ending `@v0`
- **THEN** the command refuses and writes nothing

## MODIFIED Requirements

### Requirement: `--version` fills or asserts, never overwrites

`--version` on either command SHALL fill an open identity `Version` or assert an already-concrete one; a disagreement with a concrete value SHALL refuse, naming both values and offering `version set`. An absent identity field or file SHALL NOT be fillable by the flag. A filled `Version` SHALL be in the uploaded identity file, and SHALL be written into the working tree, through the schema-fixed-path rewrite, only after the push has succeeded.

#### Scenario: Fill then publish

- **WHEN** the identity `Version` is open and `--version 1.3.0` is supplied
- **THEN** the working tree's identity file is updated to `1.3.0` and the publish proceeds at `v1.3.0`
- **AND** when the push fails, the identity file is unchanged

#### Scenario: Assertion failure

- **WHEN** the identity declares `2.4.0` and `--version 2.4.1` is supplied
- **THEN** publish refuses printing both values and the `version set` action
