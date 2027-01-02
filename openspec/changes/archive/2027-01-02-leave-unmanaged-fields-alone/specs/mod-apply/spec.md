# mod-apply

## ADDED Requirements

### Requirement: An apply leaves the fields alone that an object names

For an object that exists, `opm instance apply` and `opm module apply` of a CLI-managed instance SHALL send what the library's `fieldowner.KeepUnmanaged` returns for the live object and the render, so that each field that the annotation `opmodel.dev/unmanaged-fields` names keeps the value of the cluster. The check before the first write, the takeover of a list entry, the dry run and the apply SHALL all use it. An object that does not exist, or that is made anew, SHALL be sent as it is rendered.

#### Scenario: A field was changed by hand

- **WHEN** a live Deployment has the annotation with the line `.spec.replicas` and five replicas, and the module renders two and another image
- **THEN** the apply sets the image and the Deployment keeps five replicas

#### Scenario: The module sets the annotation

- **WHEN** the rendered object has the annotation and the live object has none
- **THEN** the apply leaves the named fields alone

#### Scenario: A second apply

- **WHEN** the same version is applied again after an apply that left a field alone
- **THEN** the object is reported as unchanged

#### Scenario: Another program holds the field

- **WHEN** an autoscaler holds the named field `.spec.replicas`
- **THEN** the apply does not send the field, and the autoscaler stays its only other owner

#### Scenario: A finished task is replaced

- **WHEN** a finished Job names a field and the apply deletes it and makes it anew
- **THEN** the new Job has the values of the module

#### Scenario: The live object changed during the apply

- **WHEN** somebody changes a named field between the read of the object and its apply
- **THEN** the cluster answers the apply with a conflict, the apply reads the object again, and the field keeps the newer value

#### Scenario: The object changes again and again

- **WHEN** an object that names fields changes before each of several tries
- **THEN** the object is not applied, and the command exits non-zero and names it

#### Scenario: The module drops the annotation

- **WHEN** only OPM set the annotation and the module no longer renders it
- **THEN** the same apply sets the fields to the values of the module

#### Scenario: No annotation

- **WHEN** neither the rendered nor the live object has the annotation
- **THEN** the apply sends the object as it is rendered and prints no line about fields

### Requirement: An apply names the fields that it left alone

An apply and its dry run SHALL print one line for each field that was left alone and whose value is not the one of the module, with the object, the field and the annotation. They SHALL print a warning for a line of the annotation that the library cannot follow. Such a line SHALL NOT fail the command. No output SHALL show a value of a field. Each line SHALL be printed once for each object.

#### Scenario: A field differs

- **WHEN** an apply leaves `.spec.replicas` of the Deployment `web` alone and the value is not the one of the module
- **THEN** it prints `Deployment/web: leaves .spec.replicas alone (opmodel.dev/unmanaged-fields)`

#### Scenario: A field is the same

- **WHEN** the value in the cluster is the one of the module
- **THEN** there is no line about the field

#### Scenario: A typing error

- **WHEN** the annotation holds the line `.spec.replica`
- **THEN** the apply warns `Deployment/web: opmodel.dev/unmanaged-fields holds ".spec.replica", which names no field that OPM can leave alone`, goes on, and exits 0

#### Scenario: A key of a Secret

- **WHEN** an apply leaves `.data.password` of a Secret alone
- **THEN** the line names the key and no value

### Requirement: No line prints the value of a list entry

A list without keys names an entry by its value, which can be a password. Each line about a field that is left alone, taken back or held by another program MUST print the list with `[an entry]` behind it in place of the value.

#### Scenario: An entry of a list without keys

- **WHEN** an object names `.spec.tokens[="abc"]` and the value differs from the module
- **THEN** the output says that the apply leaves `.spec.tokens[an entry]` alone, and does not hold `abc`

#### Scenario: Such a line is copied into the annotation

- **WHEN** the annotation holds `.spec.tokens[an entry]`
- **THEN** the apply warns that the line names no field, and goes on

### Requirement: A line that fits another object of the component gives no warning

An apply and its dry run SHALL NOT warn about a line that an object has from the module, which sets the annotation on a whole component, when another object of the same component, by the label `component.opmodel.dev/name`, has the line and the field. An object that does not exist yet, or could not be read, counts as one that has it. A line that only the object in the cluster holds, and a line that no object of the component has, SHALL give the warning.

#### Scenario: A Service beside a Deployment

- **WHEN** the module gives the Deployment and the Service of one component the line `.spec.replicas`
- **THEN** there is no warning for the Service

#### Scenario: No object of the component has the field

- **WHEN** the module gives both the line `.spec.replica`
- **THEN** there is a warning for each of them

#### Scenario: A line set by hand

- **WHEN** somebody sets the line `.spec.replicas` on the Service in the cluster, and the module does not
- **THEN** there is a warning for the Service

#### Scenario: Another component has the field

- **WHEN** only an object of another component has the field
- **THEN** there is a warning

### Requirement: A refusal points to the fields that the object keeps

When Kubernetes refuses an object as not valid, and the apply keeps fields of it that differ from the module, the message of an apply, of its dry run and of `opm instance diff` SHALL name these fields and the annotation `opmodel.dev/unmanaged-fields` beside the reason of Kubernetes.

#### Scenario: A port named with its number

- **WHEN** a Service names `.spec.ports[port=8080,protocol="TCP"]`, which somebody changed from 80, and the module renders the port 80 under the same name
- **THEN** Kubernetes refuses the two ports of one name, and the message names `.spec.ports[port=8080,protocol="TCP"]` and the annotation

#### Scenario: No field that is kept

- **WHEN** the object that Kubernetes refuses keeps no field that differs from the module
- **THEN** the message does not name the annotation

### Requirement: An object that cannot be read is not applied

Right before it applies an object, the apply reads it. When the cluster gives no answer to this read, the apply SHALL try again for some seconds. When the object still cannot be read, or the cluster refuses the read, the apply SHALL NOT send the object, SHALL go on with the others, and SHALL end as for an object that the cluster refused: with a non-zero exit code and the object named. An object that does not exist SHALL be created as before.

#### Scenario: A short failure

- **WHEN** the first read of an object is answered with status 500 and the second one works
- **THEN** the object is applied and the command exits 0

#### Scenario: A lasting failure

- **WHEN** every read of one object is answered with status 500
- **THEN** the object is not sent, the other objects are applied, and the command exits non-zero and names it

#### Scenario: The cluster is away

- **WHEN** the reads of many objects get no answer
- **THEN** the apply waits for some seconds in all and not for some seconds for each object

#### Scenario: The read fails before the first write

- **WHEN** an object cannot be read in the check before the first write
- **THEN** the apply stops and nothing is applied

### Requirement: A task that the apply deleted for its replacement is always made anew

An apply that has just deleted a finished task to replace it SHALL create the new one, also when the read before it fails.

#### Scenario: The read after the deletion fails

- **WHEN** the apply has deleted a finished task for its replacement, and every read of it fails from then on
- **THEN** the new task is created and the command exits 0
