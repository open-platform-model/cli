# Spec Delta

## ADDED Requirements

### Requirement: Diff says what the apply takes back

For a resource whose apply the API server refuses because of entries that the apply takes over, `opm instance diff` SHALL NOT say that the apply would be refused. It SHALL say for each entry that the apply takes the field back and from which program, and that the rest of the object is not checked. For an instance that the controller applies, it SHALL say that the controller takes the field back, from version 1.6.1 on. It SHALL write nothing, and the exit code SHALL NOT change.

#### Scenario: An instance of the CLI

- **WHEN** `kubectl edit` changed port 80 of a Service to 8080, and the render has port 9090
- **THEN** the diff shows the change of the port
- **AND** it holds `the apply takes .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit; the rest of this object is not checked`

#### Scenario: An instance of the controller

- **WHEN** the controller applies the instance, and `kubectl edit` changed the port
- **THEN** the diff holds `the controller takes .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit (from 1.6.1 on); the rest of this object is not checked`

#### Scenario: Another program changed the port

- **WHEN** `some-ui` owns the port in the way
- **THEN** the diff says that the apply would be refused, and names `some-ui` and the field

#### Scenario: Another object stays refused

- **WHEN** a Service can be repaired and a Deployment of the same instance stays refused
- **THEN** the diff says for both that the apply would be refused, because the apply takes nothing back then

#### Scenario: A new object with a mistake

- **WHEN** a Service can be repaired, and the render holds a Deployment that is not in the cluster yet and has no image
- **THEN** the diff says for both that the apply would be refused

#### Scenario: A new object that a policy denies

- **WHEN** a Service can be repaired, and an admission policy denies a Deployment that is not in the cluster yet
- **THEN** the diff says for both that the apply would be refused

#### Scenario: A disk that the apply refuses

- **WHEN** a Service can be repaired, and the apply would refuse the version because a StatefulSet would start on another disk
- **THEN** the diff ends with that refusal and does not say that something is taken back

#### Scenario: An object that the user may not write

- **WHEN** a Service of an instance of the CLI can be repaired and the user may not patch another object of it
- **THEN** the diff does not say that something is taken back

#### Scenario: No answer about another object

- **WHEN** a Service can be repaired and the cluster gives no answer about another object of the instance
- **THEN** the diff does not say that something is taken back
