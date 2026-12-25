## ADDED Requirements

### Requirement: One failure has one exit code in every command

Every command SHALL give the same failure the same exit code: 2 broken input (does not parse or load, outside the schema, a platform that does not build); 3 a registry or cluster that cannot be reached or fails, or a corrupt download; 4 access denied; 5 not found (a named file or directory, an unpublished module or version, an instance, a Platform). A usage error stays 1. A refusal keeps the code its own requirement states.

#### Scenario: A path that does not exist

- **WHEN** a command that takes a file or directory is given one that does not exist, `-f` included
- **THEN** it exits 5 and names the path, and no cluster is asked

#### Scenario: A broken file

- **WHEN** a module, instance or values file does not parse
- **THEN** the command exits 2 and names the file with its line and column

#### Scenario: The cluster cannot be reached

- **WHEN** a command that needs the cluster gets no answer from it
- **THEN** it exits 3 and says `cannot reach the cluster at <server>`

#### Scenario: The cluster denies the request

- **WHEN** the cluster answers 401 or 403 to a read the command needs
- **THEN** the command exits 4

### Requirement: A refused registry is not reported as an empty one

A registry that answers 401 or 403 SHALL give exit 4 with the `opm registry login` command. Because the registry client reads a 403 on a listing as an empty list, a command SHALL list once more before it says that nothing is published, and SHALL report a refusal as a refusal. The message SHALL also say that the path may hold nothing, because some registries refuse a path that does not exist.

#### Scenario: Listing refused

- **WHEN** the registry answers 403 and a command looks a module up
- **THEN** it exits 4, names the path and `opm registry login <host>`, and does not say that nothing is published

### Requirement: A corrupt download is named

A download whose content does not match its digest SHALL exit 3 and SHALL say that the download is corrupt.

#### Scenario: Digest mismatch

- **WHEN** a blob arrives changed
- **THEN** the command exits 3 and the message says the download from the registry is corrupt
