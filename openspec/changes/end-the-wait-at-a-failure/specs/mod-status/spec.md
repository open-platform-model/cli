# mod-status

## MODIFIED Requirements

### Requirement: Passive kinds are reported as Applied and custom resources are healthy on a True Ready condition

The `opm instance status` command SHALL evaluate resource health using category-specific criteria: **Passive** (ConfigMap, Secret, Service, ServiceAccount, RBAC kinds, and similar kinds with no readiness concept): reported as `Applied` on creation, which counts as healthy but does not claim readiness. **Custom** (CRD instances): healthy if `Ready` condition is present and True, not ready while the status is about an earlier generation, otherwise treated as passive.

#### Scenario: ConfigMap always healthy

- **WHEN** a ConfigMap exists in the cluster
- **THEN** the status output SHALL show the ConfigMap as "Applied"
- **AND** the instance aggregate status SHALL still be "Ready" when every other resource is healthy

#### Scenario: Custom resource with Ready condition

- **WHEN** a CRD instance has a `Ready` condition set to True
- **THEN** the status output SHALL show the resource as "Ready"

#### Scenario: Custom resource without Ready condition

- **WHEN** a CRD instance has no `Ready` condition in its status
- **THEN** the status output SHALL treat the resource as passive and show it as "Applied"

#### Scenario: Custom resource whose status is about an earlier generation

- **WHEN** a CRD instance has a `Ready` condition set to True and a `status.observedGeneration` below its generation
- **THEN** the status output SHALL show the resource as "NotReady"

#### Scenario: Custom resource that shares its kind with one of Kubernetes

- **WHEN** a `Service` of the group `serving.knative.dev` has a `Ready` condition set to False
- **THEN** the status output SHALL show the resource as "NotReady"
