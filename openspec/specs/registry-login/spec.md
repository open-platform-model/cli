## Purpose

`opm registry login [host]` — interactive credential entry into the standard OCI/docker credential file, the store CUE's resolver reads for both push and pull. Enhancement 0011 ("`opm login` exists, targets the resolved registry, and stores credentials where CUE already reads them") (mechanism: docker config as the named default) and the same enhancement's rule that the `registry` command group names what is authenticated to. Verify-then-write: the credential is probed against the registry before anything lands, and the shared file is edited one `auths` entry at a time.

## Requirements

### Requirement: `opm registry login` stores a credential in the standard OCI/docker credential file

`opm registry login [host]` SHALL store a credential in the standard OCI/docker credential file: the store CUE's resolver reads for both push and pull.

#### Scenario: Non-interactive refuses

- **WHEN** the command runs without a terminal
- **THEN** it refuses and points at `docker login` for scripted use

### Requirement: `opm registry login` without a host argument resolves the configured registry mapping to its host set

With a host argument, that host is targeted literally. Without one, `opm registry login [host]` SHALL resolve the configured registry mapping (flag > environment > config, reporting the winning source and any shadowed values) to its host set: exactly one host proceeds; several refuse with each host listed as a runnable `opm registry login <host>` action; none refuses pointing at configuration.

#### Scenario: Single-host mapping logs in

- **WHEN** the resolved mapping names one host and the entered credential verifies
- **THEN** the file's entry for that host is written and the push subsequently authenticates with no further configuration

#### Scenario: Multi-host mapping refuses with actions

- **WHEN** the resolved mapping names several hosts and no argument is given
- **THEN** the command refuses, listing each host as a runnable login command

### Requirement: The credential is verified against the registry before the write

The credential SHALL be verified against the registry before writing; a failed verification leaves the file untouched.
(Requirement: `opm registry login` stores a credential in the standard OCI/docker credential file)

#### Scenario: Bad credential never lands

- **WHEN** the registry rejects the entered credential
- **THEN** the command refuses and the credential file is unmodified

### Requirement: The write modifies only the targeted host entry of the credential file

The write SHALL modify only the targeted host's entry, preserving every other key content-identically (whitespace canonicalized to the writer's tab indentation), creating the file with owner-only permissions when absent.
(Requirement: `opm registry login` stores a credential in the standard OCI/docker credential file)

#### Scenario: Shared file preserved

- **WHEN** the file already carries other hosts, a credsStore, or credHelpers
- **THEN** everything outside the targeted host's entry survives content-identically, whitespace canonicalized to the writer's tab indentation

### Requirement: A null map in the credential file is empty

`opm registry login` SHALL treat a credential file that holds `null`, or `"auths": null`, as one with no entry, and write the credential.

#### Scenario: Null auths

- **WHEN** the file holds `{"auths": null}`
- **THEN** the login writes its entry

### Requirement: A linked credential file is written where it is

When the credential file is a symbolic link, `opm registry login` SHALL write the file behind the link, keep its mode and keep the link. When the link points to nothing, it SHALL create that file.

#### Scenario: A linked credential file

- **WHEN** `config.json` is a link and `opm registry login` stores a credential
- **THEN** the link SHALL remain and its target SHALL hold the credential

#### Scenario: A dangling link

- **WHEN** `config.json` is a link to a file that does not exist
- **THEN** the command SHALL create that file and keep the link

### Requirement: Login uses the configured credential helper

When the docker config names a credential helper for the host, `opm registry login` SHALL store the credential with the `store` call of that helper, under a time limit. It SHALL read the credential back as later commands do before it reports success. It SHALL remove an entry of `auths` for the host that holds only a plain `auth` value, and only after the read succeeded. No message SHALL hold the secret.

#### Scenario: A credential store

- **WHEN** the config has `credsStore`
- **THEN** the helper holds the credential and no plain copy stays

#### Scenario: A helper that does not work

- **WHEN** the helper fails, does not answer or does not return the credential, or a `credHelpers` helper is missing
- **THEN** the command fails and reports no success

#### Scenario: A credsStore that is not installed

- **WHEN** the helper of `credsStore` is not on `PATH`
- **THEN** the plain entry is written, read back and a warning says that the password stands in the file

### Requirement: A login hint is a command that works

When a registry refuses a fetch, the hint SHALL name the host that refused, with `+insecure` when the mapping serves it over plain HTTP, and one command for each host when it cannot tell which refused.

#### Scenario: Several hosts

- **WHEN** the dependencies are on several hosts and one refuses
- **THEN** the hint names that host
