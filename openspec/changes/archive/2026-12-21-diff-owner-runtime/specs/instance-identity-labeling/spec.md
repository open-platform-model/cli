## MODIFIED Requirements

### Requirement: Runtime identity injected via catalog mandatory field

Every CLI render entrypoint MUST fill `#TransformerContext.#runtimeName` with the library's `opm/k8s/labels.ManagedByCLI` (`"opm-cli"`), and `render.RuntimeName` SHALL be that constant. The value drives the `app.kubernetes.io/managed-by` label. The one exception is `opm instance diff` on a controller-owned instance, which fills `opm/k8s/labels.ManagedByController` to preview what the controller renders.

#### Scenario: CLI-applied resources carry runtime identity

- **WHEN** `opm mod apply` renders a `#ModuleInstance` and applies the resulting resources <!-- Was: #ModuleRelease -->
- **THEN** every applied resource has `metadata.labels["app.kubernetes.io/managed-by"]` set to `"opm-cli"`
- **AND** no applied resource carries the legacy literal `"open-platform-model"` for that label key

#### Scenario: Runtime identity stays in sync with Go constant

- **GIVEN** the CLI render pipeline executed against a minimal valid `#ModuleInstance`
- **WHEN** the rendered resources are inspected
- **THEN** the value of `metadata.labels["app.kubernetes.io/managed-by"]` exactly equals `opm/k8s/labels.ManagedByCLI`
- **AND** the value of `metadata.labels["module-instance.opmodel.dev/uuid"]` is non-empty <!-- Was: module-release.opmodel.dev/uuid -->

#### Scenario: A render with a chosen runtime name stamps that name

- **GIVEN** the instance-file render is given a runtime-name chooser that returns `opm/k8s/labels.ManagedByController`
- **WHEN** the rendered resources are inspected
- **THEN** the value of `metadata.labels["app.kubernetes.io/managed-by"]` on every resource exactly equals `opm/k8s/labels.ManagedByController`
