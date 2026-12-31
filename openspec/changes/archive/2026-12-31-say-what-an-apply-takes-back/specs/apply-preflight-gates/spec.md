# Spec Delta

## ADDED Requirements

### Requirement: The dry run says what the apply takes back

When the API server refuses objects of a dry run, and the apply would take over what is in the way of all of them, the dry run SHALL print for each field one line with the object, the field and the program, and that the rest of the object is not checked. It SHALL count these objects as resources that would be applied, SHALL write nothing, and SHALL NOT fail because of them.

#### Scenario: A port changed with kubectl

- **WHEN** `kubectl edit` changed port 80 of a Service to 8080, and the instance is applied with port 9090 and `--dry-run`
- **THEN** the command exits 0 and counts the Service as a resource that would be applied
- **AND** the output holds `Service/shop: would take .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit; the rest of this object is not checked`
- **AND** the object and its ownership are as before

### Requirement: The dry run fails where the apply would stop

When one refusal of a dry run cannot be repaired, the dry run SHALL print every refusal, SHALL print no line about a takeover, and SHALL exit as for a refusal. Where a program other than `kubectl` and OPM owns the entry in the way, it SHALL also name the object, the program and the field.

#### Scenario: A second object with a mistake

- **WHEN** a Service can be repaired and a Deployment of the same instance has a mistake
- **THEN** the dry run exits 1 and prints both refusals and no `would take` line

#### Scenario: Another program changed the port

- **WHEN** `some-ui` owns the port in the way
- **THEN** the dry run exits 1 and the output names `some-ui` and the field
