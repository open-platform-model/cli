## ADDED Requirements

### Requirement: The pinned controller shares the cli's MAJOR.MINOR

The release-pin check SHALL fail when the pinned controller version's MAJOR.MINOR differs from that of the cli version released next: the `release-as` of the release-please config when set, else the manifest version. The controller module selection SHALL take a `release-as` as the cli version.

#### Scenario: A controller of another line

- **WHEN** the next cli version is 1.5.0 and the pinned controller is 1.4.x
- **THEN** the check fails and names both versions

#### Scenario: A patch apart

- **WHEN** only the patch numbers differ
- **THEN** the check passes
