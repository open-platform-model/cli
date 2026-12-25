# Spec Delta

## ADDED Requirements

### Requirement: version set edits a linked file where it is

When the file that `version set` rewrites is a symbolic link, the command SHALL rewrite the file behind the link, keep its mode and keep the link.

#### Scenario: A linked identity file

- **WHEN** `identity/identity.cue` is a link and `opm module version set` changes the version
- **THEN** the link SHALL remain and its target SHALL hold the new version
