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

### Requirement: A takeover whose answer was lost is named

When the answer to a takeover is lost, the apply SHALL read the object again. When the takeover was stored, it SHALL go on and name the fields. When the object cannot say so, it SHALL stop, and SHALL say that the ownership of the fields may have changed. When the answer to the apply of an object that was repaired in its turn is lost, it SHALL say that the value may have changed.

#### Scenario: The takeover was stored

- **WHEN** the cluster stores the takeover of port 8080 and the connection breaks before its answer
- **THEN** the apply goes through and names the port and `kubectl-edit`

#### Scenario: The object cannot be read

- **WHEN** the answer to the takeover is lost and the object cannot be read after it
- **THEN** the apply stops, says that the ownership of the port may have changed, and does not say that nothing changed

#### Scenario: The apply of a repaired object gets no answer

- **WHEN** a Service is taken over in its turn and the answer to its apply is lost
- **THEN** the output names the port and says that its value may have changed

### Requirement: Nothing is taken over without a verdict on every object

When the check gave no verdict on an object, because an admission policy denies a new one or the answer leaves it open, and another object needs a takeover, the apply SHALL take over nothing and SHALL print that answer as a refusal. An object whose admission webhook does not support dry run SHALL NOT count, because it never gets a verdict. When nothing has to be taken over, the apply goes on as before.

#### Scenario: A policy denies a new object

- **WHEN** a Service can be repaired, and an admission policy denies a Deployment that is not in the cluster yet
- **THEN** the apply exits 1, writes nothing, and prints both refusals

#### Scenario: A webhook without dry-run support

- **WHEN** a Service can be repaired, and the webhook of a Deployment does not support dry run
- **THEN** the Service is taken over and the apply goes on

### Requirement: Nothing is taken over when one object stays refused

When at least one refused object cannot be repaired by a takeover, or the cluster gave no answer about one, or the user may not write one, the apply SHALL take over nothing for any object and SHALL stop as it does for a refusal. A finished one-time task that the apply replaces and an unchanged one that it leaves alone SHALL NOT count as refused here. An object that could not be checked before is the exception: it is repaired in its turn.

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

When the entry in the way, or a field in it, is owned by a program other than `kubectl` and OPM, the apply SHALL stay refused, and SHALL print in addition to the refusal the object, the program and the field.

#### Scenario: Another program changed the port

- **WHEN** `some-ui` owns port 8080 named `http`, and the instance is applied with port 9090
- **THEN** the apply exits 1 and changes nothing
- **AND** the output names `some-ui` and `.spec.ports[port=8080,protocol="TCP"]`

#### Scenario: Another program set a detail of the port

- **WHEN** `kubectl` changed the port, and `some-ui` set the host port or the application protocol of that entry
- **THEN** the apply exits 1, takes nothing and names `some-ui` and the field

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

### Requirement: An object that changed again before its apply is taken back once more

When `kubectl` changes an object again after the check accepted it and before it is applied, the apply SHALL take it back once more in the turn of the object and name both fields. It SHALL NOT take it a third time.

#### Scenario: Changed again before the apply

- **WHEN** `kubectl` changes the port to 8080, and to 8081 after the takeover and before the apply of the object
- **THEN** the apply exits 0 and names both ports

#### Scenario: Changed a third time

- **WHEN** `kubectl` changes the port once more after the second takeover
- **THEN** the apply exits 1 after two takeovers

### Requirement: An object that could not be checked before is repaired in its turn

An object that the check leaves out, because the same apply changes its namespace, SHALL be repaired in the same way when the API server refuses it in its turn.

#### Scenario: The apply also changes the namespace

- **WHEN** the apply changes a label of the Namespace, and the Service in it is refused for a port that `kubectl` changed
- **THEN** the Service is taken over and applied, and the apply exits 0

#### Scenario: A mistake further on

- **WHEN** the same apply changes the Namespace, the Service is repaired in its turn, and `some-ui` holds the port of the Deployment
- **THEN** the Namespace and the Service are applied, the apply exits 1, and the output says how many resources were applied and refused

## MODIFIED Requirements

### Requirement: Every object is asked about before the first write

Before the first write of a real apply, `opm instance apply` and `opm module apply` SHALL send every object as a server-side dry run with the field manager and force of the apply. When the API server refuses one and the apply cannot repair that by a takeover, the command SHALL write nothing apart from the ownership that a takeover before it changed, name each refused object with its reason and remedy, and exit 1.

#### Scenario: One object is refused

- **WHEN** the dry run of one of three objects is refused
- **THEN** no object and no record is written

### Requirement: A check without an answer stops the apply

When a dry run before the first write gets no response, a server error of an app that brings no webhook, too many requests or credentials that are not accepted, `opm instance apply` and `opm module apply` SHALL write and remove nothing, say to try again, and exit with the code of the cause. A server error that comes from an entry which the apply can take over, or which another program holds, such as a node port used twice, SHALL count as a refusal and not as a missing answer.

#### Scenario: A failing admission webhook

- **WHEN** the dry run of one object answers with a server error
- **THEN** nothing is written, no Job is deleted and the command exits non-zero

#### Scenario: The app brings the webhook

- **WHEN** the render holds a webhook configuration, a CustomResourceDefinition with a conversion webhook or an APIService, and a dry run answers with a server error
- **THEN** the apply goes on, and each removal waits for the turn of its own object

### Requirement: An object that cannot be judged alone does not stop the apply

The apply SHALL go on when the dry run can give no verdict: for a custom resource whose definition the same apply creates or changes, and for an object in a namespace the same apply creates or changes.

#### Scenario: A custom resource comes with its definition

- **WHEN** the apply creates a definition and a resource of it
- **THEN** the resource is not asked about and the apply goes on

#### Scenario: No verdict from the cluster

- **WHEN** the kind is not served, a webhook does not support dry run, the caller may not patch the object, or the answer names a missing thing that the same apply may create
- **THEN** the apply goes on, unless another object needs a takeover and the answer is not that of a webhook without dry-run support

#### Scenario: A denial that an earlier object may cure

- **WHEN** an admission policy denies the dry run of an object that does not exist yet
- **THEN** the apply goes on when no other object needs a takeover, while a validation error of such an object stops it
