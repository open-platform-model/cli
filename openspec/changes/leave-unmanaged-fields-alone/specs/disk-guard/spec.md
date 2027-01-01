# disk-guard

## ADDED Requirements

### Requirement: The disk guard judges a StatefulSet as the apply sends it

For a live StatefulSet, the disk guard SHALL judge the render with the fields of `opmodel.dev/unmanaged-fields` at their value in the cluster, as the apply sends it.

#### Scenario: A volume that was moved by hand

- **WHEN** the field that names the claim of a volume of a StatefulSet is left alone and the claim in the cluster is another one than in the module
- **THEN** the guard does not refuse the apply because of that volume
