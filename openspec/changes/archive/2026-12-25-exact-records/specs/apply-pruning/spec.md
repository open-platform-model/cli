## ADDED Requirements

### Requirement: An apply removes the Secret keys a server-side apply would leave

Before it applies a Secret, a real apply SHALL remove the data keys that an OPM runtime wrote through `stringData` and that the render no longer holds, and print each. A dry run and `instance diff` SHALL say which keys would go.

#### Scenario: A removed password

- **WHEN** a key written through `stringData` is no longer rendered
- **THEN** the apply removes it and says `removes key`

### Requirement: An apply keeps the replica count it stops rendering

Before it applies a Deployment or StatefulSet that no longer renders `spec.replicas`, a real apply SHALL hand the live count to a separate field manager, without force. When that fails it SHALL NOT apply the object.

#### Scenario: Autoscaling is turned on

- **WHEN** a workload with 5 replicas stops rendering the count
- **THEN** it keeps 5 replicas

### Requirement: Fields the controller applied are the CLI's after a hand-back

When the live object holds fields applied by `opm-controller`, a real apply of the CLI SHALL count them as its own before it applies, so that a field the render no longer holds is removed.

#### Scenario: A key removed after a hand-back

- **WHEN** the controller applied an object, the instance is the CLI's again and a key is no longer rendered
- **THEN** the apply removes the key

### Requirement: A finished task that was cleaned up does not run again

A Job with `ttlSecondsAfterFinished` that the record lists and the cluster no longer has SHALL NOT be created again while the render digest equals the recorded one of a finished apply. `instance status` SHALL show it as `Complete`, for an instance of the CLI.

#### Scenario: Second apply of the same render

- **WHEN** the Job was deleted after it finished and nothing changed
- **THEN** the apply does not create it
