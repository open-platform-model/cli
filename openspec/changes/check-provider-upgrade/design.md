## Context

The controller judges a claim after the CLI or the controller installed it. The rules are in the library package `opm/registration`, so both tools can ask before they install and give one answer. The check is a help and not a guard: the controller checks every claim again.

## Research & Decisions

### Where the gate sits

**Context**: the gate must run before the first write, and it costs a catalog fetch.
**Decision**: after the ownership guard, as the last gate. It judges the objects that the apply sends, on a real run and on a dry run. A controller-managed instance does not reach it: the controller renders and applies that instance.
**Rationale**: the cheaper refusals come first. A render without a claim reads nothing.

### Which platform judges

**Context**: a render can use `--platform <dir>`.
**Decision**: always the platform that the controller recorded on `Platform.status.registry`, generated as for a render from the cluster.
**Rationale**: the instances in the cluster use that platform. Without a `Platform`, a recorded registry or the claim CRD, no controller accepts claims, so the gate is skipped.

### A read that RBAC forbids

**Context**: a user may not list claims, or the instances of other namespaces.
**Options considered**:
1. Fail: an apply that worked before stops for a user who cannot fix it.
2. Warn, name the missing right and go on.
**Decision**: option 2. A claim that the check would not refuse needs no instance list, so it passes without a warning.
**Rationale**: the controller checks again.

### A CRD without `status.requiredContracts`

**Context**: the API server refuses a server-side apply of an unknown field, which would fail an apply that worked before.
**Decision**: the field floor gate does not require it. The CLI leaves the field out and warns when the instance requires contracts.
**Rationale**: the smallest behaviour that still says what is not recorded.

### No override

Instances that need the provider must be removed or moved first, as for the removal guard of the controller.

## Error handling

| Case | Exit |
| --- | --- |
| Refused and instances would lose a contract | 2, nothing written |
| Refused and no instance loses a contract | warning, apply goes on |
| A cluster read fails for another reason than not found or forbidden | by the API error |
| The registry does not answer | 3, nothing written |
| The platform cannot be generated or judged | 1, nothing written |

## Risks

The CLI reads the registry with its own configuration. A catalog that it cannot read with those credentials counts as unresolved, although the controller might read it.
