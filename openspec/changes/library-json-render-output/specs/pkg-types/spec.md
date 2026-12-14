# Spec Delta

## MODIFIED Requirements

### Requirement: The Kubernetes object wrapper, the OPM label vocabulary and the kind-class weight table are the library's

The type of a rendered Kubernetes object, the OPM label vocabulary and the kind-class weight table SHALL NOT be declared in `pkg/`: they are the library's `opm/k8s/object` (`Exported`, `Export`, `Weight`, `Sort`) and `opm/k8s/labels`, and the CLI SHALL use those packages wherever it reads a rendered object, reads or writes an OPM label, or orders objects.

#### Scenario: The CLI uses the library packages for objects, labels and order

- **WHEN** the CLI reads a rendered object, reads or writes an OPM label, or orders objects
- **THEN** the CLI SHALL use the library's `opm/k8s/object` (`Exported`, `Export`, `Weight`, `Sort`) and `opm/k8s/labels` packages

### Requirement: There is no `pkg/core/` and no `pkg/resourceorder/` package

There SHALL be no `pkg/core/` and no `pkg/resourceorder/` package (enhancement 0012, "The Kubernetes runtime surface homes in the library's Kubernetes tier (supersedes only the placement conclusion of the CLI inventory and handoff enhancement)" and "Ordering is kind-class order in the Kubernetes tier; no module-internal ordering is planned, and cross-module order belongs to a future Bundle").

#### Scenario: External tool imports pkg/core
- **WHEN** an external Go module imports `github.com/open-platform-model/cli/pkg/core`
- **THEN** compilation fails, because the package does not exist; the type of a rendered object is the library's `opm/k8s/object.Exported` and the label constants are in `opm/k8s/labels`

#### Scenario: External tool imports pkg/resourceorder
- **WHEN** an external Go module imports `github.com/open-platform-model/cli/pkg/resourceorder`
- **THEN** compilation fails, because the package does not exist; the weight table is the library's `opm/k8s/object.Weight`, with `Sort` and `Direction` beside it
