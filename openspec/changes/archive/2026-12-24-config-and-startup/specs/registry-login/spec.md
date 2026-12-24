# Spec Delta

## ADDED Requirements

### Requirement: A null map in the credential file is empty

`opm registry login` SHALL treat a credential file that holds `null`, or `"auths": null`, as one with no entry, and write the credential.

#### Scenario: Null auths

- **WHEN** the file holds `{"auths": null}`
- **THEN** the login writes its entry
