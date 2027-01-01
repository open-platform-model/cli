# inst-commands

## ADDED Requirements

### Requirement: The diff leaves the fields alone that the apply leaves alone

`opm instance diff` SHALL compare an object with what the apply would send for it, and print the same lines about fields that are left alone and about lines that name no field. An object whose only difference is a field that is left alone SHALL count as unchanged. The lines SHALL be printed also when no difference is left.

#### Scenario: Only a named field differs

- **WHEN** the live Deployment names `.spec.replicas` and only its replicas are not those of the module
- **THEN** the diff prints the line about `.spec.replicas` and `No differences found`

#### Scenario: Another field differs too

- **WHEN** the image differs as well
- **THEN** the diff shows the image and not the replicas

#### Scenario: The cluster gives no dry run

- **WHEN** the caller may not send a dry run
- **THEN** the named fields are left out of the comparison all the same

### Requirement: The diff for a controller that does not know the annotation shows the difference

For a controller-managed instance, the diff SHALL leave named fields out only when the `Platform` reports a controller that knows the annotation, by the version in one constant. Else it SHALL show the difference, because that controller sets the field to the value of the module.

#### Scenario: An older controller

- **WHEN** the instance is controller-managed and the `Platform` reports controller 1.6.1, or no version
- **THEN** the diff shows the replicas as a difference, and prints no line about a field that is left alone

### Requirement: The diff warns about the same lines as the apply

For a line of the annotation that the module gives to several objects of a component, the diff SHALL give a warning only where the apply gives one.

#### Scenario: A Service beside a Deployment in the diff

- **WHEN** the module gives the Deployment and the Service of one component the line `.spec.replicas`
- **THEN** the diff prints no warning for the Service

#### Scenario: No object of the component has the field in the diff

- **WHEN** the module gives both the line `.spec.replica`
- **THEN** the diff prints a warning for each of them
