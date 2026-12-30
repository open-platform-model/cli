# Spec Delta

## ADDED Requirements

### Requirement: The apply takes over the list entry that makes the cluster refuse it

When the API server refuses objects in the check before the first write, and each refusal comes from list entries, or fields in them, that `kubectl` or the other OPM program owns and the render does not have, `opm instance apply` and `opm module apply` SHALL take over the ownership of exactly these, check these objects again, and apply. An apply that the API server accepts SHALL send no additional request.

#### Scenario: A port changed with kubectl

- **WHEN** `kubectl edit` changed port 80 named `http` of a Deployment to 8080, and the instance is applied with port 9090
- **THEN** the apply exits 0, and the Deployment has the one port 9090 of that name

#### Scenario: A variable that kubectl pointed to a Secret

- **WHEN** `kubectl` replaced the value of a variable by a reference to a Secret, and the render sets a value
- **THEN** the apply exits 0, takes over the reference and names it, and the variable has the value of the render

#### Scenario: A volume, a mount or a probe

- **WHEN** `kubectl` changed the source of a volume, the path of a mount whose volume the render no longer has, or the kind of a probe
- **THEN** the apply exits 0, and the object has what the render says

#### Scenario: A Service with a fixed node port

- **WHEN** `kubectl` changed the port of a Service whose render fixes the node port, and the API server answers the next apply with an internal error for the node port used twice
- **THEN** the entry is taken over and the apply exits 0

#### Scenario: The instance came back from the controller

- **WHEN** only `opm-controller` owns the port, and the instance is applied by the CLI with another port
- **THEN** the apply exits 0, and the port is the one of the render

#### Scenario: What was added by hand beside the entry

- **WHEN** a second port and a variable were added with `kubectl` beside the changed port
- **THEN** both are still there after the apply

#### Scenario: Applied again

- **WHEN** the same instance is applied again
- **THEN** every object is unchanged and no line says that something was taken

#### Scenario: An accepted apply

- **WHEN** the API server accepts every object in the check
- **THEN** the apply reads and writes nothing in addition

### Requirement: The apply names each entry that it took back

For each entry that it took over, the apply SHALL print one line with the object, the field and the program that owned it. When the apply is interrupted by Ctrl-C or SIGTERM during the takeover, it SHALL finish the object in hand, SHALL name the fields it took so far, and SHALL apply nothing. The field SHALL have the form in which Kubernetes prints it in a conflict, such as `.spec.ports[port=8080,protocol="TCP"]`.

#### Scenario: Taken from kubectl

- **WHEN** the apply took port 8080 of the container `web` over from `kubectl edit`
- **THEN** the output holds `Deployment/shop: took .spec.template.spec.containers[name="web"].ports[containerPort=8080,protocol="TCP"] back from kubectl-edit`

#### Scenario: Taken from the controller

- **WHEN** the apply took a port over from the controller
- **THEN** the line names `opm-controller`

#### Scenario: Interrupted during the takeover

- **WHEN** SIGTERM arrives while the first of two objects is taken over
- **THEN** the output names the field of the first one, the ownership of the second one is as before, and nothing is applied

### Requirement: Nothing is taken over when one object stays refused

When at least one refused object cannot be repaired by a takeover, or the cluster gave no answer about one, or the user may not write one, the apply SHALL take over nothing for any object and SHALL stop as it does for a refusal. A finished one-time task that the apply replaces and an unchanged one that it leaves alone SHALL NOT count as refused here.

#### Scenario: A second object with a mistake

- **WHEN** a Service can be repaired and a Deployment of the same instance is refused for a mistake in the module
- **THEN** the apply exits 1, the ownership of both objects is as before, and both refusals are printed

#### Scenario: The user may not write a second object

- **WHEN** a Deployment can be repaired, and the user may not patch the Service of the same instance
- **THEN** the apply exits 1, the ownership of both objects is as before, and the missing right is printed

#### Scenario: A finished task of the same instance changed

- **WHEN** a Service can be repaired and a finished Job of the same instance is to be replaced
- **THEN** the Service is repaired and the apply goes on

### Requirement: A refusal names the other program that owns the entry

When the entry in the way is owned by a program other than `kubectl` and OPM, the apply SHALL stay refused, and SHALL print in addition to the refusal the object, the program and the field.

#### Scenario: Another program changed the port

- **WHEN** `some-ui` owns port 8080 named `http`, and the instance is applied with port 9090
- **THEN** the apply exits 1 and changes nothing
- **AND** the output names `some-ui` and `.spec.ports[port=8080,protocol="TCP"]`

#### Scenario: Another program changed the port of a Service with a fixed node port

- **WHEN** `some-ui` owns the port in the way, and the API server answers with an internal error for the node port used twice
- **THEN** the apply exits 1, names `some-ui` and the field, and does not say to try again

### Requirement: A takeover holds only for the object that was read

When another writer changes the object between the read and the takeover, the apply SHALL read it and check it again, three times at most. When the API server refuses the object again after the takeover, the apply SHALL stop with that refusal, SHALL NOT try another takeover, and SHALL say that only the ownership of the named fields changed.

#### Scenario: Another write in between

- **WHEN** the takeover gets a conflict once
- **THEN** the object is read again and the apply goes through

#### Scenario: Conflicts without end

- **WHEN** each takeover gets a conflict
- **THEN** the apply stops after the third one, exits non-zero and applies nothing

#### Scenario: Refused again

- **WHEN** the takeover succeeds and the API server then refuses the object for another reason
- **THEN** the apply exits 1 with that reason, applies nothing, and says that only the ownership changed

### Requirement: An object that could not be checked before is repaired in its turn

An object that the check leaves out, because the same apply changes its namespace, SHALL be repaired in the same way when the API server refuses it in its turn.

#### Scenario: The apply also changes the namespace

- **WHEN** the apply changes a label of the Namespace, and the Service in it is refused for a port that `kubectl` changed
- **THEN** the Service is taken over and applied, and the apply exits 0
