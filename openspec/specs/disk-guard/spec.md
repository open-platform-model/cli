# disk-guard Specification

## Purpose

Keeps a stateful app from starting on an empty disk while the disk it used still holds its data.

## Requirements

### Requirement: An apply refuses a version that would start on an empty disk

Before its first write, an apply of the CLI SHALL ask the library's disk rule about the rendered StatefulSets, with their live StatefulSets and the claims of the instance. It SHALL refuse with exit code 2 and write nothing when a volume would mount another claim than the one that holds its data. No flag SHALL lift the refusal.

#### Scenario: A change between a named claim and a claim template

- **WHEN** a volume of a StatefulSet changes from a named claim to a claim template, or back, and the old claim exists
- **AND** the StatefulSet uses the old claim, or there is no StatefulSet and the old claim carries the instance label, whether or not the new claim exists
- **THEN** the apply is refused and names both claims

#### Scenario: The disk was moved

- **WHEN** the claim the new version mounts exists, and the old claim is gone or, with no StatefulSet, no longer carries the instance label
- **THEN** the apply goes on

#### Scenario: A restore of the last applied render

- **WHEN** there is no StatefulSet, the claim the render mounts exists, and the render digest equals the one the instance records for its last successful apply
- **THEN** the apply goes on, in a dry run and in diff too, also beside another labelled claim of the volume

#### Scenario: Forced and data flags

- **WHEN** the apply is run with `--force`, `--delete-data` or `--no-prune`
- **THEN** it is refused all the same

#### Scenario: Dry run

- **WHEN** the apply is run with `--dry-run`
- **THEN** it gives the same refusal and exit code

#### Scenario: A claim that may not be read

- **WHEN** the API server forbids to read a claim
- **THEN** the apply is refused when the live StatefulSet shows the change of claim, or when there is no StatefulSet, the claim that holds the data is known and the new claim may not be read
- **AND** the refusal names the missing right

#### Scenario: A read that fails

- **WHEN** a read of a StatefulSet or a claim fails for another reason
- **THEN** the apply stops and writes nothing

#### Scenario: Controller-managed instance

- **WHEN** the instance is controller-managed
- **THEN** the CLI refuses before it writes the spec
- **AND** a missing right to read StatefulSets does not stop the apply

### Requirement: Diff shows the refusal of the apply

`instance diff` SHALL print the differences and then the refusal an apply would give for a disk, and SHALL exit with code 2.

#### Scenario: Diff of a version that would leave a disk

- **WHEN** an apply of the rendered version would be refused for a disk
- **THEN** diff prints the differences and the refusal and does not say that there are no differences

### Requirement: The disk guard judges a StatefulSet as the apply sends it

For a live StatefulSet, the disk guard SHALL judge the render with the fields of `opmodel.dev/unmanaged-fields` at their value in the cluster, as the apply sends it. For a controller-managed instance it SHALL do so only when the `Platform` reports a controller that knows the annotation.

#### Scenario: A volume that was moved by hand

- **WHEN** the field that names the claim of a volume of a StatefulSet is left alone and the claim in the cluster is another one than in the module
- **THEN** the guard does not refuse the apply because of that volume

#### Scenario: A volume that was moved by hand, and an older controller

- **WHEN** the same holds for a controller-managed instance, and the `Platform` reports controller 1.6.1
- **THEN** the guard refuses the apply, as the diff does
