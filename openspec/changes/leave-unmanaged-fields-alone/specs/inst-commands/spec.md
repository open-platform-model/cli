# inst-commands

## ADDED Requirements

### Requirement: The diff leaves the fields alone that the apply leaves alone

`opm instance diff` SHALL compare an object with what the apply would send for it, and print the same lines about fields that are left alone and about lines that name no field. An object whose only difference is a field that is left alone SHALL count as unchanged. The lines SHALL be printed also when no difference is left. For a controller-managed instance this holds when the `Platform` reports a controller that knows the annotation, by the version in one constant; else the diff SHALL show the difference.

#### Scenario: Only a named field differs

- **WHEN** the live Deployment names `.spec.replicas` and only its replicas are not those of the module
- **THEN** the diff prints the line about `.spec.replicas` and `No differences found`

#### Scenario: Another field differs too

- **WHEN** the image differs as well
- **THEN** the diff shows the image and not the replicas

#### Scenario: The cluster gives no dry run

- **WHEN** the caller may not send a dry run
- **THEN** the named fields are left out of the comparison all the same

#### Scenario: An older controller

- **WHEN** the instance is controller-managed and the `Platform` reports controller 1.6.1, or no version
- **THEN** the diff shows the replicas as a difference, and prints no line about a field that is left alone
