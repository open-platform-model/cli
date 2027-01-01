## MODIFIED Requirements

### Requirement: The CLI writes only its own fields through the status subresource

After apply and prune the CLI SHALL write these fields of the status subresource, as field manager `opm-cli`: `inventory` (revision, digest, count, entries), `instanceUUID`, `lastAppliedRenderDigest`, `lastAppliedSourceDigest`, `lastAppliedConfigDigest` and `lastAppliedAt`. `revisions` SHALL NOT be in that document. The CLI MUST NOT write `conditions`, `observedGeneration`, `lastAttempted*`, `failureCounters`, `history` or `nextRetryAt`.

#### Scenario: Status subset after successful apply

- **WHEN** an apply deploys 3 resources successfully
- **THEN** `status.inventory.count` SHALL be 3 and `status.lastAppliedAt` SHALL be set
- **AND** `status.conditions` SHALL NOT be present in the CLI's applied status document

#### Scenario: Revision increments across applies

- **WHEN** a second apply succeeds for an instance whose `status.inventory.revision` was 1
- **THEN** the written `status.inventory.revision` SHALL be 2
