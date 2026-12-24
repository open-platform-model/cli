# Spec Delta

## MODIFIED Requirements

### Requirement: A wait that does not complete fails the apply

Outside a dry run, after the first stage the command (`opm instance apply` and `opm module apply`) SHALL wait until every CustomResourceDefinition the first stage applied without error reports the condition `Established=True`. When the wait does not complete, the command SHALL fail naming the CustomResourceDefinitions still pending, SHALL NOT apply the second stage, SHALL NOT prune, and SHALL record what it applied (capability `apply-pruning`).

#### Scenario: A CRD that never becomes established fails the apply

- **WHEN** a CustomResourceDefinition of the first stage does not report `Established=True` within `--timeout`
- **THEN** the command exits non-zero naming that CustomResourceDefinition, applies nothing of the second stage, prunes nothing, and records what it applied
