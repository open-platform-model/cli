## Context

The controller judges a claim after the CLI or the controller installed it. The rules are in the library package `opm/registration`, so both tools can ask before they install and give one answer. The check is a help and not a guard: the controller checks every claim again.

## Research & Decisions

### Where the gate sits

**Context**: the gate must run before the first write, and it costs a catalog fetch.
**Decision**: after the ownership guard, as the last gate. It judges the objects that the apply sends, on a real run and on a dry run. A controller-managed instance does not reach it: the controller renders and applies that instance.
**Rationale**: the cheaper refusals come first. A render without a claim reads nothing.

### An unchanged claim

**Context**: a provider is applied again, for a values change, while its claim would now be refused.
**Decision**: a claim whose `catalog`, `version`, `provides` and `providerRef` equal the stored ones is not judged.
**Rationale**: the apply takes nothing away, and the controller keeps such a claim the same way.

### Refused credentials

**Context**: the registry answers 401 or 403 for the claimed catalog.
**Decision**: no verdict, exit 4, naming `opm registry login`.
**Rationale**: the login of the user says nothing about the login of the controller.

### What could be lost comes first

**Context**: the registry, the login or the platform build can fail, also when the verdict could not stop the apply.
**Decision**: a missing verdict is an error only when the stored claim serves the platform and instances require its `provides`; otherwise one warning.
**Rationale**: an outage must not stop a first install.

### A claim the render drops

**Context**: the finalizer keeps a deleted claim, and the old catalog with it, while the new software is applied.
**Decision**: refuse, from the recorded inventory, when instances require what the claim provides.
**Rationale**: it is the same loss as a dropped contract, and needs no registry.

### The provider's own instance

**Context**: its recorded demand is one apply behind its render.
**Decision**: it counts only for a contract that the recorded demand and the new render both hold.
**Rationale**: the same rule as the controller.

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
| The registry does not answer, instances at risk | 3, nothing written |
| The registry refuses the credentials, instances at risk | 4, nothing written |
| The platform cannot be generated or judged, instances at risk | 1, nothing written |
| No verdict and nothing to lose | warning, apply goes on |

## Risks

The CLI reads the registry with its own configuration. CUE reports a 403 answer to a tag lookup as not found, so such a catalog counts as unresolved, although the controller might read it.
