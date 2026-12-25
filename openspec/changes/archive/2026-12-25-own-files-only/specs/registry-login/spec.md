# Spec Delta

## ADDED Requirements

### Requirement: A linked credential file is written where it is

When the credential file is a symbolic link, `opm registry login` SHALL write the file behind the link, keep its mode and keep the link. When the link points to nothing, it SHALL create that file.

#### Scenario: A linked credential file

- **WHEN** `config.json` is a link and `opm registry login` stores a credential
- **THEN** the link SHALL remain and its target SHALL hold the credential

#### Scenario: A dangling link

- **WHEN** `config.json` is a link to a file that does not exist
- **THEN** the command SHALL create that file and keep the link
