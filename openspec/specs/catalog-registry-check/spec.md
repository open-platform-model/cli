# Capability: catalog-registry-check

## Purpose

Out-of-band verification of a published catalog (enhancement 0011, slice cli-catalog-gates): `opm catalog registry check` runs the consumer's identity verification — and optionally the predecessor comparison — against a build already in a registry, on demand. It is an aid with the aid-not-guarantee contract of enhancement 0010 stated in its own help text: nothing requires it to have been run, and enforcement exists only at publish; it does not make an unchecked catalog trustworthy, it makes it checkable.

## Requirements

### Requirement: `--compat` follows the publish gate's dev-build rules

`opm catalog registry check <path@version> --compat` SHALL apply the same dev-build rules as `opm catalog publish`: a fetched build whose version is a dev prerelease SHALL report `dev-exempt` on the `compat` row instead of a comparison, and the predecessor window for any fetched build SHALL exclude dev tags. The two commands SHALL agree on every build.

#### Scenario: Dev-tagged build reports exempt

- **WHEN** `--compat` runs against a published `-0.dev.*` build
- **THEN** the report's `compat` row reads `dev-exempt` and the exit code is 0 unless another finding exists

#### Scenario: Release build ignores dev history

- **WHEN** `--compat` runs against a release build whose history holds a newer dev tag than the latest release
- **THEN** the comparison runs against the release tag and never names a dev coordinate

### Requirement: `--compat` follows the publish gate's prerelease-line rule

`opm catalog registry check <path@version> --compat` SHALL exempt beta and GA members of a fetched build whose version is a release prerelease (`-alpha.N`, `-beta.N`, `-rc.N`) exactly as `opm catalog publish` does, reporting them under `prerelease-exempt` on the `compat` row, and SHALL compare them for a stable fetched version.

#### Scenario: Prerelease build reports exempt members

- **WHEN** `--compat` runs against a published `-alpha.N` build whose beta member narrowed a field relative to the previous alpha
- **THEN** the report's `compat` row shows the member under `prerelease-exempt`, no violation is listed, and the exit code is 0 unless another finding exists

#### Scenario: Stable build is compared

- **WHEN** `--compat` runs against a published stable build with the same narrowing relative to the last alpha
- **THEN** the report lists the violation and exits 2

### Requirement: `opm catalog registry check` pulls the named published build and verifies out of band what a platform verifies when it imports the catalog

`opm catalog registry check <path@version>` SHALL pull the named published build and verify, out of band, what a platform verifies when it imports the catalog (enhancement 0019, "A platform imports its catalog and embeds it whole into the registry entry, which derives everything else"): the declared identity is concrete and its `modulePath` and `version` agree with the coordinate the build was fetched by.
Exit codes: 0 clean, 2 findings, 3 registry unreachable, 5 not published.

#### Scenario: Identity mismatch found out of band

- **WHEN** a published build's declared version disagrees with the tag it was fetched by
- **THEN** the check reports both values and exits 2

### Requirement: `opm catalog registry check` reports the member inventory per kind and apiVersion

`opm catalog registry check <path@version>` SHALL report the catalog's member inventory per kind and apiVersion.

#### Scenario: The member inventory is reported per kind and apiVersion

- **WHEN** `opm catalog registry check <path@version>` verifies a published build
- **THEN** it SHALL report the catalog's member inventory per kind and apiVersion

### Requirement: `opm catalog registry check --compat` runs the predecessor comparison for the fetched build exactly as publish would have

With `--compat`, `opm catalog registry check <path@version>` SHALL additionally run the predecessor comparison for the fetched build exactly as publish would have.

#### Scenario: Compat aid over a published build

- **WHEN** `--compat` runs against a build that broke a beta contract relative to its predecessor
- **THEN** the same violations publish would have refused are reported

### Requirement: The help text of `opm catalog registry check` states that the check is an aid and not a guarantee

The `opm catalog registry check <path@version>` command's help text SHALL state that the check is an aid and not a guarantee: enforcement exists only at publish.

#### Scenario: Aid, not guarantee

- **WHEN** the command's help is displayed
- **THEN** it states the check is an aid and that only publish enforces

### Requirement: `opm catalog registry check` exits 5 for an unpublished coordinate, 3 for every other registry answer and 1 for a failure that asks no registry

`opm catalog registry check <path@version>` SHALL exit 5 when a configured registry does not hold the named version, a 403 on the tag lookup included, because CUE reports it as not found.
Any other registry answer, or none, while the build is fetched SHALL exit 3, the build never judged.
A failure that asks no registry (a registry mapping that does not parse) exits 1.
With no registry configured, a not-held answer SHALL exit 2 and name the missing registry.

**Source**: enhancement 0011 ("A published catalog can be verified out of band").

#### Scenario: Version not published

- **WHEN** the check names a version the registry does not hold
- **THEN** the check exits 5 and prints no report

#### Scenario: Forbidden tag lookup reads as not published

- **WHEN** the registry answers the tag lookup for the named version with status 403
- **THEN** the check exits 5

#### Scenario: No registry configured

- **WHEN** the check runs with no registry configured and the central registry does not serve the named version
- **THEN** the check exits 2 with the no-registry message
- **AND** the message does not say that the version is not published

### Requirement: `opm catalog registry check` takes the not-held decision from the library's typed fetch classification and never from the message text

`opm catalog registry check <path@version>` SHALL exit 5 when the registry answers that it does not hold the named version, which includes a registry that answers the tag lookup with 403, because CUE reports that answer as not found.
The CLI SHALL take the not-held decision from the library's typed fetch classification and SHALL NOT match the registry error's message text itself.

**Source**: enhancement 0011 ("A published catalog can be verified out of band").

**Source**: enhancement 0021 ("A beta line reaches GA only when its exit criteria hold").

#### Scenario: The not-held decision comes from the typed fetch classification

- **WHEN** the check decides whether the registry holds the named version
- **THEN** the CLI SHALL take the not-held decision from the library's typed fetch classification and SHALL NOT match the registry error's message text itself

### Requirement: A published build of another kind is a finding

`opm catalog registry check` SHALL report a finding and exit 2 when the fetched build states a `kind` other than `Catalog`.

#### Scenario: A module is checked

- **WHEN** the coordinate names a published module
- **THEN** the report holds a finding that names both kinds

### Requirement: A coordinate that is not one version names the wanted form

A coordinate without a version, or with one that is not `X.Y.Z` (with an optional `v`), SHALL be refused naming the form `<path>@X.Y.Z`.

#### Scenario: A major alone

- **WHEN** the check is given `<path>@v0`
- **THEN** it names `<path>@X.Y.Z` as the form it wants
